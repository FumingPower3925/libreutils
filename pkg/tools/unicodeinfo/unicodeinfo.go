// Package unicodeinfo inspects Unicode strings code point by code point:
// visible glyph previews and pill labels for invisible/control/bidi characters,
// UTF-8 bytes, UTF-16 code units, Unicode block, script, general category,
// HTML entities, Go/JS escapes, hidden/Trojan-Source/homoglyph warnings,
// invisible-character stripping, and pure-Go UAX #15 normalization (NFC, NFD,
// NFKC, NFKD).
//
// It uses only the Go standard library and serves as the reference engine for
// the browser script of the Unicode Character Inspector.
package unicodeinfo

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// NormForm names a Unicode normalization form.
type NormForm string

const (
	FormNFC  NormForm = "NFC"
	FormNFD  NormForm = "NFD"
	FormNFKC NormForm = "NFKC"
	FormNFKD NormForm = "NFKD"
)

// Warning codes reported by Inspect.
const (
	WarnBidi      = "bidi"
	WarnInvisible = "invisible"
	WarnBOM       = "bom"
	WarnHomoglyph = "homoglyph"
)

// CharInfo describes one Unicode scalar value in the inspected text.
type CharInfo struct {
	Index        int    `json:"index"`
	Char         string `json:"char"`
	Glyph        string `json:"glyph"`
	IsPill       bool   `json:"isPill"`
	CodePoint    string `json:"codePoint"`
	Decimal      int    `json:"decimal"`
	UTF8Hex      string `json:"utf8Hex"`
	UTF16Hex     string `json:"utf16Hex"`
	Block        string `json:"block"`
	Script       string `json:"script"`
	Category     string `json:"category"`
	CategoryCode string `json:"categoryCode"`
	HTMLEntity   string `json:"htmlEntity"`
	GoEscape     string `json:"goEscape"`
	JSEscape     string `json:"jsEscape"`
	Invisible    bool   `json:"invisible"`
	BidiControl  bool   `json:"bidiControl"`
	ConfusableOf string `json:"confusableOf"`
	Note         string `json:"note"`
}

// Warning summarizes one class of hidden or confusable characters found.
type Warning struct {
	Code    string `json:"code"`
	Title   string `json:"title"`
	Message string `json:"message"`
	Count   int    `json:"count"`
}

// NormEntry compares one Unicode normalization form against the input.
type NormEntry struct {
	Form        NormForm `json:"form"`
	Text        string   `json:"text"`
	CodePoints  int      `json:"codePoints"`
	UTF8Bytes   int      `json:"utf8Bytes"`
	HexPoints   string   `json:"hexPoints"`
	SameAsInput bool     `json:"sameAsInput"`
}

// Report is the full inspection output for a string.
type Report struct {
	Chars          []CharInfo  `json:"chars"`
	CodePointCount int         `json:"codePointCount"`
	UTF8Bytes      int         `json:"utf8Bytes"`
	UTF16Units     int         `json:"utf16Units"`
	InvisibleCount int         `json:"invisibleCount"`
	BidiCount      int         `json:"bidiCount"`
	BOMCount       int         `json:"bomCount"`
	HomoglyphCount int         `json:"homoglyphCount"`
	Scripts        []string    `json:"scripts"`
	Warnings       []Warning   `json:"warnings"`
	Normalizations []NormEntry `json:"normalizations"`
}

type specialChar struct {
	pill      string
	note      string
	invisible bool
	bidi      bool
}

var specialChars = map[rune]specialChar{
	0x0000: {"[NUL]", "Null character", false, false},
	0x0007: {"[BEL]", "Bell control", false, false},
	0x0008: {"[BS]", "Backspace", false, false},
	0x0009: {"[TAB]", "Horizontal tab", false, false},
	0x000A: {"[LF]", "Line feed (newline)", false, false},
	0x000B: {"[VT]", "Vertical tab", false, false},
	0x000C: {"[FF]", "Form feed", false, false},
	0x000D: {"[CR]", "Carriage return", false, false},
	0x001B: {"[ESC]", "Escape control", false, false},
	0x0020: {"[SP]", "ASCII space", false, false},
	0x007F: {"[DEL]", "Delete control", false, false},
	0x00A0: {"[NBSP]", "No-break space", false, false},
	0x00AD: {"[SHY]", "Soft hyphen (invisible)", true, false},
	0x034F: {"[CGJ]", "Combining grapheme joiner", true, false},
	0x061C: {"[ALM]", "Arabic letter mark (BiDi)", true, true},
	0x1680: {"[OSPM]", "Ogham space mark", false, false},
	0x180E: {"[MVS]", "Mongolian vowel separator", true, false},
	0x2000: {"[NQSP]", "En quad", false, false},
	0x2001: {"[MQSP]", "Em quad", false, false},
	0x2002: {"[ENSP]", "En space", false, false},
	0x2003: {"[EMSP]", "Em space", false, false},
	0x2004: {"[3/MSP]", "Three-per-em space", false, false},
	0x2005: {"[4/MSP]", "Four-per-em space", false, false},
	0x2006: {"[6/MSP]", "Six-per-em space", false, false},
	0x2007: {"[FSP]", "Figure space", false, false},
	0x2008: {"[PSP]", "Punctuation space", false, false},
	0x2009: {"[THSP]", "Thin space", false, false},
	0x200A: {"[HSP]", "Hair space", false, false},
	0x200B: {"[ZWSP]", "Zero-width space", true, false},
	0x200C: {"[ZWNJ]", "Zero-width non-joiner", true, false},
	0x200D: {"[ZWJ]", "Zero-width joiner", true, false},
	0x200E: {"[LRM]", "Left-to-right mark (BiDi)", true, true},
	0x200F: {"[RLM]", "Right-to-left mark (BiDi)", true, true},
	0x2028: {"[LS]", "Line separator", false, false},
	0x2029: {"[PS]", "Paragraph separator", false, false},
	0x202A: {"[LRE]", "Left-to-right embedding (BiDi override)", true, true},
	0x202B: {"[RLE]", "Right-to-left embedding (BiDi override)", true, true},
	0x202C: {"[PDF]", "Pop directional formatting (BiDi)", true, true},
	0x202D: {"[LRO]", "Left-to-right override (Trojan Source BiDi)", true, true},
	0x202E: {"[RLO]", "Right-to-left override (Trojan Source BiDi)", true, true},
	0x202F: {"[NNBSP]", "Narrow no-break space", false, false},
	0x205F: {"[MMSP]", "Medium mathematical space", false, false},
	0x2060: {"[WJ]", "Word joiner (zero-width)", true, false},
	0x2061: {"[FA]", "Function application (invisible)", true, false},
	0x2062: {"[IT]", "Invisible times", true, false},
	0x2063: {"[IS]", "Invisible separator", true, false},
	0x2064: {"[IP]", "Invisible plus", true, false},
	0x2066: {"[LRI]", "Left-to-right isolate (Trojan Source BiDi)", true, true},
	0x2067: {"[RLI]", "Right-to-left isolate (Trojan Source BiDi)", true, true},
	0x2068: {"[FSI]", "First strong isolate (Trojan Source BiDi)", true, true},
	0x2069: {"[PDI]", "Pop directional isolate (Trojan Source BiDi)", true, true},
	0x3000: {"[IDSP]", "Ideographic space", false, false},
	0xFE0E: {"[VS15]", "Variation selector-15 (text presentation)", false, false},
	0xFE0F: {"[VS16]", "Variation selector-16 (emoji presentation)", false, false},
	0xFEFF: {"[BOM]", "Byte order mark / zero-width no-break space", true, false},
	0xFFFD: {"[REPL]", "Unicode replacement character", false, false},
}

// Cyrillic and Greek homoglyphs that visually mimic ASCII Latin letters.
var homoglyphs = map[rune]string{
	// Cyrillic uppercase
	0x0410: "A", 0x0412: "B", 0x0415: "E", 0x041A: "K", 0x041C: "M",
	0x041D: "H", 0x041E: "O", 0x0420: "P", 0x0421: "C", 0x0422: "T",
	0x0425: "X", 0x0406: "I", 0x0408: "J", 0x0405: "S",
	// Cyrillic lowercase
	0x0430: "a", 0x0435: "e", 0x043E: "o", 0x0440: "p", 0x0441: "c",
	0x0443: "y", 0x0445: "x", 0x0456: "i", 0x0458: "j", 0x0455: "s",
	0x0501: "d",
	// Greek uppercase
	0x0391: "A", 0x0392: "B", 0x0395: "E", 0x0396: "Z", 0x0397: "H",
	0x0399: "I", 0x039A: "K", 0x039C: "M", 0x039D: "N", 0x039F: "O",
	0x03A1: "P", 0x03A4: "T", 0x03A5: "Y", 0x03A7: "X",
	// Greek lowercase
	0x03B1: "a", 0x03B9: "i", 0x03BD: "v", 0x03BF: "o", 0x03C1: "p",
}

// IsInvisible reports whether r is a zero-width, BiDi control, BOM, or Unicode
// Tag character that StripInvisible removes.
func IsInvisible(r rune) bool {
	if sp, ok := specialChars[r]; ok && sp.invisible {
		return true
	}
	return r >= 0xE0000 && r <= 0xE007F
}

// IsBidiControl reports whether r is a BiDi formatting/override/isolate control.
func IsBidiControl(r rune) bool {
	sp, ok := specialChars[r]
	return ok && sp.bidi
}

// StripInvisible removes all invisible zero-width, BiDi control, BOM, and tag
// characters from input.
func StripInvisible(input string) string {
	var b strings.Builder
	b.Grow(len(input))
	for _, r := range input {
		if !IsInvisible(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Inspect analyzes every Unicode scalar value in input, builds hidden/confusable
// warnings, and computes side-by-side NFC/NFD/NFKC/NFKD normalizations.
func Inspect(input string) Report {
	if input == "" {
		return Report{
			Chars:          []CharInfo{},
			Scripts:        []string{},
			Warnings:       []Warning{},
			Normalizations: []NormEntry{},
		}
	}

	// First pass: check whether Latin script is present so we flag mixed-script
	// Cyrillic/Greek homoglyphs without false positives on pure Cyrillic/Greek text.
	hasLatin := false
	scriptSet := map[string]struct{}{}
	for _, r := range input {
		sc := Script(r)
		if sc == "Latin" {
			hasLatin = true
		}
		if sc != "Common" && sc != "Inherited" {
			scriptSet[sc] = struct{}{}
		}
	}

	scripts := make([]string, 0, len(scriptSet))
	for sc := range scriptSet {
		scripts = append(scripts, sc)
	}
	slices.Sort(scripts)

	chars := make([]CharInfo, 0, utf8.RuneCountInString(input))
	utf16Units := 0
	invisibleCount := 0
	bidiCount := 0
	bomCount := 0
	homoglyphCount := 0
	idx := 0

	for _, r := range input {
		cat, catCode := Category(r)
		sc := Script(r)
		blk := Block(r)
		glyph, isPill, note := glyphPreview(r, catCode)
		inv := IsInvisible(r)
		bidi := IsBidiControl(r)
		if inv {
			invisibleCount++
		}
		if bidi {
			bidiCount++
		}
		if r == 0xFEFF {
			bomCount++
		}
		confusable := ""
		if hasLatin {
			if mimics, ok := homoglyphs[r]; ok {
				confusable = mimics
				homoglyphCount++
				note = fmt.Sprintf("Mixed-script homoglyph (%s mimics Latin '%s')", sc, mimics)
			}
		}

		u16 := utf16Hex(r)
		if r > 0xFFFF {
			utf16Units += 2
		} else {
			utf16Units++
		}

		chars = append(chars, CharInfo{
			Index:        idx,
			Char:         string(r),
			Glyph:        glyph,
			IsPill:       isPill,
			CodePoint:    formatCodePoint(r),
			Decimal:      int(r),
			UTF8Hex:      utf8Hex(r),
			UTF16Hex:     u16,
			Block:        blk,
			Script:       sc,
			Category:     cat,
			CategoryCode: catCode,
			HTMLEntity:   fmt.Sprintf("&#x%X;", r),
			GoEscape:     goEscape(r),
			JSEscape:     jsEscape(r),
			Invisible:    inv,
			BidiControl:  bidi,
			ConfusableOf: confusable,
			Note:         note,
		})
		idx++
	}

	warnings := buildWarnings(bidiCount, invisibleCount, bomCount, homoglyphCount)
	norms := compareNormalizations(input)

	return Report{
		Chars:          chars,
		CodePointCount: len(chars),
		UTF8Bytes:      len(input),
		UTF16Units:     utf16Units,
		InvisibleCount: invisibleCount,
		BidiCount:      bidiCount,
		BOMCount:       bomCount,
		HomoglyphCount: homoglyphCount,
		Scripts:        scripts,
		Warnings:       warnings,
		Normalizations: norms,
	}
}

func buildWarnings(bidiCount, invisibleCount, bomCount, homoglyphCount int) []Warning {
	warnings := make([]Warning, 0, 4)
	if bidiCount > 0 {
		warnings = append(warnings, Warning{
			Code:    WarnBidi,
			Title:   "BiDi override or directional control detected",
			Message: fmt.Sprintf("Found %d bidirectional control character(s) that can reorder rendered text (Trojan Source risk).", bidiCount),
			Count:   bidiCount,
		})
	}
	if bomCount > 0 {
		warnings = append(warnings, Warning{
			Code:    WarnBOM,
			Title:   "Byte Order Mark (U+FEFF) detected",
			Message: fmt.Sprintf("Found %d U+FEFF Byte Order Mark character(s) inside the text.", bomCount),
			Count:   bomCount,
		})
	}
	otherInvisible := invisibleCount - bidiCount - bomCount
	if otherInvisible > 0 {
		warnings = append(warnings, Warning{
			Code:    WarnInvisible,
			Title:   "Invisible zero-width characters detected",
			Message: fmt.Sprintf("Found %d zero-width or invisible format character(s) such as ZWSP, ZWNJ, ZWJ, or soft hyphen.", otherInvisible),
			Count:   otherInvisible,
		})
	}
	if homoglyphCount > 0 {
		warnings = append(warnings, Warning{
			Code:    WarnHomoglyph,
			Title:   "Mixed-script homoglyphs detected",
			Message: fmt.Sprintf("Found %d Cyrillic or Greek lookalike character(s) mixed with Latin text.", homoglyphCount),
			Count:   homoglyphCount,
		})
	}
	return warnings
}

func compareNormalizations(input string) []NormEntry {
	forms := []NormForm{FormNFC, FormNFD, FormNFKC, FormNFKD}
	out := make([]NormEntry, len(forms))
	for i, f := range forms {
		norm := Normalize(input, f)
		out[i] = NormEntry{
			Form:        f,
			Text:        norm,
			CodePoints:  utf8.RuneCountInString(norm),
			UTF8Bytes:   len(norm),
			HexPoints:   formatCodePointSequence(norm),
			SameAsInput: norm == input,
		}
	}
	return out
}

func formatCodePointSequence(s string) string {
	var parts []string
	for _, r := range s {
		parts = append(parts, formatCodePoint(r))
	}
	return strings.Join(parts, " ")
}

func formatCodePoint(r rune) string {
	return fmt.Sprintf("U+%04X", r)
}

func utf8Hex(r rune) string {
	var buf [utf8.UTFMax]byte
	n := utf8.EncodeRune(buf[:], r)
	parts := make([]string, n)
	for i := range n {
		parts[i] = fmt.Sprintf("%02X", buf[i])
	}
	return strings.Join(parts, " ")
}

func utf16Hex(r rune) string {
	if r <= 0xFFFF {
		return fmt.Sprintf("%04X", r)
	}
	r1, r2 := utf16.EncodeRune(r)
	return fmt.Sprintf("%04X %04X", r1, r2)
}

func goEscape(r rune) string {
	if r <= 0xFFFF {
		return fmt.Sprintf(`\u%04X`, r)
	}
	return fmt.Sprintf(`\U%08X`, r)
}

func jsEscape(r rune) string {
	if r <= 0xFFFF {
		return fmt.Sprintf(`\u%04X`, r)
	}
	return fmt.Sprintf(`\u{%X}`, r)
}

func glyphPreview(r rune, catCode string) (glyph string, isPill bool, note string) {
	if sp, ok := specialChars[r]; ok {
		return sp.pill, true, sp.note
	}
	if r >= 0xE0000 && r <= 0xE007F {
		return "[TAG]", true, "Unicode Tag character (invisible)"
	}
	if (r >= 0xFE00 && r <= 0xFE0F) || (r >= 0xE0100 && r <= 0xE01EF) {
		return "[VS]", true, "Variation selector"
	}
	switch catCode {
	case "Cc":
		return "[CTRL]", true, "Control character"
	case "Cf":
		return "[FMT]", true, "Format character"
	case "Zs":
		return "[SP]", true, "Space separator"
	case "Zl":
		return "[LS]", true, "Line separator"
	case "Zp":
		return "[PS]", true, "Paragraph separator"
	case "Mn", "Mc", "Me":
		// Show combining marks on a dotted circle so they are clearly visible.
		return "\u25CC" + string(r), false, "Combining mark"
	}
	return string(r), false, ""
}

type categoryEntry struct {
	code  string
	label string
	table *unicode.RangeTable
}

var categoryList = []categoryEntry{
	{"Lu", "Letter", unicode.Lu},
	{"Ll", "Letter", unicode.Ll},
	{"Lt", "Letter", unicode.Lt},
	{"Lm", "Letter", unicode.Lm},
	{"Lo", "Letter", unicode.Lo},
	{"Mn", "Mark", unicode.Mn},
	{"Mc", "Mark", unicode.Mc},
	{"Me", "Mark", unicode.Me},
	{"Nd", "Number", unicode.Nd},
	{"Nl", "Number", unicode.Nl},
	{"No", "Number", unicode.No},
	{"Pc", "Punctuation", unicode.Pc},
	{"Pd", "Punctuation", unicode.Pd},
	{"Ps", "Punctuation", unicode.Ps},
	{"Pe", "Punctuation", unicode.Pe},
	{"Pi", "Punctuation", unicode.Pi},
	{"Pf", "Punctuation", unicode.Pf},
	{"Po", "Punctuation", unicode.Po},
	{"Sm", "Symbol", unicode.Sm},
	{"Sc", "Symbol", unicode.Sc},
	{"Sk", "Symbol", unicode.Sk},
	{"So", "Symbol", unicode.So},
	{"Zs", "Separator", unicode.Zs},
	{"Zl", "Separator", unicode.Zl},
	{"Zp", "Separator", unicode.Zp},
	{"Cc", "Control", unicode.Cc},
	{"Cf", "Format", unicode.Cf},
	{"Cs", "Other", unicode.Cs},
	{"Co", "Other", unicode.Co},
}

// Category returns the human-readable general category name and 2-letter code.
func Category(r rune) (label, code string) {
	for _, entry := range categoryList {
		if unicode.Is(entry.table, r) {
			return entry.label, entry.code
		}
	}
	return "Other", "Cn"
}

type scriptEntry struct {
	name  string
	table *unicode.RangeTable
}

var scriptList = []scriptEntry{
	{"Latin", unicode.Latin},
	{"Common", unicode.Common},
	{"Inherited", unicode.Inherited},
	{"Han", unicode.Han},
	{"Hiragana", unicode.Hiragana},
	{"Katakana", unicode.Katakana},
	{"Hangul", unicode.Hangul},
	{"Cyrillic", unicode.Cyrillic},
	{"Greek", unicode.Greek},
	{"Arabic", unicode.Arabic},
	{"Hebrew", unicode.Hebrew},
	{"Devanagari", unicode.Devanagari},
	{"Bengali", unicode.Bengali},
	{"Gurmukhi", unicode.Gurmukhi},
	{"Gujarati", unicode.Gujarati},
	{"Tamil", unicode.Tamil},
	{"Telugu", unicode.Telugu},
	{"Kannada", unicode.Kannada},
	{"Malayalam", unicode.Malayalam},
	{"Thai", unicode.Thai},
	{"Lao", unicode.Lao},
	{"Tibetan", unicode.Tibetan},
	{"Myanmar", unicode.Myanmar},
	{"Georgian", unicode.Georgian},
	{"Armenian", unicode.Armenian},
	{"Ethiopic", unicode.Ethiopic},
	{"Khmer", unicode.Khmer},
	{"Bopomofo", unicode.Bopomofo},
	{"Braille", unicode.Braille},
	{"Syriac", unicode.Syriac},
	{"Cherokee", unicode.Cherokee},
	{"Sinhala", unicode.Sinhala},
}

// Script returns the Unicode script name for r (matching the JS twin).
func Script(r rune) string {
	for _, entry := range scriptList {
		if unicode.Is(entry.table, r) {
			return entry.name
		}
	}
	return "Other"
}

type blockRange struct {
	lo, hi rune
	name   string
}

// Sorted Unicode blocks (kept identical in Go and JS for 100% parity).
var unicodeBlocks = []blockRange{
	{0x0000, 0x007F, "Basic Latin"},
	{0x0080, 0x00FF, "Latin-1 Supplement"},
	{0x0100, 0x017F, "Latin Extended-A"},
	{0x0180, 0x024F, "Latin Extended-B"},
	{0x0250, 0x02AF, "IPA Extensions"},
	{0x02B0, 0x02FF, "Spacing Modifier Letters"},
	{0x0300, 0x036F, "Combining Diacritical Marks"},
	{0x0370, 0x03FF, "Greek and Coptic"},
	{0x0400, 0x04FF, "Cyrillic"},
	{0x0500, 0x052F, "Cyrillic Supplement"},
	{0x0530, 0x058F, "Armenian"},
	{0x0590, 0x05FF, "Hebrew"},
	{0x0600, 0x06FF, "Arabic"},
	{0x0700, 0x074F, "Syriac"},
	{0x0900, 0x097F, "Devanagari"},
	{0x0980, 0x09FF, "Bengali"},
	{0x0A00, 0x0A7F, "Gurmukhi"},
	{0x0A80, 0x0AFF, "Gujarati"},
	{0x0B80, 0x0BFF, "Tamil"},
	{0x0C00, 0x0C7F, "Telugu"},
	{0x0C80, 0x0CFF, "Kannada"},
	{0x0D00, 0x0D7F, "Malayalam"},
	{0x0D80, 0x0DFF, "Sinhala"},
	{0x0E00, 0x0E7F, "Thai"},
	{0x0E80, 0x0EFF, "Lao"},
	{0x0F00, 0x0FFF, "Tibetan"},
	{0x1000, 0x109F, "Myanmar"},
	{0x10A0, 0x10FF, "Georgian"},
	{0x1100, 0x11FF, "Hangul Jamo"},
	{0x1200, 0x137F, "Ethiopic"},
	{0x13A0, 0x13FF, "Cherokee"},
	{0x1680, 0x169F, "Ogham"},
	{0x1780, 0x17FF, "Khmer"},
	{0x1800, 0x18AF, "Mongolian"},
	{0x1E00, 0x1EFF, "Latin Extended Additional"},
	{0x1F00, 0x1FFF, "Greek Extended"},
	{0x2000, 0x206F, "General Punctuation"},
	{0x2070, 0x209F, "Superscripts and Subscripts"},
	{0x20A0, 0x20CF, "Currency Symbols"},
	{0x20D0, 0x20FF, "Combining Diacritical Marks for Symbols"},
	{0x2100, 0x214F, "Letterlike Symbols"},
	{0x2150, 0x218F, "Number Forms"},
	{0x2190, 0x21FF, "Arrows"},
	{0x2200, 0x22FF, "Mathematical Operators"},
	{0x2300, 0x23FF, "Miscellaneous Technical"},
	{0x2400, 0x243F, "Control Pictures"},
	{0x2460, 0x24FF, "Enclosed Alphanumerics"},
	{0x2500, 0x257F, "Box Drawing"},
	{0x2580, 0x259F, "Block Elements"},
	{0x25A0, 0x25FF, "Geometric Shapes"},
	{0x2600, 0x26FF, "Miscellaneous Symbols"},
	{0x2700, 0x27BF, "Dingbats"},
	{0x2800, 0x28FF, "Braille Patterns"},
	{0x2900, 0x297F, "Supplemental Arrows-B"},
	{0x2980, 0x29FF, "Miscellaneous Mathematical Symbols-B"},
	{0x2A00, 0x2AFF, "Supplemental Mathematical Operators"},
	{0x2B00, 0x2BFF, "Miscellaneous Symbols and Arrows"},
	{0x2E80, 0x2EFF, "CJK Radicals Supplement"},
	{0x3000, 0x303F, "CJK Symbols and Punctuation"},
	{0x3040, 0x309F, "Hiragana"},
	{0x30A0, 0x30FF, "Katakana"},
	{0x3100, 0x312F, "Bopomofo"},
	{0x3130, 0x318F, "Hangul Compatibility Jamo"},
	{0x3200, 0x32FF, "Enclosed CJK Letters and Months"},
	{0x3300, 0x33FF, "CJK Compatibility"},
	{0x3400, 0x4DBF, "CJK Unified Ideographs Extension A"},
	{0x4E00, 0x9FFF, "CJK Unified Ideographs"},
	{0xAC00, 0xD7AF, "Hangul Syllables"},
	{0xE000, 0xF8FF, "Private Use Area"},
	{0xF900, 0xFAFF, "CJK Compatibility Ideographs"},
	{0xFB00, 0xFB4F, "Alphabetic Presentation Forms"},
	{0xFB50, 0xFDFF, "Arabic Presentation Forms-A"},
	{0xFE00, 0xFE0F, "Variation Selectors"},
	{0xFE20, 0xFE2F, "Combining Half Marks"},
	{0xFE30, 0xFE4F, "CJK Compatibility Forms"},
	{0xFE50, 0xFE6F, "Small Form Variants"},
	{0xFE70, 0xFEFF, "Arabic Presentation Forms-B"},
	{0xFF00, 0xFFEF, "Halfwidth and Fullwidth Forms"},
	{0xFFF0, 0xFFFF, "Specials"},
	{0x1D400, 0x1D7FF, "Mathematical Alphanumeric Symbols"},
	{0x1F000, 0x1F02F, "Mahjong Tiles"},
	{0x1F0A0, 0x1F0FF, "Playing Cards"},
	{0x1F100, 0x1F1FF, "Enclosed Alphanumeric Supplement"},
	{0x1F200, 0x1F2FF, "Enclosed Ideographic Supplement"},
	{0x1F300, 0x1F5FF, "Miscellaneous Symbols and Pictographs"},
	{0x1F600, 0x1F64F, "Emoticons"},
	{0x1F650, 0x1F67F, "Ornamental Dingbats"},
	{0x1F680, 0x1F6FF, "Transport and Map Symbols"},
	{0x1F700, 0x1F77F, "Alchemical Symbols"},
	{0x1F780, 0x1F7FF, "Geometric Shapes Extended"},
	{0x1F800, 0x1F8FF, "Supplemental Arrows-C"},
	{0x1F900, 0x1F9FF, "Supplemental Symbols and Pictographs"},
	{0x1FA00, 0x1FA6F, "Chess Symbols"},
	{0x1FA70, 0x1FAFF, "Symbols and Pictographs Extended-A"},
	{0x20000, 0x2A6DF, "CJK Unified Ideographs Extension B"},
	{0xE0000, 0xE007F, "Tags"},
	{0xE0100, 0xE01EF, "Variation Selectors Supplement"},
}

// Block returns the Unicode block name for r.
func Block(r rune) string {
	lo, hi := 0, len(unicodeBlocks)-1
	for lo <= hi {
		mid := (lo + hi) / 2
		b := unicodeBlocks[mid]
		switch {
		case r < b.lo:
			hi = mid - 1
		case r > b.hi:
			lo = mid + 1
		default:
			return b.name
		}
	}
	return "Other"
}

// --- Pure-Go UAX #15 Unicode Normalization (NFC, NFD, NFKC, NFKD) ------------

const (
	hangulSBase  = 0xAC00
	hangulLBase  = 0x1100
	hangulVBase  = 0x1161
	hangulTBase  = 0x11A7
	hangulLCount = 19
	hangulVCount = 21
	hangulTCount = 28
	hangulNCount = hangulVCount * hangulTCount // 588
	hangulSCount = hangulLCount * hangulNCount // 11172
)

func cccOf(r rune) uint8 {
	lo, hi := 0, len(cccTable)-1
	for lo <= hi {
		mid := (lo + hi) / 2
		e := cccTable[mid]
		switch {
		case r < e.lo:
			hi = mid - 1
		case r > e.hi:
			lo = mid + 1
		default:
			return e.class
		}
	}
	return 0
}

// Normalize transforms input into the requested Unicode normalization form
// (NFC, NFD, NFKC, or NFKD) using pure Go standard library code.
func Normalize(input string, form NormForm) string {
	if input == "" {
		return ""
	}
	compat := form == FormNFKD || form == FormNFKC
	runes := decompose(input, compat)
	canonicalOrder(runes)
	if form == FormNFC || form == FormNFKC {
		runes = compose(runes)
	}
	return string(runes)
}

func decompose(input string, compat bool) []rune {
	out := make([]rune, 0, len(input))
	for _, r := range input {
		if r >= hangulSBase && r < hangulSBase+hangulSCount {
			sIndex := r - hangulSBase
			l := hangulLBase + sIndex/hangulNCount
			v := hangulVBase + (sIndex%hangulNCount)/hangulTCount
			t := hangulTBase + sIndex%hangulTCount
			out = append(out, l, v)
			if t != hangulTBase {
				out = append(out, t)
			}
			continue
		}
		if compat {
			if d, ok := compatDecompTable[r]; ok {
				for _, dr := range d {
					out = append(out, dr)
				}
				continue
			}
		}
		if d, ok := canonDecompTable[r]; ok {
			for _, dr := range d {
				out = append(out, dr)
			}
			continue
		}
		out = append(out, r)
	}
	return out
}

func canonicalOrder(runes []rune) {
	n := len(runes)
	for i := 0; i < n; {
		if cccOf(runes[i]) == 0 {
			i++
			continue
		}
		j := i + 1
		for j < n && cccOf(runes[j]) != 0 {
			j++
		}
		// Insertion sort on combining run [i:j] preserves stability.
		for a := i + 1; a < j; a++ {
			cur := runes[a]
			curCCC := cccOf(cur)
			b := a - 1
			for b >= i && cccOf(runes[b]) > curCCC {
				runes[b+1] = runes[b]
				b--
			}
			runes[b+1] = cur
		}
		i = j
	}
}

func compose(runes []rune) []rune {
	if len(runes) == 0 {
		return runes
	}
	out := make([]rune, 0, len(runes))
	starterIdx := -1
	var lastCCC uint8

	for _, ch := range runes {
		chCCC := cccOf(ch)
		if starterIdx >= 0 && (lastCCC < chCCC || lastCCC == 0) {
			starter := out[starterIdx]
			if composed, ok := composePair(starter, ch); ok {
				out[starterIdx] = composed
				continue
			}
		}
		if chCCC == 0 {
			starterIdx = len(out)
			lastCCC = 0
		} else {
			lastCCC = chCCC
		}
		out = append(out, ch)
	}
	return out
}

func composePair(a, b rune) (rune, bool) {
	// Hangul L + V -> LV
	if a >= hangulLBase && a < hangulLBase+hangulLCount && b >= hangulVBase && b < hangulVBase+hangulVCount {
		lIndex := a - hangulLBase
		vIndex := b - hangulVBase
		return hangulSBase + (lIndex*hangulVCount+vIndex)*hangulTCount, true
	}
	// Hangul LV + T -> LVT
	if a >= hangulSBase && a < hangulSBase+hangulSCount && (a-hangulSBase)%hangulTCount == 0 && b > hangulTBase && b < hangulTBase+hangulTCount {
		return a + (b - hangulTBase), true
	}
	c, ok := canonCompTable[compPair{a, b}]
	return c, ok
}
