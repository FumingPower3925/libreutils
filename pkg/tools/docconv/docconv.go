// Package docconv converts documents between Word (.docx), PDF, Markdown,
// HTML and plain text, through one small document model: headings, paragraphs,
// lists, tables, code, quotes, rules and images, with bold, italic, underline,
// code and links inside the text.
//
// Every reader treats the file as hostile. A Word document is unpacked through
// pkg/tools/ooxml, which bounds the entry count, the unpacked size and the
// compression ratio, and its XML is scanned without entities. A PDF goes
// through pkg/tools/pdftool, which refuses cyclic objects and bounds what it
// inflates. Markdown and HTML are parsed into the model, never into markup: what
// the writers produce is built from the model alone, with every text escaped and
// only a few kinds of link and image let through.
//
// The browser twin of this package is the script of the tool, and the tests
// hold the two to the same model and the same bytes.
package docconv

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/FumingPower3925/libreutils/pkg/tools/ooxml"
)

// The bounds on what is read.
const (
	// MaxInput is the largest Word or PDF file, in bytes.
	MaxInput = 64 << 20
	// MaxText is the largest Markdown, HTML or text input, in bytes.
	MaxText = 8 << 20
	// MaxBlocks is the most blocks of a document, nested ones included.
	MaxBlocks = 200_000
	// MaxNodes is the most XML nodes of a Word document.
	MaxNodes = 2_000_000
	// MaxDepth is how deeply XML may nest.
	MaxDepth = 64
	// MaxNest is how deeply lists and quotes may nest.
	MaxNest = 24
	// MaxImages and MaxImageBytes bound the pictures of a document.
	MaxImages     = 500
	MaxImageBytes = 20 << 20
	MaxImageTotal = 64 << 20
	// MaxImagePixels bounds the area of one picture.
	MaxImagePixels = 50_000_000
	// MaxPDFPages bounds the pages read from a PDF, and written to one.
	MaxPDFPages = 2000
)

// Limits is what a Word package may unpack to.
var Limits = ooxml.Limits{
	MaxArchive: MaxInput,
	MaxEntries: 2000,
	MaxEntry:   64 << 20,
	MaxTotal:   192 << 20,
	MaxRatio:   200,
}

// Kind is the kind of a block.
type Kind string

// The kinds of block.
const (
	Heading   Kind = "heading"
	Paragraph Kind = "paragraph"
	Code      Kind = "code"
	Quote     Kind = "quote"
	Bullets   Kind = "bullets"
	Numbered  Kind = "numbered"
	Table     Kind = "table"
	Rule      Kind = "rule"
	Picture   Kind = "image"
)

// Inline is a run of text with the same look. Link is the address the text
// points to, and is empty for text that is not a link.
type Inline struct {
	Text      string `json:"text"`
	Bold      bool   `json:"bold,omitempty"`
	Italic    bool   `json:"italic,omitempty"`
	Underline bool   `json:"underline,omitempty"`
	Code      bool   `json:"code,omitempty"`
	Link      string `json:"link,omitempty"`
}

// Image is a picture, PNG or JPEG, with its size in pixels.
type Image struct {
	Data   []byte `json:"data"`
	Mime   string `json:"mime"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Alt    string `json:"alt,omitempty"`
}

// Block is one block of a document.
type Block struct {
	Kind Kind `json:"kind"`
	// Level is the level of a heading, 1 to 6.
	Level int `json:"level,omitempty"`
	// Inlines is the text of a heading or a paragraph.
	Inlines []Inline `json:"inlines,omitempty"`
	// Text is the text of a code block, and Lang its language if it named one.
	Text string `json:"text,omitempty"`
	Lang string `json:"lang,omitempty"`
	// Blocks are the contents of a quote.
	Blocks []Block `json:"blocks,omitempty"`
	// Items are the items of a list, each of them blocks. Start is the number
	// an ordered list starts at.
	Items [][]Block `json:"items,omitempty"`
	Start int       `json:"start,omitempty"`
	// Rows are the rows of a table, each a list of cells of inlines; Header
	// says that the first row is a header.
	Rows   [][][]Inline `json:"rows,omitempty"`
	Header bool         `json:"header,omitempty"`
	// Image is the picture of an image block.
	Image *Image `json:"image,omitempty"`
}

// Document is what every reader produces and every writer takes.
type Document struct {
	Title  string  `json:"title,omitempty"`
	Author string  `json:"author,omitempty"`
	Blocks []Block `json:"blocks,omitempty"`
	// Notes say what the reader left out or guessed.
	Notes []string `json:"notes,omitempty"`
	// NoText is set for a PDF that has pages but no text in them: a scan.
	NoText bool `json:"noText,omitempty"`
}

// Errors the readers share with the script.
var (
	ErrEmpty    = errors.New("the document is empty: there is nothing to convert")
	ErrNoText   = errors.New("the file is not valid UTF-8 text")
	ErrNotWord  = errors.New("this ZIP file is not a Word document: it has no word/document.xml")
	ErrLegacy   = errors.New("this is an old binary Word file (.doc) or a password-protected one, which cannot be read; save it as .docx first")
	ErrNotPDF   = errors.New("this is not a PDF file: it does not start with %PDF-")
	ErrScanned  = errors.New("this PDF has no text that can be extracted: it looks like a scan or a set of pictures")
	ErrEncrypt  = errors.New("this PDF is encrypted or password-protected and cannot be read")
	ErrCorrupt  = errors.New("this PDF is damaged or truncated and cannot be read")
	ErrTooLarge = errors.New("the document has too many parts to convert")
)

func tooLarge(what string, limit int) error {
	return fmt.Errorf("the document has more than %d %s; the limit is %d", limit, what, limit)
}

// note adds a note once.
func (d *Document) note(text string) {
	if slices.Contains(d.Notes, text) {
		return
	}
	d.Notes = append(d.Notes, text)
}

// --- Text helpers ------------------------------------------------------------

// safeLink returns the address if it is one the converter lets through, and
// "" if not: only http, https, mailto and tel.
func safeLink(u string) string {
	u = strings.TrimSpace(u)
	clean := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, u)
	lower := strings.ToLower(clean)
	for _, scheme := range []string{"http://", "https://", "mailto:", "tel:"} {
		if strings.HasPrefix(lower, scheme) && len(clean) > len(scheme) && !strings.ContainsAny(clean, " <>\"\\`{}|^") {
			return clean
		}
	}
	return ""
}

func plain(inlines []Inline) string {
	var b strings.Builder
	for _, in := range inlines {
		b.WriteString(in.Text)
	}
	return b.String()
}

// merge joins neighbouring runs that look the same.
func merge(inlines []Inline) []Inline {
	var out []Inline
	for _, in := range inlines {
		if in.Text == "" {
			continue
		}
		if n := len(out); n > 0 {
			last := &out[n-1]
			if last.Bold == in.Bold && last.Italic == in.Italic && last.Underline == in.Underline && last.Code == in.Code && last.Link == in.Link {
				last.Text += in.Text
				continue
			}
		}
		out = append(out, in)
	}
	return out
}

// trimInlines removes the white space at both ends of a run of text.
func trimInlines(inlines []Inline) []Inline {
	out := append([]Inline(nil), merge(inlines)...)
	for len(out) > 0 {
		out[0].Text = strings.TrimLeft(out[0].Text, " \t\n\r")
		if out[0].Text != "" {
			break
		}
		out = out[1:]
	}
	for len(out) > 0 {
		last := &out[len(out)-1]
		last.Text = strings.TrimRight(last.Text, " \t\n\r")
		if last.Text != "" {
			break
		}
		out = out[:len(out)-1]
	}
	return out
}

func blank(inlines []Inline) bool { return strings.TrimSpace(plain(inlines)) == "" }

// Stats summarises a document.
type Stats struct {
	Words      int `json:"words"`
	Headings   int `json:"headings"`
	Paragraphs int `json:"paragraphs"`
	Lists      int `json:"lists"`
	Tables     int `json:"tables"`
	Images     int `json:"images"`
	CodeBlocks int `json:"codeBlocks"`
}

// Stats counts the parts of a document.
func (d *Document) Stats() Stats {
	var s Stats
	var walk func([]Block)
	words := func(text string) { s.Words += len(strings.Fields(text)) }
	walk = func(blocks []Block) {
		for _, b := range blocks {
			switch b.Kind {
			case Heading:
				s.Headings++
				words(plain(b.Inlines))
			case Paragraph:
				s.Paragraphs++
				words(plain(b.Inlines))
			case Code:
				s.CodeBlocks++
				words(b.Text)
			case Quote:
				walk(b.Blocks)
			case Bullets, Numbered:
				s.Lists++
				for _, item := range b.Items {
					walk(item)
				}
			case Table:
				s.Tables++
				for _, row := range b.Rows {
					for _, cell := range row {
						words(plain(cell))
					}
				}
			case Picture:
				s.Images++
			}
		}
	}
	walk(d.Blocks)
	return s
}

// --- Reading by content ------------------------------------------------------

// Read opens a file of any of the input formats. The name only helps to tell
// the text formats apart.
func Read(data []byte, name string) (*Document, error) {
	if len(data) == 0 {
		return nil, ErrEmpty
	}
	lower := strings.ToLower(name)
	head := data[:min(len(data), 1024)]
	switch {
	case strings.Contains(string(head), "%PDF-"):
		return ReadPDF(data)
	case len(data) >= 2 && string(data[:2]) == "PK":
		return ReadDOCX(data)
	case len(data) >= 4 && string(data[:4]) == "\xD0\xCF\x11\xE0":
		return nil, ErrLegacy
	case strings.HasSuffix(lower, ".docx"):
		return nil, ooxml.ErrNotZip
	case strings.HasSuffix(lower, ".pdf"):
		return nil, ErrNotPDF
	}
	if len(data) > MaxText {
		return nil, fmt.Errorf("the file is %s; the limit for text is %s", ooxml.Mib(int64(len(data))), ooxml.Mib(MaxText))
	}
	if !utf8.Valid(data) {
		return nil, ErrNoText
	}
	return ReadText(string(data), lower)
}

// reHTMLStart tells a pasted piece of HTML from Markdown: it starts with a tag
// that Markdown users rarely begin a document with.
var reHTMLStart = regexp.MustCompile(`^<(h[1-6]|p|div|ul|ol|table|section|article|body|head|pre|blockquote|span|a|b|i|em|strong)[ \t\n>/]`)

// ReadText reads Markdown, HTML or plain text. The name, in lower case,
// decides which; without a telling name the text is looked at.
func ReadText(text, lowerName string) (*Document, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	if strings.TrimSpace(text) == "" {
		return nil, ErrEmpty
	}
	switch {
	case strings.HasSuffix(lowerName, ".html") || strings.HasSuffix(lowerName, ".htm") || strings.HasSuffix(lowerName, ".xhtml"):
		return ParseHTML(text)
	case strings.HasSuffix(lowerName, ".txt"):
		return ParsePlain(text)
	case strings.HasSuffix(lowerName, ".md") || strings.HasSuffix(lowerName, ".markdown"):
		return ParseMarkdown(text)
	}
	trimmed := strings.ToLower(strings.TrimSpace(text))
	if strings.HasPrefix(trimmed, "<!doctype html") || strings.HasPrefix(trimmed, "<html") ||
		(reHTMLStart.MatchString(trimmed) && strings.Contains(trimmed, "</")) {
		return ParseHTML(text)
	}
	return ParseMarkdown(text)
}

// ParsePlain reads plain text: one paragraph for each run of lines, with the
// line breaks inside it kept.
func ParsePlain(text string) (*Document, error) {
	doc := &Document{}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	var lines []string
	flush := func() {
		if len(lines) > 0 {
			doc.Blocks = append(doc.Blocks, Block{Kind: Paragraph, Inlines: []Inline{{Text: strings.Join(lines, "\n")}}})
			lines = nil
		}
	}
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		lines = append(lines, strings.TrimRight(line, " \t"))
		if len(doc.Blocks)+1 > MaxBlocks {
			return nil, tooLarge("blocks", MaxBlocks)
		}
	}
	flush()
	if len(doc.Blocks) == 0 {
		return nil, ErrEmpty
	}
	return doc, nil
}

// Output formats.
const (
	FormatPDF  = "pdf"
	FormatDOCX = "docx"
	FormatMD   = "md"
	FormatHTML = "html"
	FormatTXT  = "txt"
)

// Options are the settings of a conversion.
type Options struct {
	// PageSize is "a4" or "letter", for PDF and Word.
	PageSize string
	// Store leaves the output uncompressed, which makes it the same bytes in
	// every implementation.
	Store bool
}

// Output is a converted file, and what the conversion could not carry over.
type Output struct {
	Data  []byte
	Notes []string
}

// Convert writes a document in one of the output formats.
func Convert(doc *Document, format string, opt Options) (*Output, error) {
	if doc.NoText {
		return nil, ErrScanned
	}
	if len(doc.Blocks) == 0 {
		return nil, ErrEmpty
	}
	if opt.PageSize != "letter" {
		opt.PageSize = "a4"
	}
	switch format {
	case FormatPDF:
		data, notes, err := writePDF(doc, opt)
		return &Output{data, notes}, err
	case FormatDOCX:
		data, err := writeDOCX(doc, opt)
		return &Output{Data: data}, err
	case FormatMD:
		return &Output{Data: []byte(WriteMarkdown(doc))}, nil
	case FormatHTML:
		return &Output{Data: []byte(WriteHTML(doc))}, nil
	case FormatTXT:
		return &Output{Data: []byte(WriteText(doc))}, nil
	}
	return nil, fmt.Errorf("unknown format %q", format)
}
