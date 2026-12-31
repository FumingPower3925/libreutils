// Package password generates passwords and passphrases with a CSPRNG and
// reports the exact entropy of what it generates.
//
// Strength is always derived from the generation policy, never guessed from
// the characters of a finished password: a string that merely looks random
// says nothing about how it was chosen.
//
// The package is pure Go on top of the standard library: no syscall/js and no
// external modules.
package password

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Character sets a password can draw from.
const (
	CharsetLower   = "abcdefghijklmnopqrstuvwxyz"
	CharsetUpper   = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	CharsetDigits  = "0123456789"
	CharsetSymbols = "!@#$%^&*()-_=+[]{}|;:,.<>?"
	// AmbiguousChars are the look-alike characters dropped by
	// PasswordOptions.ExcludeAmbiguous.
	AmbiguousChars = "Il1O0"
)

// Bounds and defaults shared with the web interface.
const (
	MinLength     = 4
	MaxLength     = 256
	DefaultLength = 20

	MinWords     = 4
	MaxWords     = 12
	DefaultWords = 6

	// DefaultSeparator joins passphrase words when none is given.
	DefaultSeparator = "-"
	// MaxSeparatorLength is the longest separator accepted, in bytes.
	MaxSeparatorLength = 8
	// numberRange is how many values the optional passphrase number can take.
	numberRange = 100
)

// Strength labels, from weakest to strongest.
const (
	StrengthWeak       = "Weak"
	StrengthFair       = "Fair"
	StrengthGood       = "Good"
	StrengthStrong     = "Strong"
	StrengthVeryStrong = "Very Strong"
)

var (
	// ErrLength is returned for a password length outside MinLength..MaxLength.
	ErrLength = fmt.Errorf("password length must be between %d and %d", MinLength, MaxLength)
	// ErrNoCharset is returned when no character set is enabled.
	ErrNoCharset = errors.New("at least one character set must be enabled")
	// ErrWordCount is returned for a word count outside MinWords..MaxWords.
	ErrWordCount = fmt.Errorf("word count must be between %d and %d", MinWords, MaxWords)
	// ErrSeparator is returned for a separator that would make a passphrase ambiguous.
	ErrSeparator = fmt.Errorf("separator must be at most %d bytes with no letters, digits or control characters", MaxSeparatorLength)
)

// wordlistText is the word list of the original LibreUtils password
// generator, one lowercase word per line.
//
//go:embed wordlist.txt
var wordlistText string

var wordlist = sync.OnceValue(func() []string {
	return strings.Fields(wordlistText)
})

// WordlistText returns the embedded word list exactly as stored: one
// lowercase word per line. The site generator publishes these same bytes so
// the browser picks from the list the Go code uses.
func WordlistText() string {
	return wordlistText
}

// WordCount returns the number of words a passphrase is drawn from.
func WordCount() int {
	return len(wordlist())
}

// PasswordOptions configures random password generation.
type PasswordOptions struct {
	Length           int
	Uppercase        bool
	Lowercase        bool
	Digits           bool
	Symbols          bool
	ExcludeAmbiguous bool
}

// PassphraseOptions configures passphrase generation.
type PassphraseOptions struct {
	// Words is the number of words, MinWords..MaxWords.
	Words int
	// Separator joins the words. Empty selects DefaultSeparator.
	Separator string
	// Capitalize upper-cases the first letter of every word. It is a fixed
	// rule, so it adds no entropy.
	Capitalize bool
	// IncludeNumber appends a number from 0 to 99 to one randomly chosen word.
	IncludeNumber bool
}

// EntropyReport describes how hard a generated secret is to guess.
type EntropyReport struct {
	// Bits is the base-2 logarithm of the number of equally likely outcomes.
	Bits float64 `json:"bits"`
	// Strength is the label for Bits; see Strength.
	Strength string `json:"strength"`
}

// Strength maps entropy in bits to a label: at least 100 bits is "Very
// Strong", 72 "Strong", 50 "Good", 32 "Fair", and anything less "Weak".
func Strength(bits float64) string {
	switch {
	case bits >= 100:
		return StrengthVeryStrong
	case bits >= 72:
		return StrengthStrong
	case bits >= 50:
		return StrengthGood
	case bits >= 32:
		return StrengthFair
	default:
		return StrengthWeak
	}
}

func report(bits float64) EntropyReport {
	return EntropyReport{Bits: bits, Strength: Strength(bits)}
}

// charsets returns the enabled character sets after validation.
func (o PasswordOptions) charsets() ([]string, error) {
	if o.Length < MinLength || o.Length > MaxLength {
		return nil, ErrLength
	}
	var sets []string
	for _, set := range []struct {
		enabled bool
		chars   string
	}{
		{o.Lowercase, CharsetLower},
		{o.Uppercase, CharsetUpper},
		{o.Digits, CharsetDigits},
		{o.Symbols, CharsetSymbols},
	} {
		if set.enabled {
			sets = append(sets, filterAmbiguous(set.chars, o.ExcludeAmbiguous))
		}
	}
	if len(sets) == 0 {
		return nil, ErrNoCharset
	}
	return sets, nil
}

func filterAmbiguous(set string, exclude bool) string {
	if !exclude {
		return set
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(AmbiguousChars, r) {
			return -1
		}
		return r
	}, set)
}

// GeneratePassword returns a random password drawn with crypto/rand.
//
// Every character is picked uniformly from the pooled character sets, and a
// candidate is discarded and redrawn until it holds at least one character of
// each enabled set. The result is therefore uniform over all passwords that
// satisfy the options, which is what makes EstimatePasswordEntropy exact.
func GeneratePassword(opts PasswordOptions) (string, error) {
	sets, err := opts.charsets()
	if err != nil {
		return "", err
	}
	pool := strings.Join(sets, "")
	out := make([]byte, opts.Length)
	for {
		for i := range out {
			out[i] = pool[randIndex(len(pool))]
		}
		if coversEvery(out, sets) {
			return string(out), nil
		}
	}
}

func coversEvery(candidate []byte, sets []string) bool {
	for _, set := range sets {
		if !bytes.ContainsAny(candidate, set) {
			return false
		}
	}
	return true
}

// EstimatePasswordEntropy returns the entropy of the passwords that
// GeneratePassword produces for opts.
//
// With a pool of P characters and length L there are P^L strings, of which
// only those holding at least one character of each enabled set are produced.
// Their number follows from inclusion-exclusion over the sets left out:
//
//	valid = Σ over subsets S of the enabled sets of (-1)^|S| · (P - |chars of S|)^L
//
// The entropy is log2(valid), computed here as L·log2(P) + log2(valid / P^L)
// so that nothing overflows.
func EstimatePasswordEntropy(opts PasswordOptions) (EntropyReport, error) {
	sets, err := opts.charsets()
	if err != nil {
		return EntropyReport{}, err
	}
	pool := 0
	for _, set := range sets {
		pool += len(set)
	}

	// accepted is the fraction of all P^L strings that cover every set.
	accepted := 0.0
	for mask := range 1 << len(sets) {
		excluded, sign := 0, 1.0
		for i, set := range sets {
			if mask&(1<<i) != 0 {
				excluded += len(set)
				sign = -sign
			}
		}
		accepted += sign * math.Pow(float64(pool-excluded)/float64(pool), float64(opts.Length))
	}

	return report(float64(opts.Length)*math.Log2(float64(pool)) + math.Log2(accepted)), nil
}

func (o PassphraseOptions) separator() (string, error) {
	if o.Words < MinWords || o.Words > MaxWords {
		return "", ErrWordCount
	}
	sep := o.Separator
	if sep == "" {
		return DefaultSeparator, nil
	}
	if len(sep) > MaxSeparatorLength || !utf8.ValidString(sep) {
		return "", ErrSeparator
	}
	// A separator made of letters or digits could be read as part of a word
	// or of the number, so two different draws could give the same passphrase.
	for _, r := range sep {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsControl(r) {
			return "", ErrSeparator
		}
	}
	return sep, nil
}

// GeneratePassphrase returns a passphrase of words drawn independently and
// uniformly from the embedded word list with crypto/rand.
func GeneratePassphrase(opts PassphraseOptions) (string, error) {
	sep, err := opts.separator()
	if err != nil {
		return "", err
	}
	list := wordlist()
	chosen := make([]string, opts.Words)
	for i := range chosen {
		word := list[randIndex(len(list))]
		if opts.Capitalize {
			word = strings.ToUpper(word[:1]) + word[1:]
		}
		chosen[i] = word
	}
	if opts.IncludeNumber {
		pos := randIndex(len(chosen))
		chosen[pos] += strconv.Itoa(randIndex(numberRange))
	}
	return strings.Join(chosen, sep), nil
}

// EstimatePassphraseEntropy returns the entropy of the passphrases that
// GeneratePassphrase produces for opts:
//
//	words · log2(WordCount()) + log2(100 · words)   (the last term only with IncludeNumber)
//
// The number contributes its 100 values times the choice of the word it is
// attached to. Capitalisation and the separator are fixed and add nothing.
func EstimatePassphraseEntropy(opts PassphraseOptions) (EntropyReport, error) {
	if _, err := opts.separator(); err != nil {
		return EntropyReport{}, err
	}
	bits := float64(opts.Words) * math.Log2(float64(WordCount()))
	if opts.IncludeNumber {
		bits += math.Log2(float64(numberRange * opts.Words))
	}
	return report(bits), nil
}

// randIndex returns a uniformly distributed integer in [0, n) from
// crypto/rand. Values below 2^32 mod n are rejected so that every result is
// exactly equally likely; a plain remainder would favour the small ones.
func randIndex(n int) int {
	if n <= 0 || uint64(n) > math.MaxUint32 {
		panic("password: random bound out of range")
	}
	bound := uint32(n)
	threshold := -bound % bound // 2^32 mod bound
	var buf [4]byte
	for {
		// crypto/rand.Read never fails: it aborts the program instead of
		// returning unpredictable-looking but weak bytes.
		rand.Read(buf[:])
		if v := binary.LittleEndian.Uint32(buf[:]); v >= threshold {
			return int(v % bound)
		}
	}
}
