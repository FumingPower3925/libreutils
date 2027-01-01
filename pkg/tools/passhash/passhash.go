// Package passhash generates, parses, and verifies Argon2id, Argon2i, and
// Bcrypt password hashes in standard PHC and modular crypt formats.
//
// The package is pure Go on top of the standard library and golang.org/x/crypto:
// no syscall/js.
package passhash

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

// Supported algorithm identifiers for Hash.
const (
	AlgArgon2id = "argon2id"
	AlgArgon2i  = "argon2i"
	AlgBcrypt2b = "bcrypt-2b"
	AlgBcrypt2a = "bcrypt-2a"
)

// Parameter bounds shared between Go, WebAssembly, and JavaScript.
const (
	Argon2Version          = argon2.Version // 19 (0x13)
	MinArgon2MemoryKiB     = uint32(64)
	MaxArgon2MemoryKiB     = uint32(131072) // 128 MiB
	DefaultArgon2MemoryKiB = uint32(19456)  // 19 MiB (OWASP baseline)
	MinArgon2Time          = uint32(1)
	MaxArgon2Time          = uint32(20)
	DefaultArgon2Time      = uint32(2)
	MinArgon2Threads       = uint8(1)
	MaxArgon2Threads       = uint8(4)
	DefaultArgon2Threads   = uint8(1)
	MinArgon2KeyLen        = uint32(16)
	MaxArgon2KeyLen        = uint32(64)
	DefaultArgon2KeyLen    = uint32(32)
	MinArgon2SaltLen       = 8
	MaxArgon2SaltLen       = 32
	// MaxEncodedHashBytes and MaxParsedSaltBytes bound a PHC string that is
	// pasted in to be verified, so that a hash from elsewhere cannot be huge.
	MaxEncodedHashBytes  = 4096
	MaxParsedSaltBytes   = 128
	DefaultArgon2SaltLen = 16

	MinBcryptCost          = 4
	MaxBcryptCost          = 14
	DefaultBcryptCost      = 10
	MaxBcryptPasswordBytes = 72
	maxPasswordBytes       = 1 << 16 // 64 KiB guard for Argon2
)

const bcryptAlphabet = "./ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// HashOptions configures password hash generation.
type HashOptions struct {
	Algorithm  string
	MemoryKiB  uint32
	Time       uint32
	Threads    uint8
	KeyLen     uint32
	SaltLen    int
	BcryptCost int
	Salt       []byte // optional; if empty, random salt is generated
}

// ParsedHash describes the algorithm and parameters decoded from a hash string.
type ParsedHash struct {
	Family     string // "argon2id", "argon2i", or "bcrypt"
	Version    string // "19" for Argon2; "2a", "2b", or "2y" for Bcrypt
	MemoryKiB  uint32
	Time       uint32
	Threads    uint8
	SaltLen    int
	HashLen    int
	BcryptCost int
	Summary    string

	salt []byte
	hash []byte
}

// Hash derives a formatted PHC Argon2id/Argon2i or modular crypt Bcrypt hash.
func Hash(password string, opts HashOptions) (string, ParsedHash, error) {
	if password == "" {
		return "", ParsedHash{}, errors.New("password must not be empty")
	}
	if len(password) > maxPasswordBytes {
		return "", ParsedHash{}, fmt.Errorf("password exceeds maximum length of %d bytes", maxPasswordBytes)
	}

	alg := strings.ToLower(strings.TrimSpace(opts.Algorithm))
	switch alg {
	case AlgArgon2id, AlgArgon2i:
		return hashArgon2(password, alg, opts)
	case AlgBcrypt2b, AlgBcrypt2a, "bcrypt":
		prefix := "$2b$"
		if alg == AlgBcrypt2a {
			prefix = "$2a$"
		}
		return hashBcrypt(password, prefix, opts.BcryptCost)
	default:
		return "", ParsedHash{}, fmt.Errorf("unsupported password hash algorithm %q (use argon2id, argon2i, bcrypt-2b, or bcrypt-2a)", opts.Algorithm)
	}
}

func hashArgon2(password, variant string, opts HashOptions) (string, ParsedHash, error) {
	memory := opts.MemoryKiB
	if memory == 0 {
		memory = DefaultArgon2MemoryKiB
	}
	if memory < MinArgon2MemoryKiB || memory > MaxArgon2MemoryKiB {
		return "", ParsedHash{}, fmt.Errorf("Argon2 memory must be between %d and %d KiB", MinArgon2MemoryKiB, MaxArgon2MemoryKiB)
	}

	iterations := opts.Time
	if iterations == 0 {
		iterations = DefaultArgon2Time
	}
	if iterations < MinArgon2Time || iterations > MaxArgon2Time {
		return "", ParsedHash{}, fmt.Errorf("Argon2 iterations must be between %d and %d", MinArgon2Time, MaxArgon2Time)
	}

	threads := opts.Threads
	if threads == 0 {
		threads = DefaultArgon2Threads
	}
	if threads < MinArgon2Threads || threads > MaxArgon2Threads {
		return "", ParsedHash{}, fmt.Errorf("Argon2 parallelism must be between %d and %d", MinArgon2Threads, MaxArgon2Threads)
	}

	keyLen := opts.KeyLen
	if keyLen == 0 {
		keyLen = DefaultArgon2KeyLen
	}
	if keyLen < MinArgon2KeyLen || keyLen > MaxArgon2KeyLen {
		return "", ParsedHash{}, fmt.Errorf("Argon2 hash length must be between %d and %d bytes", MinArgon2KeyLen, MaxArgon2KeyLen)
	}

	var salt []byte
	if len(opts.Salt) > 0 {
		if len(opts.Salt) < MinArgon2SaltLen || len(opts.Salt) > MaxArgon2SaltLen {
			return "", ParsedHash{}, fmt.Errorf("Argon2 salt length must be between %d and %d bytes", MinArgon2SaltLen, MaxArgon2SaltLen)
		}
		salt = append([]byte(nil), opts.Salt...)
	} else {
		saltLen := opts.SaltLen
		if saltLen == 0 {
			saltLen = DefaultArgon2SaltLen
		}
		if saltLen < MinArgon2SaltLen || saltLen > MaxArgon2SaltLen {
			return "", ParsedHash{}, fmt.Errorf("Argon2 salt length must be between %d and %d bytes", MinArgon2SaltLen, MaxArgon2SaltLen)
		}
		salt = make([]byte, saltLen)
		if _, err := rand.Read(salt); err != nil {
			return "", ParsedHash{}, fmt.Errorf("generating salt: %w", err)
		}
	}

	var digest []byte
	if variant == AlgArgon2id {
		digest = argon2.IDKey([]byte(password), salt, iterations, memory, threads, keyLen)
	} else {
		digest = argon2.Key([]byte(password), salt, iterations, memory, threads, keyLen)
	}

	encoded := fmt.Sprintf("$%s$v=%d$m=%d,t=%d,p=%d$%s$%s",
		variant,
		Argon2Version,
		memory,
		iterations,
		threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(digest),
	)
	info, err := ParseHash(encoded)
	if err != nil {
		return "", ParsedHash{}, err
	}
	return encoded, info, nil
}

func hashBcrypt(password, prefix string, cost int) (string, ParsedHash, error) {
	if len(password) > MaxBcryptPasswordBytes {
		return "", ParsedHash{}, fmt.Errorf("bcrypt passwords cannot exceed %d bytes (got %d bytes); use Argon2id for longer passwords", MaxBcryptPasswordBytes, len(password))
	}
	if cost == 0 {
		cost = DefaultBcryptCost
	}
	if cost < MinBcryptCost || cost > MaxBcryptCost {
		return "", ParsedHash{}, fmt.Errorf("bcrypt cost must be between %d and %d", MinBcryptCost, MaxBcryptCost)
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", ParsedHash{}, err
	}
	encoded := string(hashed)
	if prefix == "$2b$" && strings.HasPrefix(encoded, "$2a$") {
		encoded = "$2b$" + encoded[4:]
	}
	info, err := ParseHash(encoded)
	if err != nil {
		return "", ParsedHash{}, err
	}
	return encoded, info, nil
}

// ParseHash parses and validates an Argon2id, Argon2i, or Bcrypt hash string
// without needing the password.
func ParseHash(encoded string) (ParsedHash, error) {
	trimmed := strings.TrimSpace(encoded)
	if trimmed == "" {
		return ParsedHash{}, errors.New("hash string is empty")
	}
	switch {
	case strings.HasPrefix(trimmed, "$argon2id$"), strings.HasPrefix(trimmed, "$argon2i$"):
		return parseArgon2PHC(trimmed)
	case strings.HasPrefix(trimmed, "$2a$"), strings.HasPrefix(trimmed, "$2b$"), strings.HasPrefix(trimmed, "$2y$"):
		return parseBcryptHash(trimmed)
	default:
		return ParsedHash{}, errors.New("unrecognized hash format (expected $argon2id$, $argon2i$, $2a$, $2b$, or $2y$)")
	}
}

func parseArgon2PHC(s string) (ParsedHash, error) {
	if len(s) > MaxEncodedHashBytes {
		return ParsedHash{}, fmt.Errorf("Argon2 hash is %d characters long, more than the %d allowed", len(s), MaxEncodedHashBytes)
	}
	parts := strings.Split(s, "$")
	if len(parts) != 6 || parts[0] != "" {
		return ParsedHash{}, errors.New("malformed Argon2 PHC string (expected $argon2id$v=19$m=...,t=...,p=...$salt$hash)")
	}
	family := parts[1]
	if family != AlgArgon2id && family != AlgArgon2i {
		return ParsedHash{}, fmt.Errorf("unsupported Argon2 variant %q", family)
	}

	verStr, ok := strings.CutPrefix(parts[2], "v=")
	if !ok {
		return ParsedHash{}, fmt.Errorf("missing Argon2 version field (got %q, expected v=19)", parts[2])
	}
	ver, err := strconv.Atoi(verStr)
	if err != nil || ver != Argon2Version {
		return ParsedHash{}, fmt.Errorf("unsupported Argon2 version %q (only v=19 is supported)", verStr)
	}

	var memory uint32
	var iterations uint32
	var threads uint8
	seen := map[string]bool{}
	for kv := range strings.SplitSeq(parts[3], ",") {
		k, v, hasEq := strings.Cut(kv, "=")
		if !hasEq {
			return ParsedHash{}, fmt.Errorf("malformed Argon2 parameter %q", kv)
		}
		if seen[k] {
			return ParsedHash{}, fmt.Errorf("duplicate Argon2 parameter %q", k)
		}
		seen[k] = true
		switch k {
		case "m":
			n, err := strconv.ParseUint(v, 10, 32)
			if err != nil {
				return ParsedHash{}, fmt.Errorf("invalid Argon2 memory %q", v)
			}
			memory = uint32(n)
		case "t":
			n, err := strconv.ParseUint(v, 10, 32)
			if err != nil {
				return ParsedHash{}, fmt.Errorf("invalid Argon2 iterations %q", v)
			}
			iterations = uint32(n)
		case "p":
			n, err := strconv.ParseUint(v, 10, 8)
			if err != nil {
				return ParsedHash{}, fmt.Errorf("invalid Argon2 parallelism %q", v)
			}
			threads = uint8(n)
		default:
			return ParsedHash{}, fmt.Errorf("unknown Argon2 parameter %q", k)
		}
	}
	if !seen["m"] || !seen["t"] || !seen["p"] {
		return ParsedHash{}, errors.New("Argon2 parameters must include m, t, and p")
	}
	if memory < MinArgon2MemoryKiB || memory > MaxArgon2MemoryKiB {
		return ParsedHash{}, fmt.Errorf("Argon2 memory %d KiB is out of supported range (%d–%d KiB)", memory, MinArgon2MemoryKiB, MaxArgon2MemoryKiB)
	}
	if iterations < MinArgon2Time || iterations > MaxArgon2Time {
		return ParsedHash{}, fmt.Errorf("Argon2 iterations %d is out of supported range (%d–%d)", iterations, MinArgon2Time, MaxArgon2Time)
	}
	if threads < MinArgon2Threads || threads > MaxArgon2Threads {
		return ParsedHash{}, fmt.Errorf("Argon2 parallelism %d is out of supported range (%d–%d)", threads, MinArgon2Threads, MaxArgon2Threads)
	}

	salt, err := decodePHCBase64(parts[4])
	if err != nil || len(salt) == 0 {
		return ParsedHash{}, errors.New("invalid Base64 Argon2 salt")
	}
	if len(salt) > MaxParsedSaltBytes {
		return ParsedHash{}, fmt.Errorf("Argon2 salt is %d bytes long, more than the %d allowed", len(salt), MaxParsedSaltBytes)
	}
	digest, err := decodePHCBase64(parts[5])
	if err != nil || len(digest) < int(MinArgon2KeyLen) || len(digest) > int(MaxArgon2KeyLen) {
		return ParsedHash{}, fmt.Errorf("invalid Base64 Argon2 hash (expected %d–%d bytes)", MinArgon2KeyLen, MaxArgon2KeyLen)
	}

	label := "Argon2id"
	if family == AlgArgon2i {
		label = "Argon2i"
	}
	return ParsedHash{
		Family:    family,
		Version:   strconv.Itoa(ver),
		MemoryKiB: memory,
		Time:      iterations,
		Threads:   threads,
		SaltLen:   len(salt),
		HashLen:   len(digest),
		Summary:   fmt.Sprintf("%s · v=%d · m=%d KiB · t=%d · p=%d · %d-byte hash", label, ver, memory, iterations, threads, len(digest)),
		salt:      salt,
		hash:      digest,
	}, nil
}

func decodePHCBase64(s string) ([]byte, error) {
	if s == "" || strings.Contains(s, "=") {
		return nil, errors.New("PHC Base64 must be non-empty and unpadded")
	}
	return base64.RawStdEncoding.DecodeString(s)
}

func parseBcryptHash(s string) (ParsedHash, error) {
	if len(s) != 60 {
		return ParsedHash{}, fmt.Errorf("malformed bcrypt hash: expected 60 characters, got %d", len(s))
	}
	version := s[1:3]
	if version != "2a" && version != "2b" && version != "2y" {
		return ParsedHash{}, fmt.Errorf("unsupported bcrypt version %q", version)
	}
	if s[3] != '$' || s[6] != '$' {
		return ParsedHash{}, errors.New("malformed bcrypt hash structure")
	}
	costStr := s[4:6]
	if costStr[0] < '0' || costStr[0] > '9' || costStr[1] < '0' || costStr[1] > '9' {
		return ParsedHash{}, fmt.Errorf("invalid bcrypt cost %q", costStr)
	}
	cost, err := strconv.Atoi(costStr)
	if err != nil || cost < MinBcryptCost || cost > 31 {
		return ParsedHash{}, fmt.Errorf("bcrypt cost %d is out of valid range (4–31)", cost)
	}
	body := s[7:]
	for i := range len(body) {
		if !strings.ContainsRune(bcryptAlphabet, rune(body[i])) {
			return ParsedHash{}, errors.New("bcrypt hash contains invalid Base64 characters")
		}
	}
	return ParsedHash{
		Family:     "bcrypt",
		Version:    version,
		BcryptCost: cost,
		SaltLen:    16,
		HashLen:    23,
		Summary:    fmt.Sprintf("Bcrypt ($%s$) · cost=%d (2^%d iterations)", version, cost, cost),
	}, nil
}

// Verify checks whether password matches encodedHash using constant-time comparison.
func Verify(password, encodedHash string) (bool, ParsedHash, error) {
	if password == "" {
		return false, ParsedHash{}, errors.New("password must not be empty")
	}
	if len(password) > maxPasswordBytes {
		return false, ParsedHash{}, fmt.Errorf("password exceeds maximum length of %d bytes", maxPasswordBytes)
	}

	trimmed := strings.TrimSpace(encodedHash)
	info, err := ParseHash(trimmed)
	if err != nil {
		return false, ParsedHash{}, err
	}

	switch info.Family {
	case AlgArgon2id:
		got := argon2.IDKey([]byte(password), info.salt, info.Time, info.MemoryKiB, info.Threads, uint32(len(info.hash)))
		return subtle.ConstantTimeCompare(got, info.hash) == 1, info, nil
	case AlgArgon2i:
		got := argon2.Key([]byte(password), info.salt, info.Time, info.MemoryKiB, info.Threads, uint32(len(info.hash)))
		return subtle.ConstantTimeCompare(got, info.hash) == 1, info, nil
	case "bcrypt":
		if info.BcryptCost > MaxBcryptCost {
			return false, info, fmt.Errorf("bcrypt cost %d exceeds interactive browser limit of %d", info.BcryptCost, MaxBcryptCost)
		}
		if len(password) > MaxBcryptPasswordBytes {
			return false, info, fmt.Errorf("bcrypt passwords cannot exceed %d bytes (got %d bytes)", MaxBcryptPasswordBytes, len(password))
		}
		err := bcrypt.CompareHashAndPassword([]byte(trimmed), []byte(password))
		if err == nil {
			return true, info, nil
		}
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return false, info, nil
		}
		return false, info, err
	default:
		return false, ParsedHash{}, fmt.Errorf("unsupported hash family %q", info.Family)
	}
}
