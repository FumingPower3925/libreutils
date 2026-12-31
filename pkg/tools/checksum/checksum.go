// Package checksum computes and verifies message digests and checksums.
//
// It is pure Go: no syscall/js and no cgo, so the same engine backs the
// WebAssembly worker, tests and any future command-line front end. Besides the
// standard library it uses golang.org/x/crypto (BLAKE2 and RIPEMD-160),
// lukechampine.com/blake3 and github.com/cespare/xxhash/v2; this package is
// the only one allowed to import them.
package checksum

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"hash/adler32"
	"hash/crc32"
	"hash/crc64"
	"hash/fnv"
	"io"
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/checksum/algorithms"
	"github.com/cespare/xxhash/v2"
	"golang.org/x/crypto/blake2b"
	"golang.org/x/crypto/blake2s"
	//nolint:staticcheck,gosec // SA1019, G507: RIPEMD-160 is deprecated for new designs, but some projects still publish it next to their downloads, and verifying such a checksum is the whole point.
	"golang.org/x/crypto/ripemd160"
	"lukechampine.com/blake3"
)

// The identifiers, described in package algorithms.
const (
	AlgoBLAKE3     = algorithms.AlgoBLAKE3
	AlgoBLAKE2b256 = algorithms.AlgoBLAKE2b256
	AlgoBLAKE2b512 = algorithms.AlgoBLAKE2b512
	AlgoBLAKE2s256 = algorithms.AlgoBLAKE2s256
	AlgoSHA224     = algorithms.AlgoSHA224
	AlgoSHA256     = algorithms.AlgoSHA256
	AlgoSHA384     = algorithms.AlgoSHA384
	AlgoSHA512     = algorithms.AlgoSHA512
	AlgoSHA512224  = algorithms.AlgoSHA512224
	AlgoSHA512256  = algorithms.AlgoSHA512256
	AlgoSHA3224    = algorithms.AlgoSHA3224
	AlgoSHA3256    = algorithms.AlgoSHA3256
	AlgoSHA3384    = algorithms.AlgoSHA3384
	AlgoSHA3512    = algorithms.AlgoSHA3512
	AlgoMD5        = algorithms.AlgoMD5
	AlgoSHA1       = algorithms.AlgoSHA1
	AlgoRIPEMD160  = algorithms.AlgoRIPEMD160
	AlgoCRC32      = algorithms.AlgoCRC32
	AlgoCRC64ISO   = algorithms.AlgoCRC64ISO
	AlgoCRC64ECMA  = algorithms.AlgoCRC64ECMA
	AlgoAdler32    = algorithms.AlgoAdler32
	AlgoFNV1a32    = algorithms.AlgoFNV1a32
	AlgoFNV1a64    = algorithms.AlgoFNV1a64
	AlgoFNV1a128   = algorithms.AlgoFNV1a128
	AlgoXXHash64   = algorithms.AlgoXXHash64
	GroupModern    = algorithms.GroupModern
	GroupSHA2      = algorithms.GroupSHA2
	GroupSHA3      = algorithms.GroupSHA3
	GroupLegacy    = algorithms.GroupLegacy
	GroupFast      = algorithms.GroupFast
)

// Info and GroupInfo describe an algorithm and a group of them.
type (
	Info      = algorithms.Info
	GroupInfo = algorithms.GroupInfo
)

// ErrUnsupportedAlgorithm is returned when an unknown hash name is requested.
var ErrUnsupportedAlgorithm = algorithms.ErrUnsupportedAlgorithm

// ErrNoAlgorithms is returned when a multi-hash is requested with no algorithm.
var ErrNoAlgorithms = errors.New("at least one hash algorithm is required")

// Catalog describes every supported algorithm in display order.
func Catalog() []Info { return algorithms.Catalog() }

// Groups describes the groups of the catalog in display order.
func Groups() []GroupInfo { return algorithms.Groups() }

// Defaults returns the identifiers of the algorithms to offer ticked.
func Defaults() []string { return algorithms.Defaults() }

// Algorithms returns all supported hash algorithm names in display order.
func Algorithms() []string { return algorithms.IDs() }

// Canonical maps an algorithm name or common alias to its canonical identifier.
func Canonical(name string) (string, error) { return algorithms.Canonical(name) }

func newBLAKE2b(size int) func() hash.Hash {
	return func() hash.Hash {
		h, err := blake2b.New(size, nil)
		if err != nil {
			panic(err) // unreachable: the sizes used are valid
		}
		return h
	}
}

func newBLAKE2s() hash.Hash {
	h, err := blake2s.New256(nil)
	if err != nil {
		panic(err) // unreachable: a nil key is valid
	}
	return h
}

// builders makes a fresh hash for every algorithm of the catalog.
var builders = map[string]func() hash.Hash{
	AlgoBLAKE3:     func() hash.Hash { return blake3.New(32, nil) },
	AlgoBLAKE2b256: newBLAKE2b(32),
	AlgoBLAKE2b512: newBLAKE2b(64),
	AlgoBLAKE2s256: newBLAKE2s,
	AlgoSHA224:     sha256.New224,
	AlgoSHA256:     sha256.New,
	AlgoSHA384:     sha512.New384,
	AlgoSHA512:     sha512.New,
	AlgoSHA512224:  sha512.New512_224,
	AlgoSHA512256:  sha512.New512_256,
	AlgoSHA3224:    func() hash.Hash { return sha3.New224() },
	AlgoSHA3256:    func() hash.Hash { return sha3.New256() },
	AlgoSHA3384:    func() hash.Hash { return sha3.New384() },
	AlgoSHA3512:    func() hash.Hash { return sha3.New512() },
	AlgoMD5:        md5.New,
	AlgoSHA1:       sha1.New,
	AlgoRIPEMD160:  ripemd160.New,
	AlgoCRC32:      func() hash.Hash { return crc32.NewIEEE() },
	AlgoCRC64ISO:   func() hash.Hash { return crc64.New(crc64.MakeTable(crc64.ISO)) },
	AlgoCRC64ECMA:  func() hash.Hash { return crc64.New(crc64.MakeTable(crc64.ECMA)) },
	AlgoAdler32:    func() hash.Hash { return adler32.New() },
	AlgoFNV1a32:    func() hash.Hash { return fnv.New32a() },
	AlgoFNV1a64:    func() hash.Hash { return fnv.New64a() },
	AlgoFNV1a128:   fnv.New128a,
	AlgoXXHash64:   func() hash.Hash { return xxhash.New() },
}

func newHasher(canonical string) hash.Hash {
	if build, ok := builders[canonical]; ok {
		return build()
	}
	return nil
}

// MultiHasher feeds every written byte to several hash functions, so any
// number of digests costs a single pass over the input. It implements
// io.Writer and is not safe for concurrent use.
type MultiHasher struct {
	algos  []string
	hashes []hash.Hash
	n      int64
}

// NewMulti returns a MultiHasher for the named algorithms. Aliases are
// accepted and duplicates are collapsed. It fails on an unknown name or when
// no algorithm is given.
func NewMulti(algos ...string) (*MultiHasher, error) {
	if len(algos) == 0 {
		return nil, ErrNoAlgorithms
	}
	m := &MultiHasher{}
	seen := make(map[string]bool, len(algos))
	for _, a := range algos {
		name, err := Canonical(a)
		if err != nil {
			return nil, err
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		m.algos = append(m.algos, name)
		m.hashes = append(m.hashes, newHasher(name))
	}
	return m, nil
}

// Write adds p to every running digest. It never fails.
func (m *MultiHasher) Write(p []byte) (int, error) {
	for _, h := range m.hashes {
		h.Write(p)
	}
	m.n += int64(len(p))
	return len(p), nil
}

// Algorithms returns the canonical algorithm names in request order.
func (m *MultiHasher) Algorithms() []string {
	return append([]string(nil), m.algos...)
}

// Size returns the number of bytes written so far.
func (m *MultiHasher) Size() int64 {
	return m.n
}

// Sums returns the lowercase hex digest for every algorithm. It does not
// reset the hasher, so more data can be written afterwards.
func (m *MultiHasher) Sums() map[string]string {
	out := make(map[string]string, len(m.algos))
	for i, name := range m.algos {
		out[name] = hex.EncodeToString(m.hashes[i].Sum(nil))
	}
	return out
}

// Hash computes the lowercase hex digest of data using the named algorithm.
func Hash(algo string, data []byte) (string, error) {
	m, err := NewMulti(algo)
	if err != nil {
		return "", err
	}
	_, _ = m.Write(data)
	return m.Sums()[m.algos[0]], nil
}

// HashAll computes digests for all supported algorithms in one pass.
func HashAll(data []byte) map[string]string {
	m, err := NewMulti(Algorithms()...)
	if err != nil {
		panic(err) // unreachable: Algorithms only lists supported names
	}
	_, _ = m.Write(data)
	return m.Sums()
}

// HashReader streams r through the named algorithm and returns its digest.
func HashReader(algo string, r io.Reader) (string, error) {
	sums, err := HashMultiReader(r, algo)
	if err != nil {
		return "", err
	}
	for _, digest := range sums {
		return digest, nil
	}
	return "", ErrNoAlgorithms
}

// HashAllReader streams r once and returns the digest of every supported
// algorithm.
func HashAllReader(r io.Reader) (map[string]string, error) {
	return HashMultiReader(r, Algorithms()...)
}

// HashMultiReader streams r once through the named algorithms.
func HashMultiReader(r io.Reader, algos ...string) (map[string]string, error) {
	m, err := NewMulti(algos...)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(m, r); err != nil {
		return nil, fmt.Errorf("read input: %w", err)
	}
	return m.Sums(), nil
}

// Verify computes the digest for algo and compares it in constant time against expected.
func Verify(algo string, data []byte, expected string) (matched bool, actual string, err error) {
	actual, err = Hash(algo, data)
	if err != nil {
		return false, "", err
	}
	return Equal(actual, expected), actual, nil
}

// Equal reports whether two hex digests match, ignoring case and surrounding
// whitespace, in time independent of where they differ.
func Equal(a, b string) bool {
	na := strings.ToLower(strings.TrimSpace(a))
	nb := strings.ToLower(strings.TrimSpace(b))
	if na == "" || len(na) != len(nb) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(na), []byte(nb)) == 1
}
