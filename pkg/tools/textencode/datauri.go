package textencode

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
	"unicode/utf8"
)

// DecodedFile holds the result of decoding raw Base64, Base64URL or a Data URI
// into raw file bytes together with its detected MIME type and file extension.
type DecodedFile struct {
	Data       []byte
	MIMEType   string
	Extension  string
	MIMESource string // "data-uri" or "magic"
	IsDataURI  bool
}

var mimeExtensions = map[string]string{
	"image/png":                ".png",
	"image/jpeg":               ".jpg",
	"image/jpg":                ".jpg",
	"image/gif":                ".gif",
	"image/webp":               ".webp",
	"image/svg+xml":            ".svg",
	"image/avif":               ".avif",
	"image/bmp":                ".bmp",
	"image/x-icon":             ".ico",
	"image/vnd.microsoft.icon": ".ico",
	"image/tiff":               ".tiff",
	"application/pdf":          ".pdf",
	"application/zip":          ".zip",
	"application/gzip":         ".gz",
	"application/json":         ".json",
	"application/xml":          ".xml",
	"application/wasm":         ".wasm",
	"text/plain":               ".txt",
	"text/html":                ".html",
	"text/css":                 ".css",
	"text/javascript":          ".js",
	"application/javascript":   ".js",
	"text/csv":                 ".csv",
	"text/xml":                 ".xml",
	"text/markdown":            ".md",
	"audio/mpeg":               ".mp3",
	"audio/wav":                ".wav",
	"audio/ogg":                ".ogg",
	"video/mp4":                ".mp4",
	"video/webm":               ".webm",
	"font/woff2":               ".woff2",
	"font/woff":                ".woff",
	"application/octet-stream": ".bin",
}

// ExtensionForMIME returns a sensible file extension (with leading dot) for a
// MIME type, defaulting to ".bin" for unknown types.
func ExtensionForMIME(mimeType string) string {
	base := strings.ToLower(strings.TrimSpace(mimeType))
	if semi := strings.IndexByte(base, ';'); semi >= 0 {
		base = strings.TrimSpace(base[:semi])
	}
	if ext, ok := mimeExtensions[base]; ok {
		return ext
	}
	return ".bin"
}

// DetectMIME inspects magic bytes to recognize common binary and text formats:
// PNG, JPEG, GIF, WebP, PDF, ZIP, SVG, plain UTF-8 text, or binary fallback.
func DetectMIME(data []byte) (mimeType, ext string) {
	switch {
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		return "image/png", ".png"
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "image/jpeg", ".jpg"
	case len(data) >= 6 && (bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a"))):
		return "image/gif", ".gif"
	case len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "image/webp", ".webp"
	case len(data) >= 5 && bytes.HasPrefix(data, []byte("%PDF-")):
		return "application/pdf", ".pdf"
	case len(data) >= 4 && data[0] == 'P' && data[1] == 'K' &&
		((data[2] == 0x03 && data[3] == 0x04) || (data[2] == 0x05 && data[3] == 0x06) || (data[2] == 0x07 && data[3] == 0x08)):
		return "application/zip", ".zip"
	case looksLikeSVG(data):
		return "image/svg+xml", ".svg"
	case len(data) > 0 && bytes.IndexByte(data, 0) < 0 && utf8.Valid(data):
		return "text/plain", ".txt"
	default:
		return "application/octet-stream", ".bin"
	}
}

// looksLikeSVG checks the leading bytes for an <svg root element after optional
// UTF-8 BOM, whitespace, XML declaration, comments or DOCTYPE.
func looksLikeSVG(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	limit := min(len(data), 1024)
	if limit < len(data) {
		for limit > 0 && (data[limit]&0xC0) == 0x80 {
			limit--
		}
		if limit > 0 && !utf8.RuneStart(data[limit]) {
			limit--
		}
	}
	head := data[:limit]
	if !utf8.Valid(head) {
		return false
	}
	s := strings.TrimPrefix(string(head), "\uFEFF")
	for {
		s = strings.TrimLeft(s, " \t\r\n")
		switch {
		case strings.HasPrefix(s, "<?"):
			end := strings.Index(s, "?>")
			if end < 0 {
				return false
			}
			s = s[end+2:]
		case strings.HasPrefix(s, "<!--"):
			end := strings.Index(s, "-->")
			if end < 0 {
				return false
			}
			s = s[end+3:]
		case len(s) >= 9 && strings.EqualFold(s[:9], "<!doctype"):
			end := strings.IndexByte(s, '>')
			if end < 0 {
				return false
			}
			s = s[end+1:]
		default:
			if len(s) < 4 || !strings.EqualFold(s[:4], "<svg") {
				return false
			}
			if len(s) == 4 {
				return true
			}
			c := s[4]
			return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '>' || c == '/'
		}
	}
}

// EncodeDataURI formats raw bytes as a standard base64 Data URI.
func EncodeDataURI(mimeType string, data []byte) string {
	mt := strings.TrimSpace(mimeType)
	if mt == "" {
		mt = "application/octet-stream"
	}
	return "data:" + mt + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// DecodeDataInput decodes either a data:... URI (Base64 or percent-encoded)
// or raw Base64 / Base64URL text into file bytes and determines its MIME type.
func DecodeDataInput(input string) (DecodedFile, error) {
	if !utf8.ValidString(input) {
		return DecodedFile{}, fmt.Errorf("%w: the input is not valid UTF-8", ErrInvalidText)
	}
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return DecodedFile{}, fmt.Errorf("%w: empty Base64 or Data URI input", ErrInvalidEncoding)
	}

	if len(trimmed) >= 5 && strings.EqualFold(trimmed[:5], "data:") {
		comma := strings.IndexByte(trimmed, ',')
		if comma < 0 {
			return DecodedFile{}, fmt.Errorf("%w: Data URI is missing a comma separator", ErrInvalidEncoding)
		}
		meta := trimmed[5:comma]
		payload := trimmed[comma+1:]
		parts := strings.Split(meta, ";")
		declaredMIME := strings.ToLower(strings.TrimSpace(parts[0]))
		isBase64 := false
		for _, p := range parts[1:] {
			if strings.EqualFold(strings.TrimSpace(p), "base64") {
				isBase64 = true
			}
		}

		var raw []byte
		var err error
		if isBase64 {
			raw, err = decodeFlexibleBase64(payload)
			if err != nil {
				return DecodedFile{}, err
			}
		} else {
			decoded, decErr := percentDecodeBytes(payload)
			if decErr != nil {
				return DecodedFile{}, decErr
			}
			raw = decoded
		}

		if declaredMIME != "" && isValidMIME(declaredMIME) {
			return DecodedFile{
				Data:       raw,
				MIMEType:   declaredMIME,
				Extension:  ExtensionForMIME(declaredMIME),
				MIMESource: "data-uri",
				IsDataURI:  true,
			}, nil
		}
		if declaredMIME != "" {
			return DecodedFile{}, fmt.Errorf("%w: invalid MIME type in Data URI", ErrInvalidEncoding)
		}
		mimeType, ext := DetectMIME(raw)
		return DecodedFile{
			Data:       raw,
			MIMEType:   mimeType,
			Extension:  ext,
			MIMESource: "magic",
			IsDataURI:  true,
		}, nil
	}

	raw, err := decodeFlexibleBase64(trimmed)
	if err != nil {
		return DecodedFile{}, err
	}
	mimeType, ext := DetectMIME(raw)
	return DecodedFile{
		Data:       raw,
		MIMEType:   mimeType,
		Extension:  ext,
		MIMESource: "magic",
		IsDataURI:  false,
	}, nil
}

func isValidMIME(m string) bool {
	slash := strings.IndexByte(m, '/')
	if slash <= 0 || slash == len(m)-1 || strings.IndexByte(m[slash+1:], '/') >= 0 {
		return false
	}
	for i := range len(m) {
		c := m[i]
		ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '/' || c == '-' || c == '.' || c == '+'
		if !ok {
			return false
		}
	}
	return true
}

func decodeFlexibleBase64(input string) ([]byte, error) {
	cleaned := stripSpace(input)
	if strings.ContainsAny(cleaned, "-_") && !strings.ContainsAny(cleaned, "+/") {
		return decodeBase64Bytes(cleaned, base64.URLEncoding, base64.RawURLEncoding)
	}
	return decodeBase64Bytes(cleaned, base64.StdEncoding, base64.RawStdEncoding)
}

func percentDecodeBytes(s string) ([]byte, error) {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		if s[i] != '%' {
			out = append(out, s[i])
			i++
			continue
		}
		b, ok := hexOctet(s, i)
		if !ok {
			return nil, fmt.Errorf("%w: malformed percent-encoding in Data URI", ErrInvalidEncoding)
		}
		out = append(out, b)
		i += 3
	}
	return out, nil
}
