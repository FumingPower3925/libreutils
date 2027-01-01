package wordcounter

import (
	"bytes"
	"math/rand/v2"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/wordcount"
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
	// Every id the script names, in a selector or in a list, is on the page.
	for _, match := range regexp.MustCompile(`wc-[a-z-]*`).FindAll(Tool.Script, -1) {
		if bytes.HasSuffix(match, []byte("-")) {
			continue // the start of an id that is put together
		}
		if !strings.Contains(html, `id="`+string(match)+`"`) {
			t.Errorf("the script looks for #%s, which the page does not have", match)
		}
	}
	for _, tile := range tiles {
		if !bytes.Contains(Tool.Script, []byte(tile[0])) {
			t.Errorf("the script does not write the tile %s", tile[0])
		}
	}
	for _, l := range wordcount.Limits {
		id := "wc-limit-" + l.Key
		for _, want := range []string{`id="` + id + `" max="` + strconv.Itoa(l.Max) + `"`, `id="` + id + `-text"`, `id="` + id + `-row"`} {
			if !strings.Contains(html, want) {
				t.Errorf("the page lacks %s", want)
			}
		}
	}
	if !strings.Contains(html, "<progress") || strings.Contains(html, "style=") {
		t.Error("the limits are not progress elements, or the page has an inline style")
	}
	for _, want := range []string{`id="wc-input"`, `id="wc-copy"`, `id="wc-stopwords"`, `id="wc-keywords-body"`, "Nothing to count yet", "Character limits"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "fetch("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
}

type parityIn struct {
	Texts []string `json:"texts"`
	Words []string `json:"words"`
	Usage [][2]int `json:"usage"`
}

type parityOut struct {
	Sample    string                  `json:"sample"`
	Limits    []wordcount.Limit       `json:"limits"`
	WPM       [2]int                  `json:"wpm"`
	Analyses  []wordcount.Stats       `json:"analyses"`
	Summaries []string                `json:"summaries"`
	Keywords  [][2]wordcount.Keywords `json:"keywords"`
	Syllables []int                   `json:"syllables"`
	Usage     []string                `json:"usage"`
}

// The script and the Go engine give the same figures for the same text.
func TestScriptMatchesEngine(t *testing.T) {
	in := parityIn{
		Texts: []string{
			"", " ", "\n", "\n\n\n", "a", "Hello, world!", "The quick brown fox jumps over the lazy dog.", "First one. Second here!\n\nThird? Yes.\n",
			"Don't stop: a well-known rock'n'roll fact costs 3.14 or 1,000 dollars.", "Café naïve résumé, déjà vu, señor, Ærø, Straße.", "a\r\nb\r\n\r\nc\rd", "... !!! ???",
			"Pi is 3.14 and e is 2.718", "He said \"stop.\" Then left… Really?!", "e\u0301a\u0308 \U0001F44D\U0001F3FD \U0001F468\u200D\U0001F469\u200D\U0001F467 \U0001F1EA\U0001F1F8\U0001F1FA\U0001F1F3 \u2764\uFE0F 1\uFE0F\u20E3",
			"日本語のテキスト。これは二番目の文です。", "Привет, мир! Это тест.", "مرحبا بالعالم. هذا اختبار", "नमस्ते दुनिया", "tab\tseparated\u00A0words\u3000here\u2003and\u200Bthere\uFEFFx",
			"The cat and the dog. The CAT saw a dog, and 42 more; don\u2019t the dog's cat? Cat, cat!", "b a c b a c", "ÀÉÎ àéî Σίσυφος ΣΑΣ ǅ İstanbul ß ẞ",
			"Notwithstanding considerable organizational complexities, administrative responsibilities necessitate comprehensive interdepartmental coordination.",
			"The cat sat on the mat. The dog ran to the man. It was a fun day.", strings.Repeat("word ", 450), strings.Repeat("w ", 100), strings.Repeat("a. ", 1000),
			"Line one\nLine two\n\n\nLine three  \n   \nLine four\n", "tail\n", "\ntop", "-- -- - 'x' -x- x-", "1,000,000.50 and 3,14 and 1.2.3 and 4,,5", "Mr. Smith went to Washington. He arrived at 5 p.m. Then left.",
			wordcount.SampleText, strings.Repeat("lorem ipsum dolor sit amet ", 40),
			// One token of 160,000 characters: spreading it into String.fromCodePoint
			// used to exceed the call stack.
			strings.Repeat("a", 160_000), strings.Repeat("Éa", 100_000) + " x", strings.Repeat("ab", 80_000) + "\n\n" + strings.Repeat("cd", 80_000),
		},
		Words: []string{"the", "cat", "table", "little", "make", "made", "created", "walked", "houses", "boxes", "beautiful", "queue", "3.14", "rhythm", "Über", "a", "fire", "people", "wanted", "plays", "don't", "well-known", "café", "naïve", "ÀÉÎ", "Ærø", "日本語", "x", "bye", "free", "see", "apple", "cables", "rules", "ties", "changes", "judges"},
		Usage: [][2]int{{0, 160}, {143, 160}, {144, 160}, {160, 160}, {161, 160}, {54, 60}, {0, 1}, {1, 1}, {2, 1}, {9, 10}, {8, 10}},
	}
	rng := rand.New(rand.NewPCG(9, 13))
	alphabet := []rune("abcdeXYZ  \n\n\t.,!?'’-0123456789éüñΣß日本語\U0001F600\u0301\u200d…\"()")
	for range 300 {
		n := rng.IntN(120)
		b := make([]rune, n)
		for i := range b {
			b[i] = alphabet[rng.IntN(len(alphabet))]
		}
		in.Texts = append(in.Texts, string(b))
	}

	var got parityOut
	jstest.Run(t, "testdata/parity.mjs", in, &got)

	if got.Sample != wordcount.SampleText {
		t.Error("the sample text of the script differs from the engine's")
	}
	if !reflect.DeepEqual(got.Limits, wordcount.Limits) || got.WPM != [2]int{wordcount.ReadingWPM, wordcount.SpeakingWPM} {
		t.Errorf("limits or speeds differ: %+v %v", got.Limits, got.WPM)
	}
	for i, text := range in.Texts {
		want := wordcount.Analyze(text)
		if !reflect.DeepEqual(got.Analyses[i], want) {
			t.Errorf("Analyze(%q):\nscript %+v\nengine %+v", text, got.Analyses[i], want)
		}
		if summary := wordcount.Summary(want); got.Summaries[i] != summary {
			t.Errorf("Summary(%q):\nscript %q\nengine %q", text, got.Summaries[i], summary)
		}
		if want := [2]wordcount.Keywords{wordcount.TopWords(text, false, 7), wordcount.TopWords(text, true, 3)}; !reflect.DeepEqual(got.Keywords[i], want) {
			t.Errorf("TopWords(%q):\nscript %+v\nengine %+v", text, got.Keywords[i], want)
		}
	}
	for i, word := range in.Words {
		if want := wordcount.Syllables(word); got.Syllables[i] != want {
			t.Errorf("Syllables(%q): script %d, engine %d", word, got.Syllables[i], want)
		}
	}
	for i, u := range in.Usage {
		if want := wordcount.UsageState(u[0], u[1]); got.Usage[i] != want {
			t.Errorf("UsageState%v: script %s, engine %s", u, got.Usage[i], want)
		}
	}
}

func TestScriptParses(t *testing.T) {
	jstest.Check(t, "word-counter/tool.js", Tool.Script, true)
}
