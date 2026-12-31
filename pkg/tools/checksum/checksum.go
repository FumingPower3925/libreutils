// Package checksum computes and verifies message digests.
//
// It is pure Go on top of the standard library: no syscall/js and no external
// modules, so the same engine backs the WebAssembly worker, tests and any
// future command-line front end.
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
	"io"
	"strings"
)

// Supported algorithm identifiers.
const (
	AlgoMD5     = "md5"
	AlgoSHA1    = "sha1"
	AlgoSHA256  = "sha256"
	AlgoSHA384  = "sha384"
	AlgoSHA512  = "sha512"
	AlgoSHA3256 = "sha3-256"
	AlgoSHA3512 = "sha3-512"
)

// ErrUnsupportedAlgorithm is returned when an unknown hash name is requested.
var ErrUnsupportedAlgorithm = errors.New("unsupported hash algorithm")

// ErrNoAlgorithms is returned when a multi-hash is requested with no algorithm.
var ErrNoAlgorithms = errors.New("at least one hash algorithm is required")

// Algorithms returns all supported hash algorithm names in display order.
func Algorithms() []string {
	return []string{
		AlgoMD5,
		AlgoSHA1,
		AlgoSHA256,
		AlgoSHA384,
		AlgoSHA512,
		AlgoSHA3256,
		AlgoSHA3512,
	}
}

// Canonical maps an algorithm name or common alias ("SHA-256", "sha3_512") to
// its canonical identifier.
func Canonical(algo string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(algo)) {
	case AlgoMD5:
		return AlgoMD5, nil
	case AlgoSHA1, "sha-1":
		return AlgoSHA1, nil
	case AlgoSHA256, "sha-256":
		return AlgoSHA256, nil
	case AlgoSHA384, "sha-384":
		return AlgoSHA384, nil
	case AlgoSHA512, "sha-512":
		return AlgoSHA512, nil
	case AlgoSHA3256, "sha3_256":
		return AlgoSHA3256, nil
	case AlgoSHA3512, "sha3_512":
		return AlgoSHA3512, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnsupportedAlgorithm, algo)
	}
}

func newHasher(canonical string) hash.Hash {
	switch canonical {
	case AlgoMD5:
		return md5.New()
	case AlgoSHA1:
		return sha1.New()
	case AlgoSHA256:
		return sha256.New()
	case AlgoSHA384:
		return sha512.New384()
	case AlgoSHA512:
		return sha512.New()
	case AlgoSHA3256:
		return sha3.New256()
	case AlgoSHA3512:
		return sha3.New512()
	default:
		return nil
	}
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
