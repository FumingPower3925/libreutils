//go:build js && wasm

package main

import (
	"errors"
	"fmt"

	"github.com/FumingPower3925/libreutils/internal/wasmrt"
	"github.com/FumingPower3925/libreutils/pkg/tools/checksum"
	"github.com/FumingPower3925/libreutils/pkg/tools/envelope"
	envelopev2 "github.com/FumingPower3925/libreutils/pkg/tools/envelope/v2"
	"github.com/FumingPower3925/libreutils/pkg/tools/passhash"
)

const (
	// maxChunk bounds one hashUpdate or hashText call. The worker reads files
	// in pieces of 1 MiB.
	maxChunk = 16 << 20
	// maxHashes bounds the checksums in progress at once, so that a page
	// that never finishes them cannot grow the module without end.
	maxHashes = 16
	// maxPayload bounds what is encrypted or decrypted in one call.
	maxPayload = 256<<20 + 256
	// maxLegacyPayload bounds a legacy payload, which is Base64 text wrapped
	// around more Base64 and so roughly 1.8 times the size of its content.
	maxLegacyPayload = 2 * maxPayload
	// maxKeyfile bounds a keyfile read into memory.
	maxKeyfile = 64 << 20
	// maxAAD bounds optional additional authenticated data.
	maxAAD = 1 << 20
	// maxKeyOrNonce bounds raw symmetric keys and nonces.
	maxKeyOrNonce = 64
)

// The checksums in progress. Calls arrive one at a time, so no lock is needed.
var (
	hashes     = map[int]*checksum.MultiHasher{}
	lastHandle int
)

// hashInit(algorithm...) starts a checksum over the named algorithms and
// returns the handle the following calls refer to.
func hashInit(a wasmrt.Args) (any, error) {
	algorithms, err := a.Strings(0)
	if err != nil {
		return nil, err
	}
	hasher, err := checksum.NewMulti(algorithms...)
	if err != nil {
		return nil, err
	}
	if len(hashes) >= maxHashes {
		return nil, errors.New("too many checksums are in progress")
	}
	lastHandle++
	hashes[lastHandle] = hasher
	return wasmrt.Object{"handle": lastHandle, "algorithms": hasher.Algorithms()}, nil
}

func hasherFor(a wasmrt.Args) (int, *checksum.MultiHasher, error) {
	handle, err := a.Int(0)
	if err != nil {
		return 0, nil, err
	}
	hasher, ok := hashes[handle]
	if !ok {
		return 0, nil, fmt.Errorf("no checksum is in progress under handle %d", handle)
	}
	return handle, hasher, nil
}

// hashUpdate(handle, chunk) feeds the next part of the input.
func hashUpdate(a wasmrt.Args) (any, error) {
	_, hasher, err := hasherFor(a)
	if err != nil {
		return nil, err
	}
	chunk, err := a.Bytes(1, maxChunk)
	if err != nil {
		return nil, err
	}
	_, _ = hasher.Write(chunk)
	return wasmrt.Object{"size": hasher.Size()}, nil
}

// hashText(data, algorithm...) hashes a short input in one call and returns
// { digests, size }.
func hashText(a wasmrt.Args) (any, error) {
	data, err := a.Bytes(0, maxChunk)
	if err != nil {
		return nil, err
	}
	algorithms, err := a.Strings(1)
	if err != nil {
		return nil, err
	}
	hasher, err := checksum.NewMulti(algorithms...)
	if err != nil {
		return nil, err
	}
	_, _ = hasher.Write(data)
	return digestsOf(hasher), nil
}

func digestsOf(hasher *checksum.MultiHasher) wasmrt.Object {
	digests := wasmrt.Object{}
	for algorithm, digest := range hasher.Sums() {
		digests[algorithm] = digest
	}
	return wasmrt.Object{"digests": digests, "size": hasher.Size()}
}

// hashFinal(handle) returns the digests and forgets the checksum.
func hashFinal(a wasmrt.Args) (any, error) {
	handle, hasher, err := hasherFor(a)
	if err != nil {
		return nil, err
	}
	delete(hashes, handle)
	return digestsOf(hasher), nil
}

// hashAbort(handle) forgets a checksum that will not be finished. Aborting
// one that is already gone is not an error.
func hashAbort(a wasmrt.Args) (any, error) {
	handle, err := a.Int(0)
	if err != nil {
		return nil, err
	}
	delete(hashes, handle)
	return nil, nil
}

func payloadAndPassword(a wasmrt.Args, limit int) ([]byte, string, error) {
	data, err := a.Bytes(0, limit)
	if err != nil {
		return nil, "", err
	}
	password, err := a.String(1)
	if err != nil {
		return nil, "", err
	}
	return data, password, nil
}

// encrypt seals plaintext into either a LUE1 envelope (2-argument legacy form:
// plaintext, password) or a LUE2 / Raw+IV payload (11-argument v2 form).
func encrypt(a wasmrt.Args) (any, error) {
	if a.Len() == 2 {
		plaintext, password, err := payloadAndPassword(a, maxPayload)
		if err != nil {
			return nil, err
		}
		sealed, err := envelope.Encrypt(plaintext, password)
		if err != nil {
			return nil, err
		}
		return wasmrt.Object{"data": sealed}, nil
	}
	return encryptV2(a)
}

func encryptV2(a wasmrt.Args) (any, error) {
	plaintext, err := a.Bytes(0, maxPayload)
	if err != nil {
		return nil, err
	}
	cipherName, err := a.String(1)
	if err != nil {
		return nil, err
	}
	keyModeName, err := a.String(2)
	if err != nil {
		return nil, err
	}
	kdfName, err := a.String(3)
	if err != nil {
		return nil, err
	}
	password, err := a.String(4)
	if err != nil {
		return nil, err
	}
	rawKey, err := a.Bytes(5, maxKeyOrNonce)
	if err != nil {
		return nil, err
	}
	keyfile, err := a.Bytes(6, maxKeyfile)
	if err != nil {
		return nil, err
	}
	aad, err := a.Bytes(7, maxAAD)
	if err != nil {
		return nil, err
	}
	isFileInt, err := a.Int(8)
	if err != nil {
		return nil, err
	}
	outputFormat, err := a.String(9)
	if err != nil {
		return nil, err
	}
	rawNonce, err := a.Bytes(10, maxKeyOrNonce)
	if err != nil {
		return nil, err
	}

	cipherID, err := envelopev2.ParseCipher(cipherName)
	if err != nil {
		return nil, err
	}
	keyMode, err := envelopev2.ParseKeyMode(keyModeName)
	if err != nil {
		return nil, err
	}

	if envelopev2.OutputFormat(outputFormat) == envelopev2.OutputRaw {
		key, resolvedMode, kdfLabel, err := resolveRawOrKeyfileKey(cipherID, keyMode, rawKey, keyfile)
		if err != nil {
			return nil, err
		}
		defer clear(key)
		ct, usedNonce, err := envelopev2.EncryptRaw(plaintext, key, rawNonce, aad, cipherID)
		if err != nil {
			return nil, err
		}
		return wasmrt.Object{
			"data":    ct,
			"nonce":   usedNonce,
			"format":  "Raw",
			"cipher":  cipherID.Label(),
			"keyMode": resolvedMode.Slug(),
			"kdf":     kdfLabel,
		}, nil
	}

	var kdfID envelopev2.KDFID
	if keyMode == envelopev2.KeyModePassword {
		kdfID, err = envelopev2.ParseKDF(kdfName)
		if err != nil {
			return nil, err
		}
	}

	sealed, meta, err := envelopev2.EncryptV2(plaintext, envelopev2.EncryptV2Options{
		Cipher:   cipherID,
		KeyMode:  keyMode,
		KDF:      kdfID,
		Password: password,
		RawKey:   rawKey,
		Keyfile:  keyfile,
		AAD:      aad,
		IsFile:   isFileInt != 0,
	})
	if err != nil {
		return nil, err
	}

	result := wasmrt.Object{
		"format":    meta.Format,
		"cipher":    meta.Cipher,
		"keyMode":   meta.KeyMode,
		"kdf":       meta.KDF,
		"kdfDetail": meta.KDFDetail,
	}
	if outputFormat != "" {
		text, err := envelopev2.FormatEnvelope(sealed, envelopev2.OutputFormat(outputFormat))
		if err != nil {
			return nil, err
		}
		result["text"] = text
	} else {
		result["data"] = sealed
	}
	return result, nil
}

// decrypt opens either a LUE1 envelope (2-argument legacy form) or any LUE2 /
// LUE1 / Legacy v1 / Raw+IV payload (9-argument v2 form).
func decrypt(a wasmrt.Args) (any, error) {
	if a.Len() == 2 {
		sealed, password, err := payloadAndPassword(a, maxPayload)
		if err != nil {
			return nil, err
		}
		plaintext, err := envelope.Decrypt(sealed, password)
		if err != nil {
			return nil, err
		}
		return wasmrt.Object{"data": plaintext}, nil
	}
	return decryptV2(a)
}

func decryptV2(a wasmrt.Args) (any, error) {
	input, err := a.Bytes(0, maxLegacyPayload)
	if err != nil {
		return nil, err
	}
	cipherName, err := a.String(1)
	if err != nil {
		return nil, err
	}
	keyModeName, err := a.String(2)
	if err != nil {
		return nil, err
	}
	password, err := a.String(3)
	if err != nil {
		return nil, err
	}
	rawKey, err := a.Bytes(4, maxKeyOrNonce)
	if err != nil {
		return nil, err
	}
	keyfile, err := a.Bytes(5, maxKeyfile)
	if err != nil {
		return nil, err
	}
	aad, err := a.Bytes(6, maxAAD)
	if err != nil {
		return nil, err
	}
	rawModeInt, err := a.Int(7)
	if err != nil {
		return nil, err
	}
	rawNonce, err := a.Bytes(8, maxKeyOrNonce)
	if err != nil {
		return nil, err
	}

	keyMode, err := envelopev2.ParseKeyMode(keyModeName)
	if err != nil {
		return nil, err
	}

	if rawModeInt != 0 {
		cipherID, err := envelopev2.ParseCipher(cipherName)
		if err != nil {
			return nil, err
		}
		key, resolvedMode, kdfLabel, err := resolveRawOrKeyfileKey(cipherID, keyMode, rawKey, keyfile)
		if err != nil {
			return nil, err
		}
		defer clear(key)
		plain, err := envelopev2.DecryptRaw(input, key, rawNonce, aad, cipherID)
		if err != nil {
			return nil, err
		}
		return wasmrt.Object{
			"data":    plain,
			"format":  "Raw",
			"cipher":  cipherID.Label(),
			"keyMode": resolvedMode.Slug(),
			"kdf":     kdfLabel,
			"hasAAD":  len(aad) > 0,
		}, nil
	}

	opts := envelopev2.DecryptV2Options{AAD: aad}
	switch keyMode {
	case envelopev2.KeyModePassword:
		opts.Password = password
	case envelopev2.KeyModeRaw:
		opts.RawKey = rawKey
	case envelopev2.KeyModeKeyfileHKDF, envelopev2.KeyModeKeyfileDirect:
		opts.Keyfile = keyfile
	}

	res, err := envelopev2.DecryptAuto(input, opts)
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{
		"data":       res.Plaintext,
		"format":     res.Meta.Format,
		"cipher":     res.Meta.Cipher,
		"keyMode":    res.Meta.KeyMode,
		"kdf":        res.Meta.KDF,
		"kdfDetail":  res.Meta.KDFDetail,
		"isFile":     res.Meta.IsFile,
		"hasAAD":     res.Meta.HasAAD,
		"filename":   res.Meta.Filename,
		"mimeType":   res.Meta.MIMEType,
		"iterations": res.Meta.Iterations,
	}, nil
}

func resolveRawOrKeyfileKey(c envelopev2.CipherID, mode envelopev2.KeyMode, rawKey, keyfile []byte) (key []byte, resolvedMode envelopev2.KeyMode, kdfLabel string, err error) {
	switch mode {
	case envelopev2.KeyModeRaw:
		if len(rawKey) != c.KeySize() {
			return nil, 0, "", fmt.Errorf("%w: %s requires a %d-byte key, got %d bytes", envelopev2.ErrInvalidKey, c.Label(), c.KeySize(), len(rawKey))
		}
		out := make([]byte, len(rawKey))
		copy(out, rawKey)
		return out, envelopev2.KeyModeRaw, envelopev2.KDFNone.Label(), nil
	case envelopev2.KeyModeKeyfileHKDF, envelopev2.KeyModeKeyfileDirect:
		derived, rm, err := envelopev2.DeriveKeyfileKey(c, keyfile)
		if err != nil {
			return nil, 0, "", err
		}
		label := envelopev2.KDFNone.Label()
		if rm == envelopev2.KeyModeKeyfileHKDF {
			label = envelopev2.KDFHKDFSHA256.Label()
		}
		return derived, rm, label, nil
	default:
		return nil, 0, "", errors.New("raw + IV mode requires a raw symmetric key or keyfile (no envelope header to store a password salt)")
	}
}

// decryptLegacy(payload, password) opens a payload written by the first
// LibreUtils release and returns what it says about the original file.
func decryptLegacy(a wasmrt.Args) (any, error) {
	payload, password, err := payloadAndPassword(a, maxLegacyPayload)
	if err != nil {
		return nil, err
	}
	opened, err := envelope.DecryptLegacyV1(string(payload), password)
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{
		"data":       opened.Plaintext,
		"filename":   opened.Filename,
		"mimeType":   opened.MIMEType,
		"algorithm":  opened.Algorithm,
		"iterations": opened.Iterations,
	}, nil
}

// hashPassword(password, algorithm, memoryKiB, time, threads, keyLen, bcryptCost)
// generates an Argon2id, Argon2i, or Bcrypt hash in PHC/modular crypt format.
func hashPassword(a wasmrt.Args) (any, error) {
	password, err := a.String(0)
	if err != nil {
		return nil, err
	}
	algorithm, err := a.String(1)
	if err != nil {
		return nil, err
	}
	memoryKiB, err := a.Int(2)
	if err != nil {
		return nil, err
	}
	iterations, err := a.Int(3)
	if err != nil {
		return nil, err
	}
	threads, err := a.Int(4)
	if err != nil {
		return nil, err
	}
	keyLen, err := a.Int(5)
	if err != nil {
		return nil, err
	}
	bcryptCost, err := a.Int(6)
	if err != nil {
		return nil, err
	}
	if memoryKiB < 0 || iterations < 0 || threads < 0 || threads > 255 || keyLen < 0 {
		return nil, errors.New("password hash parameter out of range")
	}
	encoded, info, err := passhash.Hash(password, passhash.HashOptions{
		Algorithm:  algorithm,
		MemoryKiB:  uint32(memoryKiB),
		Time:       uint32(iterations),
		Threads:    uint8(threads),
		KeyLen:     uint32(keyLen),
		BcryptCost: bcryptCost,
	})
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{
		"hash":       encoded,
		"family":     info.Family,
		"version":    info.Version,
		"memoryKiB":  int(info.MemoryKiB),
		"time":       int(info.Time),
		"threads":    int(info.Threads),
		"saltLen":    info.SaltLen,
		"hashLen":    info.HashLen,
		"bcryptCost": info.BcryptCost,
		"summary":    info.Summary,
	}, nil
}

// verifyPassword(password, encodedHash) checks password against a PHC Argon2
// or modular crypt Bcrypt hash.
func verifyPassword(a wasmrt.Args) (any, error) {
	password, err := a.String(0)
	if err != nil {
		return nil, err
	}
	encodedHash, err := a.String(1)
	if err != nil {
		return nil, err
	}
	match, info, err := passhash.Verify(password, encodedHash)
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{
		"match":      match,
		"family":     info.Family,
		"version":    info.Version,
		"memoryKiB":  int(info.MemoryKiB),
		"time":       int(info.Time),
		"threads":    int(info.Threads),
		"saltLen":    info.SaltLen,
		"hashLen":    info.HashLen,
		"bcryptCost": info.BcryptCost,
		"summary":    info.Summary,
	}, nil
}
