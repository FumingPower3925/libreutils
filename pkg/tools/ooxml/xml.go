package ooxml

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Kind is the kind of a Token.
type Kind uint8

// The kinds of token.
const (
	Start Kind = iota + 1
	End
	Text
)

// Attr is an attribute. The name has no namespace prefix.
type Attr struct{ Name, Value string }

// Token is one piece of an XML document: an element opening, an element
// closing, or text. An element written as <a/> gives a Start and an End.
type Token struct {
	Kind  Kind
	Name  string // without a namespace prefix
	Attrs []Attr
	Text  string
}

// Attr returns the value of an attribute, or "".
func (t Token) Attr(name string) string {
	for _, a := range t.Attrs {
		if a.Name == name {
			return a.Value
		}
	}
	return ""
}

// HasAttr reports whether the attribute is there.
func (t Token) HasAttr(name string) bool {
	for _, a := range t.Attrs {
		if a.Name == name {
			return true
		}
	}
	return false
}

// ErrDoctype is what a document that declares a DOCTYPE or an entity gets:
// office documents never need one, and refusing it closes every way of
// expanding entities or reaching for an external file.
var ErrDoctype = errors.New("the XML declares a DOCTYPE or an entity, which is refused")

// Scanner reads XML as a stream of tokens. It knows the five predefined
// entities and character references, and nothing else: no DOCTYPE, no
// entity declaration, no external file.
type Scanner struct {
	s        string
	pos      int
	maxDepth int
	stack    []string
	pending  string
	hasEnd   bool
	rootDone bool
}

// NewScanner starts reading a document. Elements nested deeper than
// maxDepth are an error.
func NewScanner(data []byte, maxDepth int) *Scanner {
	s := strings.ToValidUTF8(string(data), "\uFFFD")
	s = strings.TrimPrefix(s, "\ufeff")
	return &Scanner{s: s, maxDepth: maxDepth}
}

func local(name string) string {
	if _, after, ok := strings.CutLast(name, ":"); ok {
		return after
	}
	return name
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

var errMalformed = errors.New("the XML is not well formed")

// Next returns the next token. At the end of the document it returns false.
func (sc *Scanner) Next() (Token, bool, error) {
	for {
		if sc.hasEnd {
			sc.hasEnd = false
			return Token{Kind: End, Name: local(sc.pending)}, true, nil
		}
		if sc.pos >= len(sc.s) {
			if len(sc.stack) > 0 {
				return Token{}, false, fmt.Errorf("%w: the document ends inside <%s>", errMalformed, sc.stack[len(sc.stack)-1])
			}
			return Token{}, false, nil
		}
		if sc.s[sc.pos] != '<' {
			end := strings.IndexByte(sc.s[sc.pos:], '<')
			if end < 0 {
				end = len(sc.s) - sc.pos
			}
			raw := sc.s[sc.pos : sc.pos+end]
			sc.pos += end
			if len(sc.stack) == 0 {
				if strings.TrimLeft(raw, " \t\r\n") != "" {
					return Token{}, false, fmt.Errorf("%w: text outside the root element", errMalformed)
				}
				continue
			}
			text, err := unescape(raw)
			if err != nil {
				return Token{}, false, err
			}
			return Token{Kind: Text, Text: text}, true, nil
		}
		rest := sc.s[sc.pos:]
		switch {
		case strings.HasPrefix(rest, "<!--"):
			end := strings.Index(rest[4:], "-->")
			if end < 0 {
				return Token{}, false, fmt.Errorf("%w: a comment is never closed", errMalformed)
			}
			sc.pos += 4 + end + 3
		case strings.HasPrefix(rest, "<![CDATA["):
			end := strings.Index(rest[9:], "]]>")
			if end < 0 || len(sc.stack) == 0 {
				return Token{}, false, fmt.Errorf("%w: a CDATA section is misplaced or never closed", errMalformed)
			}
			text := rest[9 : 9+end]
			sc.pos += 9 + end + 3
			return Token{Kind: Text, Text: text}, true, nil
		case strings.HasPrefix(rest, "<!"):
			return Token{}, false, ErrDoctype
		case strings.HasPrefix(rest, "<?"):
			end := strings.Index(rest, "?>")
			if end < 0 {
				return Token{}, false, fmt.Errorf("%w: a processing instruction is never closed", errMalformed)
			}
			sc.pos += end + 2
		case strings.HasPrefix(rest, "</"):
			end := strings.IndexByte(rest, '>')
			if end < 0 {
				return Token{}, false, fmt.Errorf("%w: an end tag is never closed", errMalformed)
			}
			name := strings.TrimRight(rest[2:end], " \t\r\n")
			if len(sc.stack) == 0 || sc.stack[len(sc.stack)-1] != name {
				return Token{}, false, fmt.Errorf("%w: </%s> closes nothing that is open", errMalformed, name)
			}
			sc.stack = sc.stack[:len(sc.stack)-1]
			sc.rootDone = sc.rootDone || len(sc.stack) == 0
			sc.pos += end + 1
			return Token{Kind: End, Name: local(name)}, true, nil
		default:
			return sc.startTag()
		}
	}
}

func (sc *Scanner) startTag() (Token, bool, error) {
	rest := sc.s[sc.pos:]
	i := 1
	for i < len(rest) && !isSpace(rest[i]) && rest[i] != '/' && rest[i] != '>' {
		i++
	}
	name := rest[1:i]
	if name == "" {
		return Token{}, false, fmt.Errorf("%w: an element has no name", errMalformed)
	}
	tok := Token{Kind: Start, Name: local(name)}
	for {
		for i < len(rest) && isSpace(rest[i]) {
			i++
		}
		if i >= len(rest) {
			return Token{}, false, fmt.Errorf("%w: the tag <%s is never closed", errMalformed, name)
		}
		if rest[i] == '>' || rest[i] == '/' {
			break
		}
		j := i
		for j < len(rest) && !isSpace(rest[j]) && rest[j] != '=' && rest[j] != '>' && rest[j] != '/' {
			j++
		}
		attr := rest[i:j]
		for j < len(rest) && isSpace(rest[j]) {
			j++
		}
		if attr == "" || j >= len(rest) || rest[j] != '=' {
			return Token{}, false, fmt.Errorf("%w: an attribute of <%s> has no value", errMalformed, name)
		}
		j++
		for j < len(rest) && isSpace(rest[j]) {
			j++
		}
		if j >= len(rest) || (rest[j] != '"' && rest[j] != '\'') {
			return Token{}, false, fmt.Errorf("%w: the value of an attribute of <%s> is not quoted", errMalformed, name)
		}
		quote := rest[j]
		end := strings.IndexByte(rest[j+1:], quote)
		if end < 0 {
			return Token{}, false, fmt.Errorf("%w: the value of an attribute of <%s> is never closed", errMalformed, name)
		}
		value, err := unescape(rest[j+1 : j+1+end])
		if err != nil {
			return Token{}, false, err
		}
		tok.Attrs = append(tok.Attrs, Attr{local(attr), value})
		i = j + 1 + end + 1
	}
	selfClosing := false
	if rest[i] == '/' {
		if i+1 >= len(rest) || rest[i+1] != '>' {
			return Token{}, false, fmt.Errorf("%w: the tag <%s ends badly", errMalformed, name)
		}
		selfClosing = true
		i++
	}
	sc.pos += i + 1
	if len(sc.stack) == 0 && sc.rootDone {
		return Token{}, false, fmt.Errorf("%w: more than one root element", errMalformed)
	}
	if len(sc.stack)+1 > sc.maxDepth {
		return Token{}, false, fmt.Errorf("the XML is nested more than %d levels deep", sc.maxDepth)
	}
	if selfClosing {
		sc.pending, sc.hasEnd = name, true
		if len(sc.stack) == 0 {
			sc.rootDone = true
		}
	} else {
		sc.stack = append(sc.stack, name)
	}
	return tok, true, nil
}

// unescape resolves the predefined entities and character references.
func unescape(s string) (string, error) {
	if !strings.Contains(s, "&") {
		return s, nil
	}
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '&')
		if i < 0 {
			b.WriteString(s)
			return b.String(), nil
		}
		b.WriteString(s[:i])
		s = s[i:]
		end := strings.IndexByte(s, ';')
		if end < 0 || end > 12 {
			return "", fmt.Errorf("%w: an & is not an entity", errMalformed)
		}
		ref := s[1:end]
		s = s[end+1:]
		switch ref {
		case "amp":
			b.WriteByte('&')
		case "lt":
			b.WriteByte('<')
		case "gt":
			b.WriteByte('>')
		case "quot":
			b.WriteByte('"')
		case "apos":
			b.WriteByte('\'')
		default:
			if len(ref) < 2 || ref[0] != '#' {
				return "", fmt.Errorf("%w: &%s; is not a known entity", errMalformed, ref)
			}
			base, digits := 10, ref[1:]
			if digits[0] == 'x' {
				base, digits = 16, digits[1:]
			}
			n, err := strconv.ParseUint(digits, base, 32)
			if err != nil || digits == "" || digits[0] == '+' {
				return "", fmt.Errorf("%w: &%s; is not a character", errMalformed, ref)
			}
			r := rune(n)
			if n == 0 || !utf8.ValidRune(r) {
				r = '\uFFFD'
			}
			b.WriteRune(r)
		}
	}
}

// Node is an element of a tree. Text is a Node with no name.
type Node struct {
	Name     string
	Attrs    []Attr
	Children []*Node
	Text     string
}

// Attr returns the value of an attribute, or "".
func (n *Node) Attr(name string) string {
	if n == nil {
		return ""
	}
	for _, a := range n.Attrs {
		if a.Name == name {
			return a.Value
		}
	}
	return ""
}

// Child returns the first child element of that name, or nil.
func (n *Node) Child(name string) *Node {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Elements returns the child elements, or the ones of that name.
func (n *Node) Elements(name string) []*Node {
	if n == nil {
		return nil
	}
	var out []*Node
	for _, c := range n.Children {
		if c.Name != "" && (name == "" || c.Name == name) {
			out = append(out, c)
		}
	}
	return out
}

// ParseTree reads a whole document into a tree of at most maxNodes nodes.
func ParseTree(data []byte, maxDepth, maxNodes int) (*Node, error) {
	sc := NewScanner(data, maxDepth)
	root := &Node{Name: "#document"}
	stack := []*Node{root}
	nodes := 0
	for {
		tok, ok, err := sc.Next()
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		if nodes++; nodes > maxNodes {
			return nil, fmt.Errorf("the XML has more than %d nodes", maxNodes)
		}
		top := stack[len(stack)-1]
		switch tok.Kind {
		case Start:
			n := &Node{Name: tok.Name, Attrs: tok.Attrs}
			top.Children = append(top.Children, n)
			stack = append(stack, n)
		case End:
			stack = stack[:len(stack)-1]
		case Text:
			top.Children = append(top.Children, &Node{Text: tok.Text})
		}
	}
	if len(root.Children) == 0 {
		return nil, fmt.Errorf("%w: the document is empty", errMalformed)
	}
	return root.Children[0], nil
}

// Escape writes text for an XML text node or a double-quoted attribute.
// Characters that XML 1.0 cannot carry are dropped.
func Escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\t' || r == '\n' || r == '\r' || (r >= 0x20 && r != 0xFFFE && r != 0xFFFF):
			b.WriteRune(r)
		}
	}
	return b.String()
}
