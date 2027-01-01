package wordcount

import (
	"slices"
	"strings"
	"testing"
)

func TestCounts(t *testing.T) {
	for _, tc := range []struct {
		name, text                                                        string
		words, chars, noSpaces, bytes, graphemes, sentences, paras, lines int
	}{
		{"empty", "", 0, 0, 0, 0, 0, 0, 0, 0},
		{"blank", " \n\n ", 0, 4, 0, 4, 4, 0, 0, 3},
		{"one sentence", "The quick brown fox jumps over the lazy dog.", 9, 44, 36, 44, 44, 1, 1, 1},
		{"two paragraphs", "First one. Second here!\n\nThird? Yes.\n", 6, 37, 30, 37, 37, 4, 2, 3},
		{"contractions and hyphens", "Don't stop: a well-known rock'n'roll fact costs 3.14 or 1,000 dollars.", 11, 70, 60, 70, 70, 1, 1, 1},
		{"accents", "Café naïve résumé", 3, 17, 15, 21, 17, 1, 1, 1},
		{"crlf", "a\r\nb\r\n\r\nc", 3, 6, 3, 6, 6, 2, 2, 4},
		{"no words", "... !!! ???", 0, 11, 9, 11, 11, 0, 1, 1},
		{"decimal is not an end", "Pi is 3.14 and e is 2.718", 7, 25, 19, 25, 25, 1, 1, 1},
		{"ellipsis and quotes", "He said \"stop.\" Then left… Really?!", 6, 35, 30, 37, 35, 3, 1, 1},
	} {
		s := Analyze(tc.text)
		got := []int{s.Words, s.Characters, s.CharactersNoSpaces, s.Bytes, s.Graphemes, s.Sentences, s.Paragraphs, s.Lines}
		want := []int{tc.words, tc.chars, tc.noSpaces, tc.bytes, tc.graphemes, tc.sentences, tc.paras, tc.lines}
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n got %v\nwant %v (words, chars, no spaces, bytes, graphemes, sentences, paragraphs, lines)", tc.name, got, want)
		}
	}
}

func TestGraphemes(t *testing.T) {
	for _, tc := range []struct {
		name, text  string
		want, runes int
	}{
		{"combining", "e\u0301a\u0308", 2, 4},
		{"emoji modifier", "\U0001F44D\U0001F3FD", 1, 2},
		{"family", "\U0001F468\u200D\U0001F469\u200D\U0001F467", 1, 5},
		{"flag", "\U0001F1EA\U0001F1F8\U0001F1FA\U0001F1F3", 2, 4},
		{"variation selector", "\u2764\uFE0F", 1, 2},
		{"crlf", "a\r\nb", 3, 4},
		{"keycap", "1\uFE0F\u20E3", 1, 3},
		{"plain emoji", "\U0001F600\U0001F600", 2, 2},
		{"zwj at the end", "a\u200D", 1, 2},
	} {
		// Analyze normalizes the line break, so test the counter alone.
		if got := countGraphemes([]rune(tc.text)); got != tc.want || len([]rune(tc.text)) != tc.runes {
			t.Errorf("%s: %d graphemes, %d runes; want %d and %d", tc.name, got, len([]rune(tc.text)), tc.want, tc.runes)
		}
	}
	if s := Analyze("e\u0301\U0001F44D\U0001F3FD"); s.Graphemes != 2 || s.Runes != 4 || s.Bytes != 3+8 {
		t.Errorf("%+v", s)
	}
}

func TestTimes(t *testing.T) {
	text := strings.Repeat("word ", 450)
	s := Analyze(text)
	if s.Words != 450 || s.ReadingSeconds != 120 || s.SpeakingSeconds != 200 || s.ReadingText != "2 min" || s.SpeakingText != "3 min 20 sec" {
		t.Errorf("%+v", s)
	}
	for words, want := range map[int][2]string{0: {"0 sec", "0 sec"}, 1: {"< 1 sec", "< 1 sec"}, 2: {"1 sec", "1 sec"}, 100: {"27 sec", "44 sec"}, 225: {"1 min", "1 min 40 sec"}} {
		s := Analyze(strings.Repeat("w ", words))
		if s.ReadingText != want[0] || s.SpeakingText != want[1] {
			t.Errorf("%d words: %q and %q, want %q and %q", words, s.ReadingText, s.SpeakingText, want[0], want[1])
		}
	}
}

func TestSyllables(t *testing.T) {
	for word, want := range map[string]int{"the": 1, "cat": 1, "table": 2, "little": 2, "make": 1, "made": 1, "created": 2, "walked": 1, "houses": 2, "boxes": 2, "beautiful": 3, "queue": 1, "3.14": 1, "rhythm": 1, "Über": 2, "a": 1, "fire": 1, "people": 2, "wanted": 2, "plays": 1} {
		if got := Syllables(word); got != want {
			t.Errorf("syllables(%q) = %d, want %d", word, got, want)
		}
	}
}

func TestReadability(t *testing.T) {
	easy := Analyze("The cat sat on the mat. The dog ran to the man. It was a fun day.")
	hard := Analyze("Notwithstanding considerable organizational complexities, administrative responsibilities necessitate comprehensive interdepartmental coordination.")
	if !easy.Readable || !hard.Readable {
		t.Fatalf("%+v %+v", easy, hard)
	}
	if easy.Flesch != 100 || easy.FleschLabel != "Very easy" || easy.Grade != 0 {
		t.Errorf("easy: %+v", easy)
	}
	if hard.Flesch != 0 || hard.FleschLabel != "Very difficult" || hard.Grade < 20 {
		t.Errorf("hard: %+v", hard)
	}
	sample := Analyze(SampleText)
	if !sample.Readable || sample.Flesch < 40 || sample.Flesch > 80 || sample.FleschText == "–" || sample.Paragraphs != 3 {
		t.Errorf("sample: %+v", sample)
	}
	none := Analyze("...")
	if none.Readable || none.FleschText != "–" || none.GradeText != "–" || none.FleschLabel != "" {
		t.Errorf("no words: %+v", none)
	}
}

func TestTopWords(t *testing.T) {
	text := "The cat and the dog. The CAT saw a dog, and 42 more; don’t the dog's cat? Cat, cat!"
	all := TopWords(text, false, 3)
	if all.Total != 19 || all.Unique != 10 || len(all.Rows) != 3 {
		t.Fatalf("%+v", all)
	}
	want := []Keyword{{"cat", 5, 26.3, "26.3"}, {"the", 4, 21.1, "21.1"}, {"and", 2, 10.5, "10.5"}}
	if !slices.Equal(all.Rows, want) {
		t.Errorf("all words: %+v", all.Rows)
	}
	common := TopWords(text, true, 10)
	var words []string
	for _, r := range common.Rows {
		words = append(words, r.Word)
	}
	if common.Unique != 4 || common.Total != 19 {
		t.Errorf("unique %d of %d", common.Unique, common.Total)
	}
	if !slices.Equal(words, []string{"cat", "dog", "dog's", "saw"}) {
		t.Errorf("common words left out wrongly: %v", words)
	}
	if empty := TopWords("", false, 5); empty.Total != 0 || empty.Unique != 0 || empty.Rows == nil || len(empty.Rows) != 0 {
		t.Errorf("empty: %+v", empty)
	}
	// Ties are alphabetical.
	tie := TopWords("b a c b a c", false, 10)
	if tie.Rows[0].Word != "a" || tie.Rows[1].Word != "b" || tie.Rows[2].Word != "c" {
		t.Errorf("ties: %+v", tie.Rows)
	}
}

func TestLimits(t *testing.T) {
	for _, tc := range []struct {
		count, limit int
		want         string
	}{{0, 160, "ok"}, {143, 160, "ok"}, {144, 160, "near"}, {160, 160, "near"}, {161, 160, "over"}, {54, 60, "near"}} {
		if got := UsageState(tc.count, tc.limit); got != tc.want {
			t.Errorf("UsageState(%d, %d) = %s, want %s", tc.count, tc.limit, got, tc.want)
		}
	}
	keys := map[string]bool{}
	for _, l := range Limits {
		if l.Max <= 0 || l.Label == "" || keys[l.Key] {
			t.Errorf("limit %+v", l)
		}
		keys[l.Key] = true
	}
}

func TestSummary(t *testing.T) {
	got := Summary(Analyze("One two three. Four five six."))
	want := "Words: 6\nCharacters: 29 with spaces, 24 without\nUTF-8 bytes: 29\nGraphemes: 29, runes: 29\nSentences: 2\nParagraphs: 1\nLines: 1\nReading time: 2 sec\nSpeaking time: 3 sec\nFlesch reading ease: 100 (Very easy)\nGrade level: 0"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if got := Summary(Analyze("")); !strings.HasSuffix(got, "Readability: not enough text") || !strings.Contains(got, "Reading time: 0 sec") {
		t.Errorf("empty summary:\n%s", got)
	}
}

func TestTopWordsNonPositiveLimit(t *testing.T) {
	for _, limit := range []int{-10, -1, 0} {
		kw := TopWords("alpha beta alpha gamma", true, limit)
		if kw.Total != 4 || kw.Unique != 3 || len(kw.Rows) != 0 {
			t.Errorf("TopWords(limit=%d) = %+v, want Total=4 Unique=3 Rows=[]", limit, kw)
		}
	}
}
