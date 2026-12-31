package envelope

// LUE2 format identifiers, parameter defaults and bounds. This file uses only
// the Go standard library so host and UI packages can reference LUE2 metadata
// without compiling golang.org/x/crypto; the v2 AEAD/KDF engine lives in
// pkg/tools/envelope/v2.
const (
	// MagicV2 identifies a LibreUtils v2 binary envelope.
	MagicV2 = "LUE2"
	// VersionV2 is the v2 binary envelope format version.
	VersionV2 byte = 2

	// FlagIsFile marks an envelope whose payload came from a file.
	FlagIsFile byte = 1 << 0
	// FlagHasAAD marks an envelope authenticated with non-empty user AAD.
	FlagHasAAD byte = 1 << 1

	// DefaultArgon2Time, DefaultArgon2MemoryKiB and DefaultArgon2Threads are
	// the default Argon2id parameters: OWASP-aligned and safe for WebAssembly
	// linear memory (32 MiB, 3 passes, 1 lane).
	DefaultArgon2Time      uint16 = 3
	DefaultArgon2MemoryKiB uint32 = 32 * 1024
	DefaultArgon2Threads   uint8  = 1

	// Argon2id parameter bounds enforced on both encrypt and decrypt so a
	// crafted header cannot downgrade security or exhaust browser memory.
	MinArgon2Time      uint16 = 1
	MaxArgon2Time      uint16 = 16
	MinArgon2MemoryKiB uint32 = 8 * 1024
	MaxArgon2MemoryKiB uint32 = 128 * 1024
	MinArgon2Threads   uint8  = 1
	MaxArgon2Threads   uint8  = 8

	// DefaultPBKDF2SHA512Iterations is the OWASP PBKDF2-HMAC-SHA512 work factor.
	DefaultPBKDF2SHA512Iterations uint32 = 210_000

	// DefaultScryptLogN, DefaultScryptR and DefaultScryptP give N=32768, r=8,
	// p=1 (32 MiB), safe for WebAssembly linear memory.
	DefaultScryptLogN uint8 = 15
	DefaultScryptR    uint8 = 8
	DefaultScryptP    uint8 = 1

	// scrypt parameter bounds enforced on both encrypt and decrypt.
	MinScryptLogN   uint8  = 12
	MaxScryptLogN   uint8  = 17
	MinScryptR      uint8  = 1
	MaxScryptR      uint8  = 16
	MinScryptP      uint8  = 1
	MaxScryptP      uint8  = 8
	MaxScryptMemory uint64 = 128 << 20

	// ArmorHeader and ArmorFooter delimit ASCII-armored envelopes.
	ArmorHeader = "-----BEGIN LIBREUTILS ENCRYPTED MESSAGE-----"
	ArmorFooter = "-----END LIBREUTILS ENCRYPTED MESSAGE-----"
)
