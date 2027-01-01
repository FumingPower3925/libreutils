package docconv

import (
	"encoding/base64"
	"strconv"
	"strings"
	"unicode/utf8"
)

// --- Markdown ----------------------------------------------------------------------

const mdSpecial = "\\`*_[]<>|~"

func escapeMD(s string) string {
	var b strings.Builder
	for i, r := range s {
		switch {
		case r < 128 && strings.ContainsRune(mdSpecial, r):
			b.WriteByte('\\')
		case r == '&' && reEntity.MatchString(s[i:]):
			b.WriteString("&amp;")
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// mdInline writes runs of text as Markdown.
func mdInline(inlines []Inline, inTable bool) string {
	var b strings.Builder
	for _, in := range inlines {
		text := in.Text
		if text == "" {
			continue
		}
		if in.Code {
			n := 1
			for strings.Contains(text, strings.Repeat("`", n)) {
				n++
			}
			fence := strings.Repeat("`", n)
			inner := strings.ReplaceAll(text, "\n", " ")
			if strings.HasPrefix(inner, "`") || strings.HasSuffix(inner, "`") || strings.HasPrefix(inner, " ") && strings.HasSuffix(inner, " ") {
				inner = " " + inner + " "
			}
			text = fence + inner + fence
			if in.Bold {
				text = "**" + text + "**"
			}
			if in.Italic {
				text = "*" + text + "*"
			}
			if link := safeLink(in.Link); link != "" {
				text = "[" + text + "](" + mdURL(link) + ")"
			}
			b.WriteString(text)
			continue
		}
		// White space stays outside the marks.
		trimmed := strings.TrimLeft(text, " ")
		lead := text[:len(text)-len(trimmed)]
		core := strings.TrimRight(trimmed, " ")
		trail := trimmed[len(core):]
		if core == "" {
			b.WriteString(text)
			continue
		}
		parts := strings.Split(core, "\n")
		for i, p := range parts {
			parts[i] = escapeMD(p)
		}
		if inTable {
			core = strings.Join(parts, "<br>")
		} else {
			core = strings.Join(parts, "\\\n")
		}
		switch {
		case in.Bold && in.Italic:
			core = "***" + core + "***"
		case in.Bold:
			core = "**" + core + "**"
		case in.Italic:
			core = "*" + core + "*"
		}
		if in.Underline && safeLink(in.Link) == "" {
			core = "<u>" + core + "</u>"
		}
		if link := safeLink(in.Link); link != "" {
			core = "[" + core + "](" + mdURL(link) + ")"
		}
		b.WriteString(lead + core + trail)
	}
	return b.String()
}

func mdURL(u string) string {
	return strings.NewReplacer("(", "%28", ")", "%29", "[", "%5B", "]", "%5D").Replace(u)
}

// lineStart escapes what would make a paragraph something else.
func mdLineStart(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		t := strings.TrimLeft(l, " ")
		switch {
		case strings.HasPrefix(t, "#"), strings.HasPrefix(t, "+ "), strings.HasPrefix(t, "- "), t == "-", t == "+", strings.HasPrefix(t, "=="), strings.HasPrefix(t, "---"), strings.HasPrefix(t, "~~~"):
			lines[i] = "\\" + t
		default:
			d := 0
			for d < len(t) && t[d] >= '0' && t[d] <= '9' {
				d++
			}
			if d > 0 && d < len(t) && (t[d] == '.' || t[d] == ')') {
				lines[i] = t[:d] + "\\" + t[d:]
			}
		}
	}
	return strings.Join(lines, "\n")
}

func indentLines(s, first, rest string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		p := rest
		if i == 0 {
			p = first
		}
		if l == "" && strings.TrimSpace(p) == "" {
			lines[i] = ""
		} else {
			lines[i] = p + l
		}
	}
	return strings.Join(lines, "\n")
}

func mdBlocks(blocks []Block) string {
	var parts []string
	for _, b := range blocks {
		if s := mdBlock(b); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n\n")
}

func dataURI(img *Image) string {
	return "data:" + img.Mime + ";base64," + base64.StdEncoding.EncodeToString(img.Data)
}

func mdBlock(b Block) string {
	switch b.Kind {
	case Heading:
		level := min(max(b.Level, 1), 6)
		return strings.Repeat("#", level) + " " + strings.ReplaceAll(mdInline(b.Inlines, false), "\\\n", " ")
	case Paragraph:
		return mdLineStart(mdInline(b.Inlines, false))
	case Code:
		n := 3
		for strings.Contains(b.Text, strings.Repeat("`", n)) {
			n++
		}
		fence := strings.Repeat("`", n)
		return fence + cleanLang(b.Lang) + "\n" + b.Text + "\n" + fence
	case Quote:
		inner := mdBlocks(b.Blocks)
		if inner == "" {
			return ""
		}
		return indentLines(inner, "> ", "> ")
	case Bullets, Numbered:
		var items []string
		loose := false
		for i, item := range b.Items {
			var sb strings.Builder
			for j, blk := range item {
				s := mdBlock(blk)
				if j > 0 {
					if blk.Kind == Bullets || blk.Kind == Numbered {
						sb.WriteString("\n")
					} else {
						sb.WriteString("\n\n")
						loose = true
					}
				}
				sb.WriteString(s)
			}
			marker := "- "
			if b.Kind == Numbered {
				start := b.Start
				if start == 0 {
					start = 1
				}
				marker = strconv.Itoa(start+i) + ". "
			}
			text := sb.String()
			if text == "" {
				items = append(items, strings.TrimRight(marker, " "))
				continue
			}
			items = append(items, indentLines(text, marker, strings.Repeat(" ", len(marker))))
		}
		sep := "\n"
		if loose {
			sep = "\n\n"
		}
		return strings.Join(items, sep)
	case Table:
		if len(b.Rows) == 0 {
			return ""
		}
		n := 0
		for _, r := range b.Rows {
			n = max(n, len(r))
		}
		row := func(r [][]Inline) string {
			cells := make([]string, n)
			for i := range cells {
				if i < len(r) {
					cells[i] = mdInline(r[i], true)
				}
			}
			return "| " + strings.Join(cells, " | ") + " |"
		}
		var lines []string
		rows := b.Rows
		if b.Header {
			lines = append(lines, row(rows[0]))
			rows = rows[1:]
		} else {
			lines = append(lines, row(nil))
		}
		sep := make([]string, n)
		for i := range sep {
			sep[i] = "---"
		}
		lines = append(lines, "| "+strings.Join(sep, " | ")+" |")
		for _, r := range rows {
			lines = append(lines, row(r))
		}
		return strings.Join(lines, "\n")
	case Rule:
		return "---"
	case Picture:
		if b.Image == nil {
			return ""
		}
		return "![" + strings.NewReplacer("[", "", "]", "", "\n", " ").Replace(b.Image.Alt) + "](" + dataURI(b.Image) + ")"
	}
	return ""
}

// WriteMarkdown writes a document as Markdown.
func WriteMarkdown(doc *Document) string { return mdBlocks(doc.Blocks) + "\n" }

// --- HTML --------------------------------------------------------------------------

const htmlCSS = `:root{color-scheme:light dark}
body{font:16px/1.6 system-ui,sans-serif;max-width:46rem;margin:2rem auto;padding:0 1rem}
pre{background:rgba(127,127,127,.15);padding:.75rem 1rem;overflow:auto;border-radius:6px}
code{font-family:ui-monospace,monospace}
blockquote{margin:1rem 0;padding:.1rem 1rem;border-left:4px solid rgba(127,127,127,.5)}
table{border-collapse:collapse;max-width:100%}
th,td{border:1px solid rgba(127,127,127,.5);padding:.35rem .6rem;text-align:left;vertical-align:top}
th{background:rgba(127,127,127,.15)}
img{max-width:100%;height:auto}
hr{border:0;border-top:1px solid rgba(127,127,127,.5)}`

// escapeHTML escapes text for an element or an attribute.
func escapeHTML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;").Replace(s)
}

func htmlInline(inlines []Inline) string {
	var b strings.Builder
	for _, in := range inlines {
		if in.Text == "" {
			continue
		}
		s := strings.ReplaceAll(escapeHTML(in.Text), "\n", "<br>\n")
		if in.Code {
			s = "<code>" + s + "</code>"
		}
		if in.Bold {
			s = "<strong>" + s + "</strong>"
		}
		if in.Italic {
			s = "<em>" + s + "</em>"
		}
		if in.Underline {
			s = "<u>" + s + "</u>"
		}
		if l := safeLink(in.Link); l != "" {
			s = `<a href="` + escapeHTML(l) + `" rel="noopener noreferrer">` + s + "</a>"
		}
		b.WriteString(s)
	}
	return b.String()
}

func htmlBlocks(blocks []Block, indent string) string {
	var b strings.Builder
	for _, blk := range blocks {
		if s := htmlBlock(blk, indent); s != "" {
			b.WriteString(indent + s + "\n")
		}
	}
	return b.String()
}

func htmlBlock(b Block, indent string) string {
	switch b.Kind {
	case Heading:
		level := min(max(b.Level, 1), 6)
		tag := "h" + strconv.Itoa(level)
		return "<" + tag + ">" + htmlInline(b.Inlines) + "</" + tag + ">"
	case Paragraph:
		return "<p>" + htmlInline(b.Inlines) + "</p>"
	case Code:
		attr := ""
		if l := cleanLang(b.Lang); l != "" {
			attr = ` class="language-` + l + `"`
		}
		return "<pre><code" + attr + ">" + escapeHTML(b.Text) + "</code></pre>"
	case Quote:
		return "<blockquote>\n" + htmlBlocks(b.Blocks, indent+"  ") + indent + "</blockquote>"
	case Bullets, Numbered:
		tag, attr := "ul", ""
		if b.Kind == Numbered {
			tag = "ol"
			if b.Start > 1 {
				attr = ` start="` + strconv.Itoa(b.Start) + `"`
			}
		}
		var s strings.Builder
		s.WriteString("<" + tag + attr + ">\n")
		for _, item := range b.Items {
			if len(item) == 1 && item[0].Kind == Paragraph {
				s.WriteString(indent + "  <li>" + htmlInline(item[0].Inlines) + "</li>\n")
				continue
			}
			s.WriteString(indent + "  <li>\n" + htmlBlocks(item, indent+"    ") + indent + "  </li>\n")
		}
		s.WriteString(indent + "</" + tag + ">")
		return s.String()
	case Table:
		if len(b.Rows) == 0 {
			return ""
		}
		var s strings.Builder
		s.WriteString("<table>\n")
		for i, r := range b.Rows {
			cell := "td"
			if b.Header && i == 0 {
				cell = "th"
				s.WriteString(indent + "  <thead>\n")
			} else if i == 0 || b.Header && i == 1 {
				s.WriteString(indent + "  <tbody>\n")
			}
			s.WriteString(indent + "    <tr>")
			for _, c := range r {
				s.WriteString("<" + cell + ">" + htmlInline(c) + "</" + cell + ">")
			}
			s.WriteString("</tr>\n")
			if b.Header && i == 0 {
				s.WriteString(indent + "  </thead>\n")
			}
		}
		if len(b.Rows) > 1 || !b.Header {
			s.WriteString(indent + "  </tbody>\n")
		}
		s.WriteString(indent + "</table>")
		return s.String()
	case Rule:
		return "<hr>"
	case Picture:
		if b.Image == nil {
			return ""
		}
		return `<img src="` + dataURI(b.Image) + `" alt="` + escapeHTML(b.Image.Alt) + `" width="` + strconv.Itoa(b.Image.Width) + `" height="` + strconv.Itoa(b.Image.Height) + `">`
	}
	return ""
}

// WriteHTML writes a document as a complete, self-contained HTML page with no
// script and no attribute that styles an element.
func WriteHTML(doc *Document) string {
	title := doc.Title
	if title == "" {
		for _, b := range doc.Blocks {
			if b.Kind == Heading {
				title = plain(b.Inlines)
				break
			}
		}
	}
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	if doc.Author != "" {
		b.WriteString(`<meta name="author" content="` + escapeHTML(doc.Author) + "\">\n")
	}
	b.WriteString("<title>" + escapeHTML(title) + "</title>\n<style>\n" + htmlCSS + "\n</style>\n</head>\n<body>\n")
	b.WriteString(htmlBlocks(doc.Blocks, ""))
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

// --- Plain text --------------------------------------------------------------------

func textInline(inlines []Inline) string {
	var b strings.Builder
	for _, in := range inlines {
		b.WriteString(in.Text)
		if l := safeLink(in.Link); l != "" && strings.TrimSpace(in.Text) != l && "mailto:"+strings.TrimSpace(in.Text) != l {
			b.WriteString(" (" + l + ")")
		}
	}
	return b.String()
}

func textBlocks(blocks []Block) string {
	var parts []string
	for _, b := range blocks {
		if s := textBlock(b); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n\n")
}

func textBlock(b Block) string {
	switch b.Kind {
	case Heading:
		t := strings.ReplaceAll(textInline(b.Inlines), "\n", " ")
		switch b.Level {
		case 1:
			return t + "\n" + strings.Repeat("=", utf8.RuneCountInString(t))
		case 2:
			return t + "\n" + strings.Repeat("-", utf8.RuneCountInString(t))
		}
		return t
	case Paragraph:
		return textInline(b.Inlines)
	case Code:
		return indentLines(b.Text, "    ", "    ")
	case Quote:
		return indentLines(textBlocks(b.Blocks), "> ", "> ")
	case Bullets, Numbered:
		var items []string
		for i, item := range b.Items {
			marker := "- "
			if b.Kind == Numbered {
				start := b.Start
				if start == 0 {
					start = 1
				}
				marker = strconv.Itoa(start+i) + ". "
			}
			var sb strings.Builder
			for j, blk := range item {
				if j > 0 {
					sb.WriteString("\n")
				}
				sb.WriteString(textBlock(blk))
			}
			items = append(items, indentLines(sb.String(), marker, strings.Repeat(" ", len(marker))))
		}
		return strings.Join(items, "\n")
	case Table:
		n := 0
		for _, r := range b.Rows {
			n = max(n, len(r))
		}
		cells := make([][]string, len(b.Rows))
		widths := make([]int, n)
		for i, r := range b.Rows {
			cells[i] = make([]string, n)
			for j := 0; j < n; j++ {
				if j < len(r) {
					cells[i][j] = strings.ReplaceAll(textInline(r[j]), "\n", " ")
				}
				widths[j] = max(widths[j], utf8.RuneCountInString(cells[i][j]))
			}
		}
		var lines []string
		for i, r := range cells {
			parts := make([]string, n)
			for j, c := range r {
				parts[j] = c + strings.Repeat(" ", widths[j]-utf8.RuneCountInString(c))
			}
			lines = append(lines, strings.TrimRight(strings.Join(parts, " | "), " "))
			if i == 0 && b.Header {
				seps := make([]string, n)
				for j := range seps {
					seps[j] = strings.Repeat("-", max(widths[j], 1))
				}
				lines = append(lines, strings.Join(seps, "-+-"))
			}
		}
		return strings.Join(lines, "\n")
	case Rule:
		return "----------"
	case Picture:
		if b.Image != nil && b.Image.Alt != "" {
			return "[image: " + b.Image.Alt + "]"
		}
		return "[image]"
	}
	return ""
}

// WriteText writes a document as plain text.
func WriteText(doc *Document) string { return textBlocks(doc.Blocks) + "\n" }
