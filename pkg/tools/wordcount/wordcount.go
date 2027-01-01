// Package wordcount measures a text: words, characters, sentences,
// reading time, readability and the words it uses most.
//
// The browser script in internal/tools/word-counter is the twin of this
// package and the tests hold the two to each other. Both follow the same
// plain rules, written out in each function, so that two counters give the
// same numbers for the same text.
package wordcount

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Words per minute of a silent reader and of a speaker.
const (
	ReadingWPM  = 225
	SpeakingWPM = 135
)

// Stats are the figures of a text.
type Stats struct {
	Words              int `json:"words"`
	Characters         int `json:"characters"`
	CharactersNoSpaces int `json:"charactersNoSpaces"`
	Bytes              int `json:"bytes"`
	Graphemes          int `json:"graphemes"`
	Runes              int `json:"runes"`
	Sentences          int `json:"sentences"`
	Paragraphs         int `json:"paragraphs"`
	Lines              int `json:"lines"`
	Syllables          int `json:"syllables"`
	// ReadingSeconds and SpeakingSeconds are rounded to whole seconds, and
	// ReadingText and SpeakingText write them for people.
	ReadingSeconds  int    `json:"readingSeconds"`
	SpeakingSeconds int    `json:"speakingSeconds"`
	ReadingText     string `json:"readingText"`
	SpeakingText    string `json:"speakingText"`
	// Readable is false when there is no sentence to measure. The figures
	// below are then zero.
	Readable bool `json:"readable"`
	// Flesch is the Flesch Reading Ease from 0 (hard) to 100 (easy), Grade
	// the Flesch-Kincaid grade level, and Label names the band of Flesch.
	Flesch      float64 `json:"flesch"`
	FleschText  string  `json:"fleschText"`
	Grade       float64 `json:"grade"`
	GradeText   string  `json:"gradeText"`
	FleschLabel string  `json:"fleschLabel"`
}

// SampleText is the text the page offers to try.
const SampleText = `Good tools stay out of your way. A word counter should tell you how long a text is, how long it takes to read, and which words it leans on, and it should do that without sending a single letter anywhere.

This paragraph is the second one. It has three sentences, and none of them is hard to read! Short words and short sentences make a text easy to follow; long, winding sentences full of subordinate clauses and unnecessary complications do not.

Try the limits below: a tweet, a text message and a search result all cut a message off at a different length. Café, naïve and résumé count as one character each.`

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

func isASCIIDigit(r rune) bool { return r >= '0' && r <= '9' }

// lowerRune lowers a rune to one rune, or leaves it alone.
func lowerRune(r rune) rune {
	if r == 0x130 {
		return r
	}
	return unicode.ToLower(r)
}

func lower(s string) string {
	runes := []rune(s)
	for i, r := range runes {
		runes[i] = lowerRune(r)
	}
	return string(runes)
}

// normalize turns every line break into \n.
func normalize(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// wordTokens splits a text into its words: runs of letters, digits and
// marks. An apostrophe or a hyphen between two of them joins them
// (don't, well-known), and so does a dot or a comma between two digits (3.14).
func wordTokens(text string) []string {
	runes := []rune(text)
	n := len(runes)
	var out []string
	for i := 0; i < n; {
		if !isWordRune(runes[i]) {
			i++
			continue
		}
		start := i
		for i < n {
			r := runes[i]
			switch {
			case isWordRune(r):
				i++
				continue
			case (r == '\'' || r == 0x2019 || r == '-') && i+1 < n && isWordRune(runes[i+1]):
				i++
				continue
			case (r == '.' || r == ',') && isASCIIDigit(runes[i-1]) && i+1 < n && isASCIIDigit(runes[i+1]):
				i++
				continue
			}
			break
		}
		out = append(out, string(runes[start:i]))
	}
	return out
}

// paragraphs are the blocks of lines between blank lines.
func paragraphs(text string) []string {
	var out []string
	var block []string
	flush := func() {
		if len(block) > 0 {
			out = append(out, strings.Join(block, "\n"))
			block = nil
		}
	}
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimFunc(line, isSpace) == "" {
			flush()
			continue
		}
		block = append(block, line)
	}
	flush()
	return out
}

func isTerminator(r rune) bool { return r == '.' || r == '!' || r == '?' || r == 0x2026 }

func isCloser(r rune) bool {
	switch r {
	case '"', '\'', ')', ']', 0x201D, 0x2019, 0xBB:
		return true
	}
	return false
}

// sentencesIn counts the sentences of one paragraph: the stretches of words
// that end at . ! ? or an ellipsis followed by a space or the end.
func sentencesIn(p string) int {
	runes := []rune(p)
	n := len(runes)
	count := 0
	hasWord := false
	for i := 0; i < n; i++ {
		r := runes[i]
		if isWordRune(r) {
			hasWord = true
			continue
		}
		if !isTerminator(r) {
			continue
		}
		j := i + 1
		for j < n && (isTerminator(runes[j]) || isCloser(runes[j])) {
			j++
		}
		if j == n || isSpace(runes[j]) {
			if hasWord {
				count++
				hasWord = false
			}
			i = j - 1
		}
	}
	if hasWord {
		count++
	}
	return count
}

func isExtend(r rune) bool {
	return unicode.IsMark(r) || r == 0x200C || (r >= 0x1F3FB && r <= 0x1F3FF) || (r >= 0xE0020 && r <= 0xE007F)
}

func isRegional(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

func isPictographic(r rune) bool {
	switch {
	case r == 0xA9 || r == 0xAE || r == 0x203C || r == 0x2049 || r == 0x2122 || r == 0x2139 || r == 0x24C2 || r == 0x3030 || r == 0x303D || r == 0x3297 || r == 0x3299:
		return true
	case r >= 0x2194 && r <= 0x21AA, r >= 0x231A && r <= 0x23FF, r >= 0x25AA && r <= 0x25FE, r >= 0x2600 && r <= 0x27BF, r >= 0x2934 && r <= 0x2935, r >= 0x2B05 && r <= 0x2B55:
		return true
	}
	return r >= 0x1F000 && r <= 0x1FAFF
}

func isControl(r rune) bool { return r < 0x20 || (r >= 0x7F && r < 0xA0) }

// countGraphemes counts what a reader sees as one character: a base with the
// marks that follow it, an emoji with its modifiers and joined emoji, a
// flag, and a line break. It follows the extended grapheme rules of Unicode
// for these cases and leaves Hangul jamo sequences and Indic conjuncts alone.
func countGraphemes(runes []rune) int {
	n := len(runes)
	count := 0
	for i := 0; i < n; {
		r := runes[i]
		i++
		count++
		if r == '\r' && i < n && runes[i] == '\n' {
			i++
			continue
		}
		if isControl(r) {
			continue
		}
		if isRegional(r) && i < n && isRegional(runes[i]) {
			i++
		}
		for i < n {
			c := runes[i]
			if !isExtend(c) && c != 0x200D {
				break
			}
			i++
			if c == 0x200D && i < n && isPictographic(runes[i]) {
				i++
			}
		}
	}
	return count
}

const vowels = "aeiouyàáâãäåæèéêëìíîïòóôõöøùúûüýÿœ"

func isVowel(r rune) bool { return strings.ContainsRune(vowels, r) }

// syllables estimates the syllables of an English word: the groups of
// vowels, less the silent final e, es and ed.
func syllables(word string) int {
	w := []rune(lower(word))
	groups := 0
	prev := false
	for _, r := range w {
		v := isVowel(r)
		if v && !prev {
			groups++
		}
		prev = v
	}
	s := string(w)
	if groups > 1 {
		switch {
		case strings.HasSuffix(s, "e"):
			if !strings.HasSuffix(s, "le") || len(w) < 3 || isVowel(w[len(w)-3]) {
				groups--
			}
		case strings.HasSuffix(s, "ed") && !strings.HasSuffix(s, "ted") && !strings.HasSuffix(s, "ded"):
			groups--
		case strings.HasSuffix(s, "es"):
			silent := true
			for _, suffix := range []string{"ses", "zes", "ces", "ges", "xes", "ches", "shes"} {
				if strings.HasSuffix(s, suffix) {
					silent = false
				}
			}
			if silent {
				groups--
			}
		}
	}
	return max(groups, 1)
}

// round rounds half away from zero to the given number of decimals.
func round(v float64, decimals int) float64 {
	p := 1.0
	for range decimals {
		p *= 10
	}
	r := float64(int64(abs(v)*p+0.5)) / p
	if v < 0 {
		r = -r
	}
	if r == 0 {
		return 0
	}
	return r
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func formatFloat(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// roundDiv divides and rounds half up.
func roundDiv(a, b int) int { return (2*a + b) / (2 * b) }

// FormatDuration writes a number of seconds for a text of the given number
// of words.
func FormatDuration(seconds, words int) string {
	switch {
	case words == 0:
		return "0 sec"
	case seconds == 0:
		return "< 1 sec"
	case seconds < 60:
		return strconv.Itoa(seconds) + " sec"
	case seconds%60 == 0:
		return strconv.Itoa(seconds/60) + " min"
	}
	return strconv.Itoa(seconds/60) + " min " + strconv.Itoa(seconds%60) + " sec"
}

// fleschLabel names a band of the Flesch Reading Ease.
func fleschLabel(score float64) string {
	switch {
	case score >= 90:
		return "Very easy"
	case score >= 80:
		return "Easy"
	case score >= 70:
		return "Fairly easy"
	case score >= 60:
		return "Plain English"
	case score >= 50:
		return "Fairly difficult"
	case score >= 30:
		return "Difficult"
	}
	return "Very difficult"
}

// Analyze measures a text.
func Analyze(text string) Stats {
	text = normalize(text)
	runes := []rune(text)
	s := Stats{Bytes: len(text), Runes: len(runes), Characters: len(runes), Graphemes: countGraphemes(runes)}
	for _, r := range runes {
		if !isSpace(r) {
			s.CharactersNoSpaces++
		}
	}
	tokens := wordTokens(text)
	s.Words = len(tokens)
	for _, token := range tokens {
		s.Syllables += syllables(token)
	}
	paras := paragraphs(text)
	s.Paragraphs = len(paras)
	for _, p := range paras {
		s.Sentences += sentencesIn(p)
	}
	if text != "" {
		s.Lines = strings.Count(text, "\n") + 1
		if strings.HasSuffix(text, "\n") {
			s.Lines--
		}
	}
	s.ReadingSeconds = roundDiv(s.Words*60, ReadingWPM)
	s.SpeakingSeconds = roundDiv(s.Words*60, SpeakingWPM)
	s.ReadingText = FormatDuration(s.ReadingSeconds, s.Words)
	s.SpeakingText = FormatDuration(s.SpeakingSeconds, s.Words)
	s.FleschText, s.GradeText = "–", "–"
	if s.Words > 0 && s.Sentences > 0 {
		s.Readable = true
		perSentence := float64(s.Words) / float64(s.Sentences)
		perWord := float64(s.Syllables) / float64(s.Words)
		s.Flesch = min(max(round(206.835-1.015*perSentence-84.6*perWord, 1), 0), 100)
		s.Grade = max(round(0.39*perSentence+11.8*perWord-15.59, 1), 0)
		s.FleschText, s.GradeText = formatFloat(s.Flesch), formatFloat(s.Grade)
		s.FleschLabel = fleschLabel(s.Flesch)
	}
	return s
}

// stopWords are the common English words the keyword table can leave out.
var stopWords = strings.Fields(`a about above after again against all am an and any are as at be because been before being below between both but by can could did do does doing down during each few for from further had has have having he her here hers him his how i if in into is it its just me more most my no nor not now of off on once only or other our out over own same she should so some such than that the their them then there these they this those through to too under until up very was we were what when where which while who whom why will with would you your
aren't can't couldn't didn't doesn't don't hadn't hasn't haven't he's i'm i've isn't it's let's she's shouldn't that's there's they're wasn't we're weren't won't wouldn't you're`)

func isStopWord(w string) bool {
	return slices.Contains(stopWords, w)
}

// Keyword is a word and how often the text uses it.
type Keyword struct {
	Word  string `json:"word"`
	Count int    `json:"count"`
	// Percent is the share of all the words of the text, to one decimal.
	Percent     float64 `json:"percent"`
	PercentText string  `json:"percentText"`
}

// Keywords are the words a text uses most.
type Keywords struct {
	// Total is the number of words of the text, Unique the number of
	// different words that were counted, and Rows the most frequent of them.
	Total  int       `json:"total"`
	Unique int       `json:"unique"`
	Rows   []Keyword `json:"rows"`
}

// compare orders strings by code point.
func compare(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	for i := 0; i < len(ra) && i < len(rb); i++ {
		if ra[i] != rb[i] {
			if ra[i] < rb[i] {
				return -1
			}
			return 1
		}
	}
	return len(ra) - len(rb)
}

// TopWords counts the words of a text, lower-cased, and lists the limit most
// frequent, the most used first and alphabetically among equals. With
// ignoreCommon, the common English words and numbers are left out.
func TopWords(text string, ignoreCommon bool, limit int) Keywords {
	tokens := wordTokens(normalize(text))
	out := Keywords{Total: len(tokens), Rows: []Keyword{}}
	counts := map[string]int{}
	var order []string
	for _, token := range tokens {
		word := lower(strings.ReplaceAll(token, "\u2019", "'"))
		if ignoreCommon {
			if isStopWord(word) || !strings.ContainsFunc(word, unicode.IsLetter) {
				continue
			}
		}
		if counts[word] == 0 {
			order = append(order, word)
		}
		counts[word]++
	}
	out.Unique = len(order)
	if limit <= 0 {
		return out
	}
	slices.SortFunc(order, func(a, b string) int {
		if counts[a] != counts[b] {
			return counts[b] - counts[a]
		}
		return compare(a, b)
	})
	for _, word := range order[:min(limit, len(order))] {
		percent := round(float64(counts[word])*100/float64(out.Total), 1)
		out.Rows = append(out.Rows, Keyword{word, counts[word], percent, formatFloat(percent)})
	}
	return out
}

// Limit is a length a platform cuts a message off at.
type Limit struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Max   int    `json:"max"`
}

// Limits are the lengths the page shows a text against, counted in graphemes.
var Limits = []Limit{
	{"sms", "SMS, one message", 160},
	{"meta-title", "Meta title, about", 60},
	{"meta-description", "Meta description, about", 160},
	{"x-post", "X post", 280},
	{"bluesky-post", "Bluesky post", 300},
}

// UsageState says how full a limit is: "ok", "near" from nine tenths, or
// "over".
func UsageState(count, limit int) string {
	switch {
	case count > limit:
		return "over"
	case count*10 >= limit*9:
		return "near"
	}
	return "ok"
}

// Summary writes the figures as text to copy.
func Summary(s Stats) string {
	var b strings.Builder
	line := func(format ...string) {
		b.WriteString(strings.Join(format, ""))
		b.WriteString("\n")
	}
	n := strconv.Itoa
	line("Words: ", n(s.Words))
	line("Characters: ", n(s.Characters), " with spaces, ", n(s.CharactersNoSpaces), " without")
	line("UTF-8 bytes: ", n(s.Bytes))
	line("Graphemes: ", n(s.Graphemes), ", runes: ", n(s.Runes))
	line("Sentences: ", n(s.Sentences))
	line("Paragraphs: ", n(s.Paragraphs))
	line("Lines: ", n(s.Lines))
	line("Reading time: ", s.ReadingText)
	line("Speaking time: ", s.SpeakingText)
	if s.Readable {
		line("Flesch reading ease: ", s.FleschText, " (", s.FleschLabel, ")")
		line("Grade level: ", s.GradeText)
	} else {
		line("Readability: not enough text")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// Syllables estimates the syllables of an English word.
func Syllables(word string) int { return syllables(word) }
