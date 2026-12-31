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

func newHasher(algo string) (hash.Hash, error) {
	switch strings.ToLower(strings.TrimSpace(algo)) {
	case AlgoMD5:
		return md5.New(), nil
	case AlgoSHA1, "sha-1":
		return sha1.New(), nil
	case AlgoSHA256, "sha-256":
		return sha256.New(), nil
	case AlgoSHA384, "sha-384":
		return sha512.New384(), nil
	case AlgoSHA512, "sha-512":
		return sha512.New(), nil
	case AlgoSHA3256, "sha3_256":
		return sha3.New256(), nil
	case AlgoSHA3512, "sha3_512":
		return sha3.New512(), nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedAlgorithm, algo)
	}
}

// Hash computes the lowercase hex digest of data using the named algorithm.
func Hash(algo string, data []byte) (string, error) {
	h, err := newHasher(algo)
	if err != nil {
		return "", err
	}
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil)), nil
}

// HashAll computes digests for all supported algorithms.
func HashAll(data []byte) map[string]string {
	algos := Algorithms()
	out := make(map[string]string, len(algos))
	for _, algo := range algos {
		digest, _ := Hash(algo, data)
		out[algo] = digest
	}
	return out
}

// Verify computes the digest for algo and compares it in constant time against expected.
func Verify(algo string, data []byte, expected string) (matched bool, actual string, err error) {
	actual, err = Hash(algo, data)
	if err != nil {
		return false, "", err
	}
	normExpected := strings.ToLower(strings.TrimSpace(expected))
	if len(normExpected) != len(actual) {
		return false, actual, nil
	}
	ok := subtle.ConstantTimeCompare([]byte(actual), []byte(normExpected)) == 1
	return ok, actual, nil
}
