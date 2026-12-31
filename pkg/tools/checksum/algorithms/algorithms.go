// Package algorithms describes the checksum algorithms LibreUtils offers: their
// identifiers, labels, groups, digest lengths and the ways their names are
// spelled. It is plain data with no dependencies, so that a tool's page can be
// built from it without carrying the code that computes them, which lives in
// package checksum.
package algorithms

import (
	"errors"
	"fmt"
	"strings"
)

// Supported algorithm identifiers.
const (
	AlgoBLAKE3     = "blake3"
	AlgoBLAKE2b256 = "blake2b-256"
	AlgoBLAKE2b512 = "blake2b-512"
	AlgoBLAKE2s256 = "blake2s-256"
	AlgoSHA224     = "sha224"
	AlgoSHA256     = "sha256"
	AlgoSHA384     = "sha384"
	AlgoSHA512     = "sha512"
	AlgoSHA512224  = "sha512-224"
	AlgoSHA512256  = "sha512-256"
	AlgoSHA3224    = "sha3-224"
	AlgoSHA3256    = "sha3-256"
	AlgoSHA3384    = "sha3-384"
	AlgoSHA3512    = "sha3-512"
	AlgoMD5        = "md5"
	AlgoSHA1       = "sha1"
	AlgoRIPEMD160  = "ripemd160"
	AlgoCRC32      = "crc32"
	AlgoCRC64ISO   = "crc64-iso"
	AlgoCRC64ECMA  = "crc64-ecma"
	AlgoAdler32    = "adler32"
	AlgoFNV1a32    = "fnv1a-32"
	AlgoFNV1a64    = "fnv1a-64"
	AlgoFNV1a128   = "fnv1a-128"
	AlgoXXHash64   = "xxhash64"
)

// Groups an algorithm belongs to, in the order the page shows them.
const (
	GroupModern = "modern"
	GroupSHA2   = "sha2"
	GroupSHA3   = "sha3"
	GroupLegacy = "legacy"
	GroupFast   = "fast"
)

// Info describes one algorithm.
type Info struct {
	// ID is the canonical identifier used everywhere else.
	ID string
	// Label is the name as people write it.
	Label string
	// Group is one of the Group constants.
	Group string
	// HexLen is the length of the digest in hexadecimal characters.
	HexLen int

	aliases []string
}

// GroupInfo names a group of algorithms and says how far to trust it.
type GroupInfo struct {
	ID    string
	Label string
	Note  string
}

var groups = []GroupInfo{
	{GroupModern, "Modern", "Current designs, fast in software and suited to verifying downloads."},
	{GroupSHA2, "SHA-2", "The standard family, most often published next to downloads."},
	{GroupSHA3, "SHA-3", "The Keccak family, structurally unrelated to SHA-2."},
	{GroupLegacy, "Legacy", "Broken or deprecated for security. Only for checking older downloads."},
	{GroupFast, "Fast / Checksums", "Detect accidental damage only. Anyone can forge a match."},
}

// catalog lists every algorithm in display order.
var catalog = []Info{
	{ID: AlgoBLAKE3, Label: "BLAKE3", Group: GroupModern, HexLen: 64},
	{ID: AlgoBLAKE2b256, Label: "BLAKE2b-256", Group: GroupModern, HexLen: 64},
	{ID: AlgoBLAKE2b512, Label: "BLAKE2b-512", Group: GroupModern, HexLen: 128, aliases: []string{"blake2b"}},
	{ID: AlgoBLAKE2s256, Label: "BLAKE2s-256", Group: GroupModern, HexLen: 64, aliases: []string{"blake2s"}},

	{ID: AlgoSHA224, Label: "SHA-224", Group: GroupSHA2, HexLen: 56},
	{ID: AlgoSHA256, Label: "SHA-256", Group: GroupSHA2, HexLen: 64},
	{ID: AlgoSHA384, Label: "SHA-384", Group: GroupSHA2, HexLen: 96},
	{ID: AlgoSHA512, Label: "SHA-512", Group: GroupSHA2, HexLen: 128},
	{ID: AlgoSHA512224, Label: "SHA-512/224", Group: GroupSHA2, HexLen: 56},
	{ID: AlgoSHA512256, Label: "SHA-512/256", Group: GroupSHA2, HexLen: 64},

	{ID: AlgoSHA3224, Label: "SHA3-224", Group: GroupSHA3, HexLen: 56},
	{ID: AlgoSHA3256, Label: "SHA3-256", Group: GroupSHA3, HexLen: 64},
	{ID: AlgoSHA3384, Label: "SHA3-384", Group: GroupSHA3, HexLen: 96},
	{ID: AlgoSHA3512, Label: "SHA3-512", Group: GroupSHA3, HexLen: 128},

	{ID: AlgoMD5, Label: "MD5", Group: GroupLegacy, HexLen: 32},
	{ID: AlgoSHA1, Label: "SHA-1", Group: GroupLegacy, HexLen: 40},
	{ID: AlgoRIPEMD160, Label: "RIPEMD-160", Group: GroupLegacy, HexLen: 40, aliases: []string{"rmd160", "rmd-160"}},

	{ID: AlgoCRC32, Label: "CRC32", Group: GroupFast, HexLen: 8},
	{ID: AlgoCRC64ISO, Label: "CRC64-ISO", Group: GroupFast, HexLen: 16},
	{ID: AlgoCRC64ECMA, Label: "CRC64-ECMA", Group: GroupFast, HexLen: 16, aliases: []string{"crc64xz", "crc64"}},
	{ID: AlgoAdler32, Label: "Adler-32", Group: GroupFast, HexLen: 8},
	{ID: AlgoFNV1a32, Label: "FNV-1a 32", Group: GroupFast, HexLen: 8},
	{ID: AlgoFNV1a64, Label: "FNV-1a 64", Group: GroupFast, HexLen: 16},
	{ID: AlgoFNV1a128, Label: "FNV-1a 128", Group: GroupFast, HexLen: 32},
	{ID: AlgoXXHash64, Label: "xxHash64", Group: GroupFast, HexLen: 16, aliases: []string{"xxh64"}},
}

// defaults are the algorithms a tool offers ticked: the ones that cover most
// checksums published next to downloads.
var defaults = []string{AlgoSHA256, AlgoSHA512, AlgoBLAKE3, AlgoMD5, AlgoSHA1, AlgoCRC32}

// byName maps every spelling that Canonical accepts, reduced to lower-case
// letters and digits, to its identifier.
var byName = func() map[string]string {
	m := make(map[string]string, 3*len(catalog))
	for _, info := range catalog {
		for _, name := range append([]string{info.ID, info.Label}, info.aliases...) {
			m[reduce(name)] = info.ID
		}
	}
	return m
}()

// reduce keeps the lower-case letters and digits of name.
func reduce(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ErrUnsupportedAlgorithm is returned when an unknown hash name is requested.
var ErrUnsupportedAlgorithm = errors.New("unsupported hash algorithm")

// Catalog describes every supported algorithm in display order.
func Catalog() []Info {
	out := make([]Info, len(catalog))
	for i, info := range catalog {
		info.aliases = nil
		out[i] = info
	}
	return out
}

// Groups describes the groups of the catalog in display order.
func Groups() []GroupInfo {
	return append([]GroupInfo(nil), groups...)
}

// Defaults returns the identifiers of the algorithms to offer ticked.
func Defaults() []string {
	return append([]string(nil), defaults...)
}

// IDs returns every identifier in display order.
func IDs() []string {
	ids := make([]string, len(catalog))
	for i, info := range catalog {
		ids[i] = info.ID
	}
	return ids
}

// Canonical maps an algorithm name or common alias ("SHA-256", "sha3_512",
// "SHA-512/256") to its canonical identifier. Case, spaces and punctuation
// are ignored.
func Canonical(name string) (string, error) {
	if id, ok := byName[reduce(name)]; ok {
		return id, nil
	}
	return "", fmt.Errorf("%w: %q", ErrUnsupportedAlgorithm, name)
}
