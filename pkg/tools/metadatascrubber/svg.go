package metadatascrubber

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

func isSVG(data []byte) bool {
	head := bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	head = bytes.TrimSpace(head)
	if len(head) < 4 || head[0] != '<' {
		return false
	}
	// Limit sniff window to the first 4 KiB.
	window := head[:min(len(head), 4096)]
	lower := bytes.ToLower(window)
	if bytes.HasPrefix(lower, []byte("<svg")) && (len(lower) == 4 || isSVGTagBoundary(lower[4])) {
		return true
	}
	if bytes.HasPrefix(lower, []byte("<?xml")) || bytes.HasPrefix(lower, []byte("<!doctype svg")) || bytes.HasPrefix(lower, []byte("<!--")) {
		idx := bytes.Index(lower, []byte("<svg"))
		if idx >= 0 && (idx+4 == len(lower) || isSVGTagBoundary(lower[idx+4])) {
			return true
		}
	}
	return false
}

func isSVGTagBoundary(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '>' || c == '/'
}

// svgStripAttr reports whether an attribute on an SVG element leaks editor,
// version, or local filesystem paths without affecting visual rendering.
func svgStripAttr(name xml.Name) (category, label string, strip bool) {
	space := strings.ToLower(name.Space)
	local := strings.ToLower(name.Local)
	full := local
	if space != "" {
		full = space + ":" + local
	}
	switch {
	case space == "sodipodi":
		if local == "docname" {
			return "Document", full, true
		}
		return "Software", full, true
	case space == "inkscape":
		switch local {
		case "version", "export-filename", "export-xdpi", "export-ydpi", "output_extension", "persp3d-origin", "document-units":
			return "Software", full, true
		}
	case space == "sketch" || space == "figma" || space == "adobe" || space == "illustrator" || space == "ns_ai":
		return "Software", full, true
	case space == "serif" && local == "id":
		return "Software", full, true
	}
	return "", "", false
}

func svgStripElement(name xml.Name) string {
	space := strings.ToLower(name.Space)
	local := strings.ToLower(name.Local)
	if local == "metadata" {
		return "metadata"
	}
	if space == "sodipodi" || space == "inkscape" || space == "rdf" || space == "cc" || space == "dc" {
		return "editor"
	}
	if space == "" && (local == "title" || local == "desc") {
		return local
	}
	return ""
}

func scrubSVG(data []byte, rep *Report) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false

	var out bytes.Buffer
	out.Grow(len(data))

	var skipKind string
	skipDepth := 0
	skipStartOffset := 0
	var skipText strings.Builder
	var skipElemName string
	sawSVG := false

	const maxTokens = 500_000
	for range maxTokens {
		tokStart := int(dec.InputOffset())
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: invalid SVG XML: %w", ErrMalformedFile, err)
		}
		tokEnd := int(dec.InputOffset())
		if tokStart < 0 || tokEnd < tokStart || tokEnd > len(data) {
			return nil, fmt.Errorf("%w: invalid SVG XML offset", ErrMalformedFile)
		}
		rawTok := data[tokStart:tokEnd]

		if skipKind != "" {
			switch t := tok.(type) {
			case xml.StartElement:
				skipDepth++
			case xml.CharData:
				if skipKind == "title" || skipKind == "desc" {
					skipText.Write(t)
				}
			case xml.EndElement:
				skipDepth--
				if skipDepth == 0 {
					switch skipKind {
					case "metadata":
						rep.removed("SVG <metadata>")
						extractXMP(data[skipStartOffset:tokEnd], rep)
					case "title":
						rep.removed("SVG <title>")
						if v := strings.TrimSpace(skipText.String()); v != "" {
							rep.addEntry("Document", "SVG <title>", v)
						}
					case "desc":
						rep.removed("SVG <desc>")
						if v := strings.TrimSpace(skipText.String()); v != "" {
							rep.addEntry("Comment", "SVG <desc>", v)
						}
					case "editor":
						rep.removed("SVG <%s>", skipElemName)
						rep.addEntry("Software", "SVG <"+skipElemName+">", formatByteSummary("Editor metadata element", tokEnd-skipStartOffset))
					}
					skipKind = ""
					skipText.Reset()
				}
			}
			continue
		}

		switch t := tok.(type) {
		case xml.Comment:
			rep.removed("XML Comment")
			if v := strings.TrimSpace(string(t)); v != "" {
				rep.addEntry("Comment", "XML Comment", v)
			}
		case xml.StartElement:
			if strings.EqualFold(t.Name.Local, "svg") {
				sawSVG = true
			}
			if kind := svgStripElement(t.Name); kind != "" {
				skipKind = kind
				skipDepth = 1
				skipStartOffset = tokStart
				skipText.Reset()
				skipElemName = rawXMLName(t.Name)
				continue
			}
			// Check if any attribute should be stripped.
			stripped := false
			var keptAttrs []xml.Attr
			for _, attr := range t.Attr {
				if cat, label, drop := svgStripAttr(attr.Name); drop {
					stripped = true
					rep.removed("SVG attribute %s", label)
					rep.addEntry(cat, label, attr.Value)
				} else {
					keptAttrs = append(keptAttrs, attr)
				}
			}
			if !stripped {
				out.Write(rawTok)
			} else {
				// Preserve self-closing vs regular opening tag syntax.
				trimmedRaw := bytes.TrimSpace(rawTok)
				selfClosing := bytes.HasSuffix(trimmedRaw, []byte("/>"))
				// Preserve leading whitespace before '<'.
				if lt := bytes.IndexByte(rawTok, '<'); lt > 0 {
					out.Write(rawTok[:lt])
				}
				writeXMLStartTag(&out, t.Name, keptAttrs, selfClosing)
			}
		default:
			out.Write(rawTok)
		}
	}

	if !sawSVG {
		return nil, fmt.Errorf("%w: XML document does not contain an <svg> element", ErrMalformedFile)
	}
	if skipKind != "" {
		return nil, fmt.Errorf("%w: unclosed <%s> element in SVG", ErrMalformedFile, skipElemName)
	}

	res := out.Bytes()
	// Verify output is well-formed XML containing <svg>.
	if !verifySVGWellFormed(res) {
		return nil, errVerification
	}
	rep.MetadataBytesCleared = max(len(data)-len(res), 0)
	return res, nil
}

func rawXMLName(n xml.Name) string {
	if n.Space != "" {
		return n.Space + ":" + n.Local
	}
	return n.Local
}

func writeXMLStartTag(out *bytes.Buffer, name xml.Name, attrs []xml.Attr, selfClosing bool) {
	out.WriteByte('<')
	out.WriteString(rawXMLName(name))
	for _, attr := range attrs {
		out.WriteByte(' ')
		out.WriteString(rawXMLName(attr.Name))
		out.WriteString(`="`)
		_ = xml.EscapeText(out, []byte(attr.Value))
		out.WriteByte('"')
	}
	if selfClosing {
		out.WriteString("/>")
	} else {
		out.WriteByte('>')
	}
}

func verifySVGWellFormed(data []byte) bool {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	sawSVG := false
	for {
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			return sawSVG
		}
		if err != nil {
			return false
		}
		if se, ok := tok.(xml.StartElement); ok && strings.EqualFold(se.Name.Local, "svg") {
			sawSVG = true
		}
	}
}
