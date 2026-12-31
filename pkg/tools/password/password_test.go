package password

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"regexp"
	"strings"
	"testing"
)

// wordlistSHA256 pins the embedded list to the exact 7,776 words of the
// EFF Large Wordlist (CC-BY-3.0), unmodified apart from the dice numbers. Any edit to wordlist.txt changes
// the entropy every user is shown, so it must be a deliberate one.
const wordlistSHA256 = "6d557f0693958fb5e650b68b5bee585eb82cf4da32965505c789e924743bc522"

func TestWordlistIsTheEFFLargeList(t *testing.T) {
	sum := sha256.Sum256([]byte(WordlistText()))
	if got := hex.EncodeToString(sum[:]); got != wordlistSHA256 {
		t.Fatalf("wordlist.txt sha256 = %s, want %s", got, wordlistSHA256)
	}
	if WordCount() != 7776 {
		t.Fatalf("WordCount() = %d, want 7776", WordCount())
	}
	if !strings.HasSuffix(WordlistText(), "\n") || strings.Contains(WordlistText(), "\r") {
		t.Fatal("wordlist.txt must use LF line endings and end with a newline")
	}
	if lines := strings.Count(WordlistText(), "\n"); lines != WordCount() {
		t.Fatalf("wordlist.txt has %d lines for %d words", lines, WordCount())
	}

	// EFF's list has four compounds with a hyphen of their own.
	word := regexp.MustCompile(`^([a-z]{3,10}|drop-down|felt-tip|t-shirt|yo-yo)$`)
	seen := make(map[string]bool, WordCount())
	for _, w := range wordlist() {
		if !word.MatchString(w) {
			t.Errorf("word %q is not 3-10 lowercase ASCII letters or one of EFF's four hyphenated compounds", w)
		}
		if seen[w] {
			t.Errorf("word %q is listed twice", w)
		}
		seen[w] = true
	}
}

func TestGeneratePassword(t *testing.T) {
	all := PasswordOptions{Length: 24, Uppercase: true, Lowercase: true, Digits: true, Symbols: true, ExcludeAmbiguous: true}
	pw1, err := GeneratePassword(all)
	if err != nil {
		t.Fatalf("GeneratePassword: %v", err)
	}
	pw2, err := GeneratePassword(all)
	if err != nil {
		t.Fatalf("GeneratePassword #2: %v", err)
	}
	if len(pw1) != 24 || len(pw2) != 24 {
		t.Fatalf("lengths = %d, %d, want 24", len(pw1), len(pw2))
	}
	if pw1 == pw2 {
		t.Fatal("two random 24-character passwords collided")
	}

	cases := []struct {
		name string
		opts PasswordOptions
		sets []string
	}{
		{"all sets, shortest", PasswordOptions{Length: MinLength, Uppercase: true, Lowercase: true, Digits: true, Symbols: true}, []string{CharsetLower, CharsetUpper, CharsetDigits, CharsetSymbols}},
		{"all sets, no ambiguous", PasswordOptions{Length: 6, Uppercase: true, Lowercase: true, Digits: true, Symbols: true, ExcludeAmbiguous: true}, []string{"abcdefghijkmnopqrstuvwxyz", "ABCDEFGHJKLMNPQRSTUVWXYZ", "23456789", CharsetSymbols}},
		{"digits only", PasswordOptions{Length: 12, Digits: true}, []string{CharsetDigits}},
		{"letters", PasswordOptions{Length: 9, Uppercase: true, Lowercase: true}, []string{CharsetLower, CharsetUpper}},
		{"longest", PasswordOptions{Length: MaxLength, Lowercase: true, Symbols: true}, []string{CharsetLower, CharsetSymbols}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool := strings.Join(tc.sets, "")
			for range 300 {
				pw, err := GeneratePassword(tc.opts)
				if err != nil {
					t.Fatalf("GeneratePassword: %v", err)
				}
				if len(pw) != tc.opts.Length {
					t.Fatalf("len(%q) = %d, want %d", pw, len(pw), tc.opts.Length)
				}
				if i := strings.IndexFunc(pw, func(r rune) bool { return !strings.ContainsRune(pool, r) }); i >= 0 {
					t.Fatalf("password %q holds %q, which is outside the enabled sets", pw, pw[i])
				}
				for _, set := range tc.sets {
					if !strings.ContainsAny(pw, set) {
						t.Fatalf("password %q has no character from %q", pw, set)
					}
				}
			}
		})
	}

	for _, bad := range []PasswordOptions{
		{Length: MinLength - 1, Lowercase: true},
		{Length: MaxLength + 1, Lowercase: true},
		{Length: 0, Lowercase: true},
		{Length: -5, Lowercase: true},
	} {
		if _, err := GeneratePassword(bad); !errors.Is(err, ErrLength) {
			t.Errorf("GeneratePassword(length %d) err = %v, want ErrLength", bad.Length, err)
		}
		if _, err := EstimatePasswordEntropy(bad); !errors.Is(err, ErrLength) {
			t.Errorf("EstimatePasswordEntropy(length %d) err = %v, want ErrLength", bad.Length, err)
		}
	}
	if _, err := GeneratePassword(PasswordOptions{Length: 16}); !errors.Is(err, ErrNoCharset) {
		t.Errorf("no character set err = %v, want ErrNoCharset", err)
	}
	if _, err := EstimatePasswordEntropy(PasswordOptions{Length: 16, ExcludeAmbiguous: true}); !errors.Is(err, ErrNoCharset) {
		t.Errorf("no character set err = %v, want ErrNoCharset", err)
	}
}

// Every digit must be equally likely. With 40,000 draws each digit is
// expected 4,000 times with a standard deviation of 60; the bound below is
// more than six deviations, so a correct generator fails about once in a
// hundred million runs while a modulo-biased or stuck one fails at once.
func TestRandIndexIsUniform(t *testing.T) {
	const draws = 40_000
	var counts [10]int
	for range draws {
		counts[randIndex(10)]++
	}
	for digit, n := range counts {
		if n < 3600 || n > 4400 {
			t.Errorf("digit %d drawn %d times out of %d, expected about %d", digit, n, draws, draws/10)
		}
	}
	// Bounds that do not divide 2^32 exercise the rejection branch.
	for _, n := range []int{1, 3, 7, 88, 7776, 1<<31 + 1} {
		for range 200 {
			if v := randIndex(n); v < 0 || v >= n {
				t.Fatalf("randIndex(%d) = %d", n, v)
			}
		}
	}
}

func bitsFor(t *testing.T, opts PasswordOptions) float64 {
	t.Helper()
	rep, err := EstimatePasswordEntropy(opts)
	if err != nil {
		t.Fatalf("EstimatePasswordEntropy(%+v): %v", opts, err)
	}
	if rep.Strength != Strength(rep.Bits) {
		t.Fatalf("report %+v has a label that does not match its bits", rep)
	}
	return rep.Bits
}

func near(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9*math.Max(1, math.Abs(b))
}

func TestEstimatePasswordEntropyIsExact(t *testing.T) {
	// One set: every string of the pool is valid, so exactly L·log2(P).
	if got, want := bitsFor(t, PasswordOptions{Length: 16, Lowercase: true}), 16*math.Log2(26); !near(got, want) {
		t.Errorf("lowercase x16 = %v, want %v", got, want)
	}
	if got, want := bitsFor(t, PasswordOptions{Length: 10, Digits: true, ExcludeAmbiguous: true}), 10*math.Log2(8); !near(got, want) {
		t.Errorf("unambiguous digits x10 = %v, want %v", got, want)
	}

	// Four sets at length four: one character of each, in any order.
	if got, want := bitsFor(t, PasswordOptions{Length: 4, Uppercase: true, Lowercase: true, Digits: true, Symbols: true}), math.Log2(24*26*26*10*26); !near(got, want) {
		t.Errorf("all sets x4 = %v, want %v", got, want)
	}

	// Brute force: count the 4-character strings over digits+lowercase that
	// hold at least one of each, and compare with the closed form.
	pool := CharsetDigits + CharsetLower
	valid := 0
	var walk func(depth int, hasDigit, hasLower bool)
	walk = func(depth int, hasDigit, hasLower bool) {
		if depth == 4 {
			if hasDigit && hasLower {
				valid++
			}
			return
		}
		for i := range len(pool) {
			isDigit := i < len(CharsetDigits)
			walk(depth+1, hasDigit || isDigit, hasLower || !isDigit)
		}
	}
	walk(0, false, false)
	if got, want := bitsFor(t, PasswordOptions{Length: 4, Digits: true, Lowercase: true}), math.Log2(float64(valid)); !near(got, want) {
		t.Errorf("digits+lowercase x4 = %v, want log2(%d) = %v", got, valid, want)
	}

	// The requirement to cover every set removes outcomes, so the entropy is
	// below L·log2(P) but approaches it as the password grows.
	full := PasswordOptions{Uppercase: true, Lowercase: true, Digits: true, Symbols: true}
	previous := 0.0
	for length := MinLength; length <= MaxLength; length++ {
		full.Length = length
		got, ceiling := bitsFor(t, full), float64(length)*math.Log2(88)
		if got > ceiling || got <= previous || math.IsNaN(got) || math.IsInf(got, 0) {
			t.Fatalf("length %d: %v bits (previous %v, ceiling %v)", length, got, previous, ceiling)
		}
		if length >= 64 && ceiling-got > 0.01 {
			t.Fatalf("length %d: %v bits is too far below the ceiling %v", length, got, ceiling)
		}
		previous = got
	}

	// A typical default is comfortably "Very Strong".
	if rep, _ := EstimatePasswordEntropy(PasswordOptions{Length: DefaultLength, Uppercase: true, Lowercase: true, Digits: true, Symbols: true}); rep.Strength != StrengthVeryStrong || rep.Bits < 128 {
		t.Errorf("default password report = %+v", rep)
	}
}

func TestStrengthThresholds(t *testing.T) {
	for _, tc := range []struct {
		bits float64
		want string
	}{
		{0, StrengthWeak}, {31.99, StrengthWeak},
		{32, StrengthFair}, {49.99, StrengthFair},
		{50, StrengthGood}, {71.99, StrengthGood},
		{72, StrengthStrong}, {99.99, StrengthStrong},
		{100, StrengthVeryStrong}, {2000, StrengthVeryStrong},
	} {
		if got := Strength(tc.bits); got != tc.want {
			t.Errorf("Strength(%v) = %q, want %q", tc.bits, got, tc.want)
		}
	}
}

func TestGeneratePassphrase(t *testing.T) {
	for _, words := range []int{0, 2, 3, MaxWords + 1} {
		if _, err := GeneratePassphrase(PassphraseOptions{Words: words}); !errors.Is(err, ErrWordCount) {
			t.Errorf("GeneratePassphrase(%d words) err = %v, want ErrWordCount", words, err)
		}
		if _, err := EstimatePassphraseEntropy(PassphraseOptions{Words: words}); !errors.Is(err, ErrWordCount) {
			t.Errorf("EstimatePassphraseEntropy(%d words) err = %v, want ErrWordCount", words, err)
		}
	}
	for _, sep := range []string{"a", "1", "x-x", "-9", "\n", "\x00", "é", strings.Repeat("-", MaxSeparatorLength+1), "\xff"} {
		if _, err := GeneratePassphrase(PassphraseOptions{Words: 6, Separator: sep}); !errors.Is(err, ErrSeparator) {
			t.Errorf("separator %q err = %v, want ErrSeparator", sep, err)
		}
	}

	known := make(map[string]bool, WordCount())
	for _, w := range wordlist() {
		known[w] = true
	}

	plain := regexp.MustCompile(`^[a-z-]+$`)
	for words := MinWords; words <= MaxWords; words++ {
		// A separator that no word holds keeps the split exact.
		phrase, err := GeneratePassphrase(PassphraseOptions{Words: words, Separator: "|"})
		if err != nil {
			t.Fatalf("GeneratePassphrase(%d): %v", words, err)
		}
		parts := strings.Split(phrase, "|")
		if len(parts) != words {
			t.Fatalf("passphrase %q has %d words, want %d", phrase, len(parts), words)
		}
		for _, p := range parts {
			if !plain.MatchString(p) || !known[p] {
				t.Errorf("word %q in %q is not from the word list", p, phrase)
			}
		}
	}

	numbered := regexp.MustCompile(`^([A-Z](?:[a-z]+(?:-[a-z]+)?|-[a-z]+))(\d{1,2})?$`)
	for _, sep := range []string{"_", ".", " ", "·", "::", "|"} {
		for range 50 {
			phrase, err := GeneratePassphrase(PassphraseOptions{Words: DefaultWords, Separator: sep, Capitalize: true, IncludeNumber: true})
			if err != nil {
				t.Fatalf("GeneratePassphrase: %v", err)
			}
			parts := strings.Split(phrase, sep)
			if len(parts) != DefaultWords {
				t.Fatalf("passphrase %q has %d words, want %d", phrase, len(parts), DefaultWords)
			}
			numbers := 0
			for _, p := range parts {
				m := numbered.FindStringSubmatch(p)
				if len(m) < 3 || !known[strings.ToLower(m[1])] {
					t.Fatalf("part %q of %q is not a capitalised list word with an optional number", p, phrase)
				}
				if m[2] != "" {
					numbers++
					if len(m[2]) == 2 && m[2][0] == '0' {
						t.Fatalf("number %q in %q has a leading zero, which would repeat an outcome", m[2], phrase)
					}
				}
			}
			if numbers != 1 {
				t.Fatalf("passphrase %q carries %d numbers, want exactly 1", phrase, numbers)
			}
		}
	}
}

func TestEstimatePassphraseEntropy(t *testing.T) {
	perWord := math.Log2(7776)
	for words := MinWords; words <= MaxWords; words++ {
		plain, err := EstimatePassphraseEntropy(PassphraseOptions{Words: words, Separator: " ", Capitalize: true})
		if err != nil {
			t.Fatalf("EstimatePassphraseEntropy: %v", err)
		}
		if want := float64(words) * perWord; !near(plain.Bits, want) || plain.Strength != Strength(want) {
			t.Errorf("%d words = %+v, want %v bits", words, plain, want)
		}
		numbered, err := EstimatePassphraseEntropy(PassphraseOptions{Words: words, IncludeNumber: true})
		if err != nil {
			t.Fatalf("EstimatePassphraseEntropy: %v", err)
		}
		if want := float64(words)*perWord + math.Log2(float64(100*words)); !near(numbered.Bits, want) {
			t.Errorf("%d words with a number = %v bits, want %v", words, numbered.Bits, want)
		}
	}

	// The figures the interface shows for its defaults.
	def, _ := EstimatePassphraseEntropy(PassphraseOptions{Words: DefaultWords})
	if math.Round(def.Bits*10)/10 != 77.5 || def.Strength != StrengthStrong {
		t.Errorf("default passphrase = %+v, want 77.5 bits (Strong)", def)
	}
	shortest, _ := EstimatePassphraseEntropy(PassphraseOptions{Words: MinWords})
	if math.Round(shortest.Bits*10)/10 != 51.7 || shortest.Strength != StrengthGood {
		t.Errorf("shortest passphrase = %+v, want 51.7 bits (Good)", shortest)
	}
}
