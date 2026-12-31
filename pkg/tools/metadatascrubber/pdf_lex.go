package metadatascrubber

import "bytes"

// This file holds a small PDF tokenizer and value parser. It understands just
// enough syntax to find where objects, dictionaries, strings and streams
// begin and end. It never interprets page content.

type pdfTokenKind uint8

const (
	pdfEOF pdfTokenKind = iota
	pdfInt
	pdfReal
	pdfName
	pdfString    // (literal) or <hex>
	pdfDictOpen  // <<
	pdfDictClose // >>
	pdfArrayOpen
	pdfArrayClose
	pdfKeyword // obj, endobj, stream, R, true, null, …
	pdfInvalid // an unterminated string or a stray delimiter
)

type pdfToken struct {
	kind       pdfTokenKind
	start, end int
	num        int64 // value of a pdfInt
}

func isPDFSpace(c byte) bool {
	return c == 0x00 || c == '\t' || c == '\n' || c == '\f' || c == '\r' || c == ' '
}

func isPDFDelimiter(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func isPDFRegular(c byte) bool {
	return !isPDFSpace(c) && !isPDFDelimiter(c)
}

// skipPDFRegular returns the end of the run of regular characters at pos.
func skipPDFRegular(data []byte, pos int) int {
	for pos < len(data) && isPDFRegular(data[pos]) {
		pos++
	}
	return pos
}

// pdfLineEnd returns the offset of the end-of-line that ends the comment or
// line starting at pos.
func pdfLineEnd(data []byte, pos int) int {
	if i := bytes.IndexAny(data[pos:], "\r\n"); i >= 0 {
		return pos + i
	}
	return len(data)
}

// hasPDFKeyword reports whether the keyword word stands at pos as a whole
// token.
func hasPDFKeyword(data []byte, pos int, word string) bool {
	end := pos + len(word)
	return end <= len(data) && string(data[pos:end]) == word && (end == len(data) || !isPDFRegular(data[end]))
}

type pdfLexer struct {
	data []byte
	pos  int
}

// next returns the next token, skipping white space and comments.
func (lx *pdfLexer) next() pdfToken {
	data := lx.data
	for lx.pos < len(data) {
		if c := data[lx.pos]; isPDFSpace(c) {
			lx.pos++
		} else if c == '%' {
			lx.pos = pdfLineEnd(data, lx.pos)
		} else {
			break
		}
	}
	start := lx.pos
	if start >= len(data) {
		return pdfToken{kind: pdfEOF, start: start, end: start}
	}

	tok := pdfToken{start: start}
	switch c := data[start]; {
	case c == '/':
		tok.kind, tok.end = pdfName, skipPDFRegular(data, start+1)
	case c == '(':
		tok.kind, tok.end = lx.literalString(start)
	case c == '<' && start+1 < len(data) && data[start+1] == '<':
		tok.kind, tok.end = pdfDictOpen, start+2
	case c == '<':
		tok.kind, tok.end = lx.hexString(start)
	case c == '>' && start+1 < len(data) && data[start+1] == '>':
		tok.kind, tok.end = pdfDictClose, start+2
	case c == '[':
		tok.kind, tok.end = pdfArrayOpen, start+1
	case c == ']':
		tok.kind, tok.end = pdfArrayClose, start+1
	case isPDFDelimiter(c): // a lone ) > { or }
		tok.kind, tok.end = pdfInvalid, start+1
	default:
		tok.end = skipPDFRegular(data, start)
		tok.kind, tok.num = classifyPDFWord(data[start:tok.end])
	}
	lx.pos = tok.end
	return tok
}

// literalString scans a (…) string with nested parentheses and backslash
// escapes.
func (lx *pdfLexer) literalString(start int) (pdfTokenKind, int) {
	data := lx.data
	depth := 0
	for i := start; i < len(data); i++ {
		switch data[i] {
		case '\\':
			i++
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return pdfString, i + 1
			}
		}
	}
	return pdfInvalid, len(data)
}

// hexString scans a <…> string. Anything but hexadecimal digits and white
// space before the closing bracket makes it invalid, so that a stray "<"
// cannot swallow the rest of the file.
func (lx *pdfLexer) hexString(start int) (pdfTokenKind, int) {
	data := lx.data
	for i := start + 1; i < len(data); i++ {
		c := data[i]
		switch {
		case c == '>':
			return pdfString, i + 1
		case isPDFSpace(c), c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return pdfInvalid, i
		}
	}
	return pdfInvalid, len(data)
}

// classifyPDFWord tells integers and reals from keywords.
func classifyPDFWord(word []byte) (pdfTokenKind, int64) {
	digits := word
	negative := false
	if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
		negative = digits[0] == '-'
		digits = digits[1:]
	}
	if len(digits) == 0 {
		return pdfKeyword, 0
	}
	var n int64
	fraction := false
	for i, c := range digits {
		switch {
		case c >= '0' && c <= '9':
			if !fraction && i < 18 {
				n = n*10 + int64(c-'0')
			} else if !fraction {
				return pdfReal, 0 // too long to be a meaningful integer
			}
		case c == '.' && !fraction:
			fraction = true
		default:
			return pdfKeyword, 0
		}
	}
	if fraction {
		return pdfReal, 0
	}
	if negative {
		n = -n
	}
	return pdfInt, n
}

// pdfNameString decodes the #xx escapes of a name token and drops its slash.
func pdfNameString(token []byte) string {
	name := token[1:]
	if bytes.IndexByte(name, '#') < 0 {
		return string(name)
	}
	out := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		if name[i] == '#' && i+2 < len(name) {
			hi, ok1 := unhexByte(name[i+1])
			lo, ok2 := unhexByte(name[i+2])
			if ok1 && ok2 {
				out = append(out, hi<<4|lo)
				i += 2
				continue
			}
		}
		out = append(out, name[i])
	}
	return string(out)
}

func unhexByte(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

type pdfValueKind uint8

const (
	pdfValOther pdfValueKind = iota // real, boolean, null
	pdfValInt
	pdfValName
	pdfValString
	pdfValRef // "N G R"
	pdfValDict
	pdfValArray
)

type pdfValue struct {
	kind       pdfValueKind
	start, end int
	num, gen   int64 // an integer, or the numbers of a reference
}

// pdfEntry is one key/value pair of a dictionary.
type pdfEntry struct {
	key      string // decoded, without the slash
	keyStart int
	value    pdfValue
	top      bool // the entry belongs to the outermost dictionary parsed
}

// pdfMaxNesting bounds how deeply arrays and dictionaries may nest.
const pdfMaxNesting = 64

type pdfParser struct {
	lx pdfLexer
	// visit, if set, is called for every dictionary entry at any depth.
	visit func(pdfEntry)
}

// value parses one object value at the lexer position. ok is false, with the
// lexer position unspecified, when the syntax is not understood.
func (p *pdfParser) value(depth int) (v pdfValue, ok bool) {
	if depth > pdfMaxNesting {
		return v, false
	}
	tok := p.lx.next()
	v.start, v.end = tok.start, tok.end
	switch tok.kind {
	case pdfInt:
		v.kind, v.num = pdfValInt, tok.num
		// "N G R" is a reference to another object.
		save := p.lx.pos
		if gen := p.lx.next(); gen.kind == pdfInt && tok.num >= 0 && gen.num >= 0 {
			if r := p.lx.next(); r.kind == pdfKeyword && r.end-r.start == 1 && p.lx.data[r.start] == 'R' {
				return pdfValue{kind: pdfValRef, start: tok.start, end: r.end, num: tok.num, gen: gen.num}, true
			}
		}
		p.lx.pos = save
		return v, true
	case pdfReal:
		return v, true
	case pdfKeyword:
		switch string(p.lx.data[tok.start:tok.end]) {
		case "true", "false", "null":
			return v, true
		}
		return v, false
	case pdfName:
		v.kind = pdfValName
		return v, true
	case pdfString:
		v.kind = pdfValString
		return v, true
	case pdfArrayOpen:
		v.kind = pdfValArray
		for {
			save := p.lx.pos
			if next := p.lx.next(); next.kind == pdfArrayClose {
				v.end = next.end
				return v, true
			}
			p.lx.pos = save
			if _, ok := p.value(depth + 1); !ok {
				return v, false
			}
		}
	case pdfDictOpen:
		v.kind = pdfValDict
		for {
			key := p.lx.next()
			if key.kind == pdfDictClose {
				v.end = key.end
				return v, true
			}
			if key.kind != pdfName {
				return v, false
			}
			val, ok := p.value(depth + 1)
			if !ok {
				return v, false
			}
			if p.visit != nil {
				p.visit(pdfEntry{key: pdfNameString(p.lx.data[key.start:key.end]), keyStart: key.start, value: val, top: depth == 0})
			}
		}
	}
	return v, false
}
