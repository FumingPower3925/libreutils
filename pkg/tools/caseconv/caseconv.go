// Package caseconv turns text into every common case and into a URL slug.
//
// A line is split into words at separators and at the changes of case that
// mark a word in an identifier (userID is user and ID, XMLHttpRequest is XML,
// Http and Request), and the words are put together again in each case. The
// browser script in internal/tools/case-converter is the twin of this package
// and the tests hold the two to each other.
package caseconv

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxSlugLength is the longest maximum length the slug takes.
const MaxSlugLength = 1000

// Options are the settings of the slug.
type Options struct {
	// Separator is "-" or "_".
	Separator string `json:"separator"`
	// MaxLength cuts the slug at a word if it is longer, and is 0 for no limit.
	MaxLength int `json:"maxLength"`
}

// DefaultOptions are the settings the page starts with.
func DefaultOptions() Options { return Options{Separator: "-"} }

// Case is one of the cases the page shows.
type Case struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Cases lists the cases in the order they are shown.
var Cases = []Case{
	{"slug", "URL slug"},
	{"camel", "camelCase"},
	{"pascal", "PascalCase"},
	{"snake", "snake_case"},
	{"screaming", "SCREAMING_SNAKE_CASE"},
	{"kebab", "kebab-case"},
	{"cobol", "COBOL-CASE"},
	{"dot", "dot.case"},
	{"path", "path/case"},
	{"title", "Title Case"},
	{"sentence", "Sentence case"},
	{"lower", "lower case"},
	{"upper", "UPPER CASE"},
}

// Output is a text in one case. Each line of the input is one line of Value.
type Output struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
}

// Result is the text in every case.
type Result struct {
	Outputs []Output `json:"outputs"`
	// Lines is the number of lines of the input.
	Lines int `json:"lines"`
	// Warnings are about lines that could not be written in every case.
	Warnings []string `json:"warnings"`
}

// SampleText is the text the page offers to try.
const SampleText = `Café naïve: the Quick Brown Fox!
parseHTMLString
userID
getHTTPResponseCode
  user_profile-page.v2  `

func isSpace(r rune) bool {
	switch {
	case r == ' ' || (r >= '\t' && r <= '\r'):
		return true
	case r == 0x85 || r == 0xA0 || r == 0x1680 || (r >= 0x2000 && r <= 0x200A):
		return true
	}
	return r == 0x2028 || r == 0x2029 || r == 0x202F || r == 0x205F || r == 0x3000
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}

func lowerRune(r rune) rune {
	if r == 0x130 {
		return r
	}
	return unicode.ToLower(r)
}

func upperRune(r rune) rune {
	if r == 0x130 {
		return r
	}
	return unicode.ToUpper(r)
}

func mapRunes(s string, f func(rune) rune) string {
	runes := []rune(s)
	for i, r := range runes {
		runes[i] = f(r)
	}
	return string(runes)
}

func lower(s string) string { return mapRunes(s, lowerRune) }
func upper(s string) string { return mapRunes(s, upperRune) }

// capitalize upper-cases the first letter of a word and lower-cases the rest.
func capitalize(s string) string {
	runes := []rune(s)
	for i, r := range runes {
		if i == 0 {
			runes[i] = upperRune(r)
		} else {
			runes[i] = lowerRune(r)
		}
	}
	return string(runes)
}

const (
	classSep = iota
	classUpper
	classLower
	classDigit
	classMark
)

func classOf(r rune) int {
	switch {
	case unicode.IsUpper(r):
		return classUpper
	case unicode.IsLetter(r):
		return classLower
	case unicode.IsNumber(r):
		return classDigit
	case unicode.IsMark(r):
		return classMark
	}
	return classSep
}

// splitWords cuts a line into words. Anything that is not a letter, a digit
// or a mark separates words; so does a capital after a lower-case letter
// (userID), and the last capital of a run of capitals that starts a
// word (the S of HTMLString), and one that starts a capitalized word after a
// digit (the P of html5Parser). Apostrophes vanish (don't is dont).
func splitWords(line string) []string {
	runes := []rune(line)
	n := len(runes)
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, string(cur))
			cur = nil
		}
	}
	prev := classSep
	for i, r := range runes {
		if r == '\'' || r == 0x2019 {
			continue
		}
		c := classOf(r)
		switch c {
		case classSep:
			flush()
			prev = classSep
			continue
		case classMark:
			cur = append(cur, r)
			continue
		}
		if len(cur) > 0 && c == classUpper {
			followedByLower := i+1 < n && classOf(runes[i+1]) == classLower
			if prev == classLower || ((prev == classDigit || prev == classUpper) && followedByLower) {
				flush()
			}
		}
		cur = append(cur, r)
		prev = c
	}
	flush()
	return words
}

// translitData maps letters beyond ASCII to the ASCII a URL slug can hold.
const translitData = "À=A Á=A Â=A Ã=A Ä=A Å=A Æ=AE Ç=C È=E É=E Ê=E Ë=E Ì=I Í=I Î=I Ï=I Ð=D Ñ=N Ò=O Ó=O Ô=O Õ=O Ö=O Ø=O Ù=U Ú=U Û=U Ü=U Ý=Y Þ=TH ß=ss " +
	"à=a á=a â=a ã=a ä=a å=a æ=ae ç=c è=e é=e ê=e ë=e ì=i í=i î=i ï=i ð=d ñ=n ò=o ó=o ô=o õ=o ö=o ø=o ù=u ú=u û=u ü=u ý=y þ=th ÿ=y " +
	"Ā=A ā=a Ă=A ă=a Ą=A ą=a Ć=C ć=c Ĉ=C ĉ=c Ċ=C ċ=c Č=C č=c Ď=D ď=d Đ=D đ=d Ē=E ē=e Ĕ=E ĕ=e Ė=E ė=e Ę=E ę=e Ě=E ě=e Ĝ=G ĝ=g Ğ=G ğ=g Ġ=G ġ=g Ģ=G ģ=g " +
	"Ĥ=H ĥ=h Ħ=H ħ=h Ĩ=I ĩ=i Ī=I ī=i Ĭ=I ĭ=i Į=I į=i İ=I ı=i Ĳ=IJ ĳ=ij Ĵ=J ĵ=j Ķ=K ķ=k Ĺ=L ĺ=l Ļ=L ļ=l Ľ=L ľ=l Ŀ=L ŀ=l Ł=L ł=l Ń=N ń=n Ņ=N ņ=n Ň=N ň=n " +
	"Ō=O ō=o Ŏ=O ŏ=o Ő=O ő=o Œ=OE œ=oe Ŕ=R ŕ=r Ŗ=R ŗ=r Ř=R ř=r Ś=S ś=s Ŝ=S ŝ=s Ş=S ş=s Š=S š=s Ţ=T ţ=t Ť=T ť=t Ŧ=T ŧ=t Ũ=U ũ=u Ū=U ū=u Ŭ=U ŭ=u Ů=U ů=u Ű=U ű=u Ų=U ų=u " +
	"Ŵ=W ŵ=w Ŷ=Y ŷ=y Ÿ=Y Ź=Z ź=z Ż=Z ż=z Ž=Z ž=z Ș=S ș=s Ț=T ț=t ẞ=SS"

var transliteration = func() map[rune]string {
	m := map[rune]string{}
	for pair := range strings.FieldsSeq(translitData) {
		from, to, _ := strings.Cut(pair, "=")
		r, _ := utf8.DecodeRuneInString(from)
		m[r] = to
	}
	return m
}()

// Transliterate writes a letter beyond ASCII with ASCII letters, and reports
// whether it knows how.
func Transliterate(r rune) (string, bool) {
	s, ok := transliteration[r]
	return s, ok
}

// slugWords cuts a line into the lower-case ASCII words of a slug. Only
// separators split: a slug keeps a word as it is written.
func slugWords(line string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, string(cur))
			cur = nil
		}
	}
	for _, r := range line {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			cur = append(cur, r)
		case r >= 'A' && r <= 'Z':
			cur = append(cur, r+32)
		case r == '\'' || r == 0x2019, r >= 0x300 && r <= 0x36F:
			// An apostrophe and a combining accent leave the word whole.
		default:
			if t, ok := transliteration[r]; ok {
				for _, c := range t {
					if c >= 'A' && c <= 'Z' {
						c += 32
					}
					cur = append(cur, c)
				}
			} else {
				flush()
			}
		}
	}
	flush()
	return words
}

// Slug writes a line as a URL slug: lower-case ASCII words joined by the
// separator, cut at a word if it is longer than limit (which is 0 for no limit).
func Slug(line, separator string, limit int) string {
	slug := strings.Join(slugWords(line), separator)
	if limit > 0 && len(slug) > limit {
		cut := slug[:limit]
		if slug[limit:limit+1] != separator {
			if at := strings.LastIndex(cut, separator); at > 0 {
				cut = cut[:at]
			}
		}
		slug = strings.TrimRight(cut, separator)
	}
	return slug
}

func join(words []string, f func(i int, w string) string, sep string) string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = f(i, w)
	}
	return strings.Join(out, sep)
}

func hasSpace(s string) bool {
	for _, r := range s {
		if isSpace(r) {
			return true
		}
	}
	return false
}

// titleText capitalizes every word of a text and keeps the rest as it is.
func titleText(line string) string {
	runes := []rune(line)
	n := len(runes)
	inWord := false
	for i, r := range runes {
		switch {
		case isWordRune(r):
			if inWord {
				runes[i] = lowerRune(r)
			} else {
				runes[i] = upperRune(r)
			}
			inWord = true
		case (r == '\'' || r == 0x2019) && inWord && i+1 < n && isWordRune(runes[i+1]):
		default:
			inWord = false
		}
	}
	return string(runes)
}

// sentenceText lower-cases a text and capitalizes the first letter of every
// sentence.
func sentenceText(line string) string {
	runes := []rune(lower(line))
	n := len(runes)
	capital := true
	for i, r := range runes {
		switch {
		case capital && unicode.IsLetter(r):
			runes[i] = upperRune(r)
			capital = false
		case capital && unicode.IsNumber(r):
			capital = false
		case (r == '.' || r == '!' || r == '?' || r == 0x2026) && (i+1 == n || isSpace(runes[i+1])):
			capital = true
		}
	}
	return string(runes)
}

// convertLine writes one line in one case.
func convertLine(key, line string, o Options) string {
	words := splitWords(line)
	switch key {
	case "slug":
		return Slug(line, o.Separator, o.MaxLength)
	case "camel":
		return join(words, func(i int, w string) string {
			if i == 0 {
				return lower(w)
			}
			return capitalize(w)
		}, "")
	case "pascal":
		return join(words, func(_ int, w string) string { return capitalize(w) }, "")
	case "snake":
		return join(words, func(_ int, w string) string { return lower(w) }, "_")
	case "screaming":
		return join(words, func(_ int, w string) string { return upper(w) }, "_")
	case "kebab":
		return join(words, func(_ int, w string) string { return lower(w) }, "-")
	case "cobol":
		return join(words, func(_ int, w string) string { return upper(w) }, "-")
	case "dot":
		return join(words, func(_ int, w string) string { return lower(w) }, ".")
	case "path":
		return join(words, func(_ int, w string) string { return lower(w) }, "/")
	case "title":
		if hasSpace(line) {
			return titleText(line)
		}
		return join(words, func(_ int, w string) string { return capitalize(w) }, " ")
	case "sentence":
		if hasSpace(line) {
			return sentenceText(line)
		}
		return sentenceText(join(words, func(_ int, w string) string { return w }, " "))
	case "lower":
		return lower(line)
	case "upper":
		return upper(line)
	}
	return ""
}

// Validate reports a setting that cannot be used.
func (o Options) Validate() error {
	if o.Separator != "-" && o.Separator != "_" {
		return errors.New("the separator must be - or _")
	}
	if o.MaxLength < 0 || o.MaxLength > MaxSlugLength {
		return errors.New("the maximum length must be a whole number from 0 to " + strconv.Itoa(MaxSlugLength))
	}
	return nil
}

// ParseMaxLength reads the maximum length field: empty means no limit.
func ParseMaxLength(s string) (int, error) {
	s = strings.Trim(s, " \t\r\n")
	if s == "" {
		return 0, nil
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, errors.New("the maximum length must be a whole number from 0 to " + strconv.Itoa(MaxSlugLength))
		}
	}
	if len(s) > 4 {
		return 0, errors.New("the maximum length must be a whole number from 0 to " + strconv.Itoa(MaxSlugLength))
	}
	n, _ := strconv.Atoi(s)
	if n > MaxSlugLength {
		return 0, errors.New("the maximum length must be a whole number from 0 to " + strconv.Itoa(MaxSlugLength))
	}
	return n, nil
}

// Convert writes a text, line by line, in every case.
func Convert(text string, o Options) (Result, error) {
	if err := o.Validate(); err != nil {
		return Result{}, err
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	res := Result{Outputs: make([]Output, len(Cases)), Warnings: []string{}}
	if strings.TrimFunc(text, isSpace) == "" {
		for i, c := range Cases {
			res.Outputs[i] = Output{c.Key, c.Label, ""}
		}
		return res, nil
	}
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	res.Lines = len(lines)
	for i := range lines {
		lines[i] = strings.TrimFunc(lines[i], isSpace)
	}
	for i, c := range Cases {
		converted := make([]string, len(lines))
		for j, line := range lines {
			converted[j] = convertLine(c.Key, line, o)
		}
		res.Outputs[i] = Output{c.Key, c.Label, strings.Join(converted, "\n")}
	}
	for j, line := range lines {
		if line == "" || Slug(line, "-", 0) != "" {
			continue
		}
		if len(lines) == 1 {
			res.Warnings = append(res.Warnings, "The slug is empty, because the text has no letters or digits that can be written in ASCII.")
		} else {
			res.Warnings = append(res.Warnings, "Line "+strconv.Itoa(j+1)+": the slug is empty, because the line has no letters or digits that can be written in ASCII.")
		}
	}
	return res, nil
}

// TransliterationData is the table that Transliterate reads: letters and the
// ASCII to write them with, as pairs of from=to.
const TransliterationData = translitData

// SplitWords cuts a line into the words of an identifier or a title.
func SplitWords(line string) []string { return splitWords(line) }
