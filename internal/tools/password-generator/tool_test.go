package passwordgenerator

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/password"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
	if string(Tool.Data[0].Data) != password.WordlistText() {
		t.Error("the published word list is not the one the Go package embeds")
	}
}

func TestSliderStaysInsideTheEngineLimits(t *testing.T) {
	if sliderMinLength < password.MinLength || sliderMaxLength > password.MaxLength ||
		password.DefaultLength < sliderMinLength || password.DefaultLength > sliderMaxLength {
		t.Errorf("slider %d..%d does not fit the engine's %d..%d with default %d",
			sliderMinLength, sliderMaxLength, password.MinLength, password.MaxLength, password.DefaultLength)
	}
}

type jsPassword struct {
	Length           int  `json:"length"`
	Lower            bool `json:"lower"`
	Upper            bool `json:"upper"`
	Digits           bool `json:"digits"`
	Symbols          bool `json:"symbols"`
	ExcludeAmbiguous bool `json:"excludeAmbiguous"`
}

func (p jsPassword) options() password.PasswordOptions {
	return password.PasswordOptions{Length: p.Length, Lowercase: p.Lower, Uppercase: p.Upper, Digits: p.Digits, Symbols: p.Symbols, ExcludeAmbiguous: p.ExcludeAmbiguous}
}

type jsPassphrase struct {
	Words         int    `json:"words"`
	Separator     string `json:"separator"`
	Capitalize    bool   `json:"capitalize"`
	IncludeNumber bool   `json:"includeNumber"`
}

func (p jsPassphrase) options() password.PassphraseOptions {
	return password.PassphraseOptions{Words: p.Words, Separator: p.Separator, Capitalize: p.Capitalize, IncludeNumber: p.IncludeNumber}
}

type jsResult[T any] struct {
	Value *T      `json:"value"`
	Error *string `json:"error"`
}

// The script must draw passwords by the engine's rules and report the
// engine's entropy for them, for every combination of options.
func TestScriptMatchesEngine(t *testing.T) {
	var passwords []jsPassword
	for _, length := range []int{password.MinLength - 1, password.MinLength, 8, password.DefaultLength, 64, password.MaxLength, password.MaxLength + 1} {
		for mask := range 1 << 5 {
			passwords = append(passwords, jsPassword{Length: length, Lower: mask&1 != 0, Upper: mask&2 != 0, Digits: mask&4 != 0, Symbols: mask&8 != 0, ExcludeAmbiguous: mask&16 != 0})
		}
	}
	var passphrases []jsPassphrase
	for words := password.MinWords - 1; words <= password.MaxWords+1; words++ {
		for _, separator := range []string{"", "-", " ", ". .", "_", "–", "x", "7", "-a-", "\t", "123456789", "········", "····", "é"} {
			for mask := range 1 << 2 {
				passphrases = append(passphrases, jsPassphrase{Words: words, Separator: separator, Capitalize: mask&1 != 0, IncludeNumber: mask&2 != 0})
			}
		}
	}
	strengths := []float64{0, 31.9, 32, 49.99, 50, 71.9, 72, 99.9, 100, 500}

	request := map[string]any{
		"wordlist": password.WordlistText(), "passwords": passwords, "passphrases": passphrases,
		"strengths": strengths, "samples": 12, "bounds": []int{1, 2, 3, 100, 7776},
	}
	var got struct {
		Charsets         map[string]string
		Ambiguous        string
		Limits           map[string]int
		DefaultSeparator string
		WordCount        int
		Passwords        []struct {
			Entropy jsResult[float64]
			Samples jsResult[[]string]
		}
		Passphrases []struct {
			Entropy jsResult[float64]
			Samples jsResult[[]string]
		}
		Strengths []string
		Indexes   [][]int
	}
	jstest.Run(t, "testdata/parity.mjs", request, &got)

	// Constants.
	wantSets := map[string]string{"lower": password.CharsetLower, "upper": password.CharsetUpper, "digits": password.CharsetDigits, "symbols": password.CharsetSymbols}
	for name, want := range wantSets {
		if got.Charsets[name] != want {
			t.Errorf("character set %s is %q in the script, %q in the engine", name, got.Charsets[name], want)
		}
	}
	wantLimits := map[string]int{"minLength": password.MinLength, "maxLength": password.MaxLength, "minWords": password.MinWords,
		"maxWords": password.MaxWords, "maxSeparatorBytes": password.MaxSeparatorLength, "numberRange": 100}
	for name, want := range wantLimits {
		if got.Limits[name] != want {
			t.Errorf("limit %s is %d in the script, %d in the engine", name, got.Limits[name], want)
		}
	}
	if len(got.Charsets) != len(wantSets) || len(got.Limits) != len(wantLimits) || got.Ambiguous != password.AmbiguousChars || got.DefaultSeparator != password.DefaultSeparator {
		t.Errorf("constants differ: %+v %q %q", got.Limits, got.Ambiguous, got.DefaultSeparator)
	}
	if got.WordCount != password.WordCount() {
		t.Errorf("the script reads %d words from the list, the engine %d", got.WordCount, password.WordCount())
	}

	// Passwords.
	for i, js := range passwords {
		opts := js.options()
		want, wantErr := password.EstimatePasswordEntropy(opts)
		result := got.Passwords[i]
		if (wantErr != nil) != (result.Entropy.Error != nil) || (wantErr != nil) != (result.Samples.Error != nil) {
			t.Errorf("%+v: the engine says %v, the script %v", js, wantErr, result.Entropy.Error)
			continue
		}
		if wantErr != nil {
			continue
		}
		if math.Abs(*result.Entropy.Value-want.Bits) > 1e-9 {
			t.Errorf("%+v: entropy %v in the script, %v in the engine", js, *result.Entropy.Value, want.Bits)
		}
		var sets []string
		for _, set := range []struct {
			on    bool
			chars string
		}{{js.Lower, password.CharsetLower}, {js.Upper, password.CharsetUpper}, {js.Digits, password.CharsetDigits}, {js.Symbols, password.CharsetSymbols}} {
			if set.on {
				chars := set.chars
				if js.ExcludeAmbiguous {
					chars = strings.Map(func(r rune) rune {
						if strings.ContainsRune(password.AmbiguousChars, r) {
							return -1
						}
						return r
					}, chars)
				}
				sets = append(sets, chars)
			}
		}
		pool := strings.Join(sets, "")
		for _, sample := range *result.Samples.Value {
			if len(sample) != js.Length || strings.Trim(sample, pool) != "" {
				t.Errorf("%+v: %q is not %d characters of the pool", js, sample, js.Length)
			}
			for _, set := range sets {
				if !strings.ContainsAny(sample, set) {
					t.Errorf("%+v: %q has no character of %q", js, sample, set)
				}
			}
		}
	}

	// Passphrases.
	words := map[string]bool{}
	for word := range strings.FieldsSeq(password.WordlistText()) {
		words[word] = true
	}
	for i, js := range passphrases {
		opts := js.options()
		want, wantErr := password.EstimatePassphraseEntropy(opts)
		result := got.Passphrases[i]
		if (wantErr != nil) != (result.Entropy.Error != nil) || (wantErr != nil) != (result.Samples.Error != nil) {
			t.Errorf("%+v: the engine says %v, the script %v / %v", js, wantErr, quote(result.Entropy.Error), quote(result.Samples.Error))
			continue
		}
		if wantErr != nil {
			continue
		}
		if math.Abs(*result.Entropy.Value-want.Bits) > 1e-9 {
			t.Errorf("%+v: entropy %v in the script, %v in the engine", js, *result.Entropy.Value, want.Bits)
		}
		separator := js.Separator
		if separator == "" {
			separator = password.DefaultSeparator
		}
		for _, sample := range *result.Samples.Value {
			if separator == "-" && strings.ContainsAny(strings.ToLower(sample), "-") && hyphenated(sample, js.Words) {
				// EFF's list holds four words with a hyphen of their own, which the
				// default separator cannot tell apart; the other samples cover the rest.
				continue
			}
			parts := strings.Split(sample, separator)
			if len(parts) != js.Words {
				t.Errorf("%+v: %q has %d parts", js, sample, len(parts))
				continue
			}
			numbers := 0
			for _, part := range parts {
				word := strings.TrimRight(part, "0123456789")
				if number := part[len(word):]; number != "" {
					numbers++
					if n, err := strconv.Atoi(number); err != nil || n < 0 || n > 99 || strconv.Itoa(n) != number {
						t.Errorf("%+v: %q carries the number %q", js, sample, number)
					}
				}
				if js.Capitalize {
					if word == "" || word[:1] != strings.ToUpper(word[:1]) {
						t.Errorf("%+v: %q is not capitalized", js, sample)
					}
					word = strings.ToLower(word[:1]) + word[1:]
				}
				if !words[word] {
					t.Errorf("%+v: %q is not a word of the list (from %q)", js, word, sample)
				}
			}
			if wantNumbers := map[bool]int{true: 1, false: 0}[js.IncludeNumber]; numbers != wantNumbers {
				t.Errorf("%+v: %q carries %d numbers, want %d", js, sample, numbers, wantNumbers)
			}
		}
	}

	for i, bits := range strengths {
		if got.Strengths[i] != password.Strength(bits) {
			t.Errorf("%v bits is %q in the script, %q in the engine", bits, got.Strengths[i], password.Strength(bits))
		}
	}

	// randomIndex stays inside its bound and reaches both ends of it.
	for i, bound := range []int{1, 2, 3, 100, 7776} {
		seen := map[int]bool{}
		for _, v := range got.Indexes[i] {
			if v < 0 || v >= bound {
				t.Fatalf("randomIndex(%d) returned %d", bound, v)
			}
			seen[v] = true
		}
		if bound <= 100 && len(seen) != bound {
			t.Errorf("randomIndex(%d) produced only %d different values in 2000 draws", bound, len(seen))
		}
	}
}

func quote(s *string) string {
	if s == nil {
		return "no error"
	}
	return strconv.Quote(*s)
}

// hyphenated reports whether a sample drawn with the "-" separator holds one
// of the four hyphenated words of the EFF list, so that splitting it on the
// separator would not give back the words.
func hyphenated(sample string, words int) bool {
	for _, w := range []string{"drop-down", "felt-tip", "t-shirt", "yo-yo"} {
		if strings.Contains(strings.ToLower(sample), w) {
			return true
		}
	}
	return false
}
