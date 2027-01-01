package caseconverter

import (
	"bytes"
	"math/rand/v2"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/caseconv"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

// Everything the script needs from the page is there, and the page asks the
// script for nothing that is not.
func TestPageAndScriptAgreeOnIDs(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, match := range regexp.MustCompile(`\$\('#([a-z-]+)'\)`).FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("the script looks for #%s, which the page does not have", match[1])
		}
	}
	for _, c := range caseconv.Cases {
		for _, want := range []string{`id="cc-out-` + c.Key + `"`, `data-copy-target="cc-out-` + c.Key + `"`, ">" + c.Label + "<"} {
			if !strings.Contains(html, want) {
				t.Errorf("the page lacks %s", want)
			}
		}
	}
	for _, want := range []string{`id="cc-input"`, `id="cc-sep"`, `id="cc-max"`, `id="cc-warnings"`, `<option value="-"`, `<option value="_"`, "Nothing is sent"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "fetch("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
}

type attempt[T any] struct {
	Value *T     `json:"value"`
	Error string `json:"error"`
}

func attemptOf[T any](value T, err error) attempt[T] {
	if err != nil {
		return attempt[T]{Error: err.Error()}
	}
	return attempt[T]{Value: &value}
}

type convertCase struct {
	Text    string           `json:"text"`
	Options caseconv.Options `json:"options"`
}

type slugCase struct {
	Text      string `json:"text"`
	Separator string `json:"separator"`
	Max       int    `json:"max"`
}

type parityIn struct {
	Texts      []string      `json:"texts"`
	Converts   []convertCase `json:"converts"`
	Slugs      []slugCase    `json:"slugs"`
	MaxLengths []string      `json:"maxLengths"`
}

type parityOut struct {
	Sample          string                     `json:"sample"`
	Cases           []caseconv.Case            `json:"cases"`
	Defaults        caseconv.Options           `json:"defaults"`
	Transliteration [][2]string                `json:"transliteration"`
	Words           [][]string                 `json:"words"`
	Converts        []attempt[caseconv.Result] `json:"converts"`
	Slugs           []string                   `json:"slugs"`
	MaxLengths      []attempt[int]             `json:"maxLengths"`
}

// The script and the Go engine give the same answer for the same text.
func TestScriptMatchesEngine(t *testing.T) {
	texts := []string{
		"", " ", "a", "A", "ABC", "parseHTMLString", "userID", "XMLHttpRequest", "getHTTPResponseCode", "html5Parser", "HTML5Parser", "3D models 2.0", "v2API", "IDs", "iPhone 15 Pro",
		"Café naïve", "Crème brûlée à l'orange", "Straße Größe Ærø Œuvre Łódź Đ ı İ", "e\u0301cole cafe\u0301", "don't stop don\u2019t", "Hello, World!", "  spaced   out  ", "user_profile-page.v2",
		"SCREAMING_SNAKE_CASE", "kebab-case-words", "dot.case.words", "path/case/words", "Title Case Words", "Sentence case. Another one! A question? Yes… fine", "the quick BROWN fox. it's OVER! really?",
		"???", "!!!", "日本語 テキスト", "Привет мир", "ÀÉÎ àéî ǅ ǆ ß ẞ", "Σίσυφος ΣΑΣ", "tab\tseparated\u00A0words\u3000here", "line one\r\nline two\rline three\n\n  line five  \n", "\n\n", "ok\n你好\n***\nfine",
		"The quick brown fox jumps over the lazy dog", "Supercalifragilisticexpialidocious", "a\u200db", "x_y_z", "__init__", "--flag-name", "A1B2C3", "1st 2nd 3rd", caseconv.SampleText,
	}
	in := parityIn{Texts: texts, MaxLengths: []string{"", " ", "0", "60", "1000", "007", "-1", "1.5", "abc", "1001", "99999", "1e3", "+5", "  12  "}}
	optionsList := []caseconv.Options{caseconv.DefaultOptions(), {Separator: "_"}, {Separator: "-", MaxLength: 10}, {Separator: "_", MaxLength: 5}, {Separator: "-", MaxLength: 1}, {}, {Separator: ".", MaxLength: 5}, {Separator: "-", MaxLength: -1}, {Separator: "-", MaxLength: 1001}, {Separator: "-", MaxLength: 1000}}
	for _, text := range texts {
		for _, o := range optionsList {
			in.Converts = append(in.Converts, convertCase{text, o})
		}
		for _, sep := range []string{"-", "_"} {
			for _, max := range []int{0, 1, 3, 4, 8, 12, 40} {
				in.Slugs = append(in.Slugs, slugCase{text, sep, max})
			}
		}
	}
	rng := rand.New(rand.NewPCG(5, 7))
	alphabet := []rune("abcXYZ09  \n\t_-./,.!?'’éüñÉΣß日本語\u0301\u200dİ·…\"()")
	for range 400 {
		b := make([]rune, rng.IntN(60))
		for i := range b {
			b[i] = alphabet[rng.IntN(len(alphabet))]
		}
		text := string(b)
		in.Texts = append(in.Texts, text)
		for _, o := range optionsList[:4] {
			in.Converts = append(in.Converts, convertCase{text, o})
		}
		in.Slugs = append(in.Slugs, slugCase{text, "-", rng.IntN(20)}, slugCase{text, "_", rng.IntN(20)})
	}

	var got parityOut
	jstest.Run(t, "testdata/parity.mjs", in, &got)

	if got.Sample != caseconv.SampleText || !reflect.DeepEqual(got.Cases, caseconv.Cases) || got.Defaults != caseconv.DefaultOptions() {
		t.Errorf("the script differs in its sample, its cases or its defaults")
	}
	// The two transliteration tables hold the same letters.
	seen := 0
	for _, pair := range got.Transliteration {
		from, _ := utf8.DecodeRuneInString(pair[0])
		if to, ok := caseconv.Transliterate(from); !ok || to != pair[1] {
			t.Errorf("the script writes %q as %q, the engine as %q (%v)", pair[0], pair[1], to, ok)
		}
		seen++
	}
	if want := strings.Count(caseconv.TransliterationData, "="); seen != want {
		t.Errorf("the script has %d letters to transliterate, the engine %d", seen, want)
	}
	for i, text := range in.Texts {
		if want := caseconv.SplitWords(text); !reflect.DeepEqual(append([]string{}, got.Words[i]...), append([]string{}, want...)) {
			t.Errorf("SplitWords(%q): script %q, engine %q", text, got.Words[i], want)
		}
	}
	for i, c := range in.Converts {
		res, err := caseconv.Convert(c.Text, c.Options)
		if want := attemptOf(res, err); !reflect.DeepEqual(got.Converts[i], want) {
			t.Errorf("Convert(%q, %+v):\nscript %+v\nengine %+v", c.Text, c.Options, got.Converts[i], want)
		}
	}
	for i, c := range in.Slugs {
		if want := caseconv.Slug(c.Text, c.Separator, c.Max); got.Slugs[i] != want {
			t.Errorf("Slug(%q, %q, %d): script %q, engine %q", c.Text, c.Separator, c.Max, got.Slugs[i], want)
		}
	}
	for i, text := range in.MaxLengths {
		if want := attemptOf(caseconv.ParseMaxLength(text)); !reflect.DeepEqual(got.MaxLengths[i], want) {
			t.Errorf("ParseMaxLength(%q): script %+v, engine %+v", text, got.MaxLengths[i], want)
		}
	}
}

func TestScriptParses(t *testing.T) {
	jstest.Check(t, "case-converter/tool.js", Tool.Script, true)
}
