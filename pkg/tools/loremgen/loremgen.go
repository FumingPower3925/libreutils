// Package loremgen generates deterministic or seeded placeholder copy
// (classic Lorem Ipsum and plain English tech/product copy) and offline SVG
// placeholder images.
//
// It uses only the Go standard library and mirrors the browser script in
// internal/tools/lorem-ipsum/tool.js.
package loremgen

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits bound text generation counts and SVG placeholder dimensions.
const (
	MinCount      = 1
	MaxParagraphs = 50
	MaxBullets    = 50
	MaxSentences  = 500
	MaxWords      = 500
	MinDim        = 16
	MaxDim        = 4096
	DefaultSeed   = "libreutils"
)

// Option describes one selectable value.
type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Corpora lists the supported placeholder copy styles.
func Corpora() []Option {
	return []Option{
		{ID: "lorem", Label: "Classic Lorem Ipsum"},
		{ID: "english", Label: "Plain English (Tech & Product)"},
	}
}

// Units lists the supported text output units.
func Units() []Option {
	return []Option{
		{ID: "paragraphs", Label: "Paragraphs"},
		{ID: "sentences", Label: "Sentences"},
		{ID: "words", Label: "Words"},
		{ID: "bullets", Label: "Bullet List"},
	}
}

// MaxForUnit returns the maximum allowed item count for a text unit.
func MaxForUnit(unit string) int {
	switch unit {
	case "paragraphs":
		return MaxParagraphs
	case "bullets":
		return MaxBullets
	case "sentences":
		return MaxSentences
	case "words":
		return MaxWords
	default:
		return 0
	}
}

// TextOptions configures placeholder text generation.
type TextOptions struct {
	Corpus       string `json:"corpus"`
	Unit         string `json:"unit"`
	Count        int    `json:"count"`
	StartClassic bool   `json:"startClassic"`
	WrapHTML     bool   `json:"wrapHtml"`
	Seed         string `json:"seed"`
}

// TextResult holds the generated placeholder text and its metrics.
type TextResult struct {
	Output     string `json:"output"`
	Words      int    `json:"words"`
	Characters int    `json:"characters"`
	Items      int    `json:"items"`
	Seed       string `json:"seed"`
}

var loremWords = []string{
	"lorem", "ipsum", "dolor", "sit", "amet", "consectetur", "adipiscing", "elit",
	"sed", "do", "eiusmod", "tempor", "incididunt", "ut", "labore", "et", "dolore",
	"magna", "aliqua", "enim", "ad", "minim", "veniam", "quis", "nostrud",
	"exercitation", "ullamco", "laboris", "nisi", "aliquip", "ex", "ea", "commodo",
	"consequat", "duis", "aute", "irure", "in", "reprehenderit", "voluptate",
	"velit", "esse", "cillum", "fugiat", "nulla", "pariatur", "excepteur", "sint",
	"occaecat", "cupidatat", "non", "proident", "sunt", "culpa", "qui", "officia",
	"deserunt", "mollit", "anim", "id", "est", "laborum", "integer", "vitae",
	"justo", "eget", "feugiat", "pretium", "nibh", "nunc", "pulvinar", "sapien",
	"ligula", "ullamcorper", "malesuada", "proin", "libero", "mattis", "aliquam",
	"faucibus", "purus", "massa", "tempor", "nec", "volutpat", "maecenas",
	"accumsan", "lacus", "vel", "facilisis", "porttitor", "rhoncus", "scelerisque",
	"viverra", "mauris", "turpis", "cursus", "euismod", "elementum", "curabitur",
	"gravida", "arcu", "ac", "tortor", "dignissim", "convallis", "aenean",
}

var classicOpening = []string{
	"Lorem", "ipsum", "dolor", "sit", "amet,", "consectetur", "adipiscing", "elit.",
}

var englishSentences = []string{
	"Local-first workflows keep sensitive documents on the user's device without sacrificing speed.",
	"Clear error messages explain what failed and how to fix the input right away.",
	"Static builds produce byte-identical bundles that cache reliably across edge nodes.",
	"Every panel follows a strict four-pixel spacing grid for legible hierarchy on narrow screens.",
	"Keyboard navigation moves cleanly between tabs, tables, and form controls without trapping focus.",
	"Deterministic seeds make staging snapshots and visual regression tests reproducible across runs.",
	"Offline support relies on a versioned service worker that precaches every page and module.",
	"Minimal payloads shorten time to interactive even on constrained mobile networks.",
	"Structured diagnostics highlight malformed fields before data enters the downstream pipeline.",
	"Inline previews update as you type while heavy transforms remain isolated in background workers.",
	"Semantic HTML landmarks ensure assistive technologies announce headings and live status regions.",
	"Consistent typography pairs crisp sans-serif labels with tabular monospaced readouts.",
	"Compact export formats strip redundant whitespace while pretty modes align columns cleanly.",
	"Zero external dependencies eliminate third-party tracking scripts and unexpected network calls.",
	"Modular engines share identical test vectors between server binaries and browser scripts.",
	"Predictable defaults let newcomers finish common tasks in seconds without reading a manual.",
	"High-contrast palettes preserve readability across both light paper and dark carbon themes.",
	"Bounded parsers validate lengths up front so oversized inputs fail gracefully without crashing.",
	"Single-click copy actions confirm success inline and restore their original labels automatically.",
	"Versioned release notes document breaking changes alongside concrete migration examples.",
}

var englishWords = []string{
	"local", "offline", "static", "bundle", "worker", "module", "canvas", "vector",
	"layout", "grid", "panel", "token", "theme", "contrast", "latency", "cache",
	"schema", "parser", "stream", "buffer", "digest", "cipher", "header", "status",
	"export", "import", "preset", "filter", "search", "query", "route", "endpoint",
	"client", "server", "deploy", "build", "target", "metric", "report", "sample",
	"matrix", "column", "border", "margin", "padding", "render", "preview", "output",
	"format", "encode", "decode", "verify", "signed", "strict", "policy", "origin",
	"device", "memory", "thread", "signal", "branch", "commit", "release", "stable",
}

// rng implements Mulberry32 seeded by 32-bit FNV-1a over UTF-8 bytes so Go and
// JavaScript produce identical output sequences for the same seed.
type rng struct {
	state uint32
}

func newRNG(seed string) *rng {
	h := uint32(2166136261)
	for i := range len(seed) {
		h ^= uint32(seed[i])
		h *= 16777619
	}
	if h == 0 {
		h = 0x6D2B79F5
	}
	return &rng{state: h}
}

func (r *rng) next() uint32 {
	r.state += 0x6D2B79F5
	t := r.state
	t = (t ^ (t >> 15)) * (t | 1)
	t ^= t + ((t ^ (t >> 7)) * (t | 61))
	return t ^ (t >> 14)
}

func (r *rng) intN(n int) int {
	return int(r.next() % uint32(n))
}

// GenerateText generates placeholder copy according to opts.
func GenerateText(opts TextOptions) (TextResult, error) {
	if opts.Corpus == "" {
		opts.Corpus = "lorem"
	}
	if opts.Unit == "" {
		opts.Unit = "paragraphs"
	}
	switch opts.Corpus {
	case "lorem", "english":
	default:
		return TextResult{}, fmt.Errorf("unknown corpus %q", opts.Corpus)
	}
	maxCount := MaxForUnit(opts.Unit)
	if maxCount == 0 {
		return TextResult{}, fmt.Errorf("unknown unit %q", opts.Unit)
	}
	if opts.Count < MinCount || opts.Count > maxCount {
		return TextResult{}, fmt.Errorf("count must be between %d and %d for %s", MinCount, maxCount, opts.Unit)
	}

	seed := strings.TrimSpace(opts.Seed)
	if seed == "" {
		seed = DefaultSeed
	}
	r := newRNG(seed + "|" + opts.Corpus + "|" + opts.Unit)

	var plain string
	var htmlOut string

	switch opts.Unit {
	case "words":
		words := make([]string, 0, opts.Count)
		if opts.Corpus == "lorem" && opts.StartClassic {
			for i := 0; i < opts.Count && i < len(classicOpening); i++ {
				w := strings.TrimRight(classicOpening[i], ",.")
				words = append(words, w)
			}
		}
		bank := loremWords
		if opts.Corpus == "english" {
			bank = englishWords
		}
		for len(words) < opts.Count {
			w := bank[r.intN(len(bank))]
			if len(words) == 0 {
				w = capitalize(w)
			}
			words = append(words, w)
		}
		plain = strings.Join(words, " ")
		if opts.WrapHTML {
			htmlOut = "<p>" + escapeHTML(plain) + "</p>"
		}

	case "sentences":
		sentences := make([]string, 0, opts.Count)
		for i := range opts.Count {
			if i == 0 && opts.Corpus == "lorem" && opts.StartClassic {
				sentences = append(sentences, strings.Join(classicOpening, " "))
				continue
			}
			sentences = append(sentences, nextSentence(r, opts.Corpus))
		}
		plain = strings.Join(sentences, " ")
		if opts.WrapHTML {
			htmlOut = "<p>" + escapeHTML(plain) + "</p>"
		}

	case "paragraphs":
		paragraphs := make([]string, 0, opts.Count)
		for p := range opts.Count {
			sentCount := 3 + r.intN(3) // 3 to 5 sentences per paragraph
			sents := make([]string, 0, sentCount)
			for s := range sentCount {
				if p == 0 && s == 0 && opts.Corpus == "lorem" && opts.StartClassic {
					sents = append(sents, strings.Join(classicOpening, " "))
					continue
				}
				sents = append(sents, nextSentence(r, opts.Corpus))
			}
			paragraphs = append(paragraphs, strings.Join(sents, " "))
		}
		plain = strings.Join(paragraphs, "\n\n")
		if opts.WrapHTML {
			parts := make([]string, len(paragraphs))
			for i, para := range paragraphs {
				parts[i] = "<p>" + escapeHTML(para) + "</p>"
			}
			htmlOut = strings.Join(parts, "\n")
		}

	case "bullets":
		items := make([]string, 0, opts.Count)
		for i := range opts.Count {
			if i == 0 && opts.Corpus == "lorem" && opts.StartClassic {
				items = append(items, strings.Join(classicOpening, " "))
				continue
			}
			items = append(items, nextSentence(r, opts.Corpus))
		}
		plainLines := make([]string, len(items))
		for i, item := range items {
			plainLines[i] = "- " + item
		}
		plain = strings.Join(plainLines, "\n")
		if opts.WrapHTML {
			var b strings.Builder
			b.WriteString("<ul>\n")
			for _, item := range items {
				b.WriteString("  <li>")
				b.WriteString(escapeHTML(item))
				b.WriteString("</li>\n")
			}
			b.WriteString("</ul>")
			htmlOut = b.String()
		}
	default:
		return TextResult{}, errors.New("unsupported unit")
	}

	output := plain
	if opts.WrapHTML {
		output = htmlOut
	}

	return TextResult{
		Output:     output,
		Words:      countWords(plain),
		Characters: utf8.RuneCountInString(output),
		Items:      opts.Count,
		Seed:       seed,
	}, nil
}

func nextSentence(r *rng, corpus string) string {
	if corpus == "english" {
		return englishSentences[r.intN(len(englishSentences))]
	}
	wordCount := 8 + r.intN(9) // 8 to 16 words
	words := make([]string, wordCount)
	commaAt := -1
	if wordCount >= 10 && r.intN(2) == 0 {
		commaAt = 3 + r.intN(wordCount-6)
	}
	for i := range wordCount {
		w := loremWords[r.intN(len(loremWords))]
		if i == 0 {
			w = capitalize(w)
		}
		if i == commaAt {
			w += ","
		}
		words[i] = w
	}
	return strings.Join(words, " ") + "."
}

func capitalize(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func countWords(s string) int {
	return len(strings.Fields(s))
}

func escapeHTML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}
