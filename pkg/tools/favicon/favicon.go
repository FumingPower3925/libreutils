// Package favicon builds multi-size ICO binaries (PNG-in-ICO frames),
// deterministic Store-mode ZIP favicon bundles, site.webmanifest JSON, and
// HTML <link> tags using only the Go standard library.
package favicon

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"strings"
	"unicode/utf8"
)

const (
	icoHeaderSize = 6
	icoEntrySize  = 16
	icoMaxSide    = 256
)

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// ICOFrame is one PNG-encoded frame to embed in a multi-size favicon.ico.
type ICOFrame struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	PNG    []byte `json:"png"`
}

// ZipEntry is one named file to include in a favicon bundle ZIP archive.
type ZipEntry struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// ManifestOptions configures the generated site.webmanifest file.
type ManifestOptions struct {
	Name            string `json:"name"`
	ShortName       string `json:"shortName"`
	ThemeColor      string `json:"themeColor"`
	BackgroundColor string `json:"backgroundColor"`
	PathPrefix      string `json:"pathPrefix"`
}

// MonogramOptions validates parameters for generating a monogram icon.
type MonogramOptions struct {
	Text       string `json:"text"`
	Shape      string `json:"shape"` // "square", "rounded", "circle"
	Background string `json:"background"`
	Foreground string `json:"foreground"`
}

// StandardSizes lists the PNG sizes included in a full favicon bundle.
var StandardSizes = []int{16, 32, 48, 180, 192, 512}

// ICOSizes lists the frame sizes packed into favicon.ico.
var ICOSizes = []int{16, 32, 48}

// BuildICO writes a valid multi-size ICO binary containing PNG-encoded frames.
func BuildICO(frames []ICOFrame) ([]byte, error) {
	if len(frames) == 0 {
		return nil, errors.New("at least one ICO frame is required")
	}
	if len(frames) > 16 {
		return nil, errors.New("too many ICO frames")
	}

	dirSize := icoHeaderSize + len(frames)*icoEntrySize
	totalSize := dirSize
	for i, f := range frames {
		if f.Width < 1 || f.Width > icoMaxSide || f.Height < 1 || f.Height > icoMaxSide {
			return nil, fmt.Errorf("ICO frame %d has invalid dimensions %dx%d", i, f.Width, f.Height)
		}
		if len(f.PNG) < 24 || !bytes.Equal(f.PNG[:8], pngSignature) {
			return nil, fmt.Errorf("ICO frame %d is not a valid PNG", i)
		}
		totalSize += len(f.PNG)
	}

	out := make([]byte, 0, totalSize)
	var hdr [icoHeaderSize]byte
	binary.LittleEndian.PutUint16(hdr[0:2], 0)
	binary.LittleEndian.PutUint16(hdr[2:4], 1)
	binary.LittleEndian.PutUint16(hdr[4:6], uint16(len(frames)))
	out = append(out, hdr[:]...)

	offset := uint32(dirSize)
	for _, f := range frames {
		var entry [icoEntrySize]byte
		if f.Width < icoMaxSide {
			entry[0] = uint8(f.Width)
		}
		if f.Height < icoMaxSide {
			entry[1] = uint8(f.Height)
		}
		entry[2] = 0 // palette count
		entry[3] = 0 // reserved
		binary.LittleEndian.PutUint16(entry[4:6], 1)
		binary.LittleEndian.PutUint16(entry[6:8], 32)
		binary.LittleEndian.PutUint32(entry[8:12], uint32(len(f.PNG)))
		binary.LittleEndian.PutUint32(entry[12:16], offset)
		out = append(out, entry[:]...)
		offset += uint32(len(f.PNG))
	}
	for _, f := range frames {
		out = append(out, f.PNG...)
	}
	return out, nil
}

// BuildZip creates a deterministic standard ZIP archive (method 0 / Store)
// containing the given entries. Store mode keeps already-compressed PNGs fast
// and allows byte-identical ZIP output between Go and browser JavaScript.
func BuildZip(entries []ZipEntry) ([]byte, error) {
	if len(entries) == 0 {
		return nil, errors.New("at least one ZIP entry is required")
	}
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.Name == "" || strings.Contains(e.Name, "..") || strings.HasPrefix(e.Name, "/") {
			return nil, fmt.Errorf("invalid ZIP entry name %q", e.Name)
		}
		if seen[e.Name] {
			return nil, fmt.Errorf("duplicate ZIP entry %q", e.Name)
		}
		seen[e.Name] = true
	}

	// Fixed DOS timestamp (1980-01-01 00:00:00) for reproducible archives.
	const dosTime uint16 = 0
	const dosDate uint16 = (0 << 9) | (1 << 5) | 1

	var buf bytes.Buffer
	type cdRecord struct {
		name   []byte
		crc    uint32
		size   uint32
		offset uint32
	}
	records := make([]cdRecord, 0, len(entries))

	for _, e := range entries {
		nameBytes := []byte(e.Name)
		crc := crc32.ChecksumIEEE(e.Data)
		size := uint32(len(e.Data))
		offset := uint32(buf.Len())

		var lfh [30]byte
		binary.LittleEndian.PutUint32(lfh[0:4], 0x04034b50)
		binary.LittleEndian.PutUint16(lfh[4:6], 20)
		binary.LittleEndian.PutUint16(lfh[6:8], 0x0800) // UTF-8 filename flag
		binary.LittleEndian.PutUint16(lfh[8:10], 0)     // Store
		binary.LittleEndian.PutUint16(lfh[10:12], dosTime)
		binary.LittleEndian.PutUint16(lfh[12:14], dosDate)
		binary.LittleEndian.PutUint32(lfh[14:18], crc)
		binary.LittleEndian.PutUint32(lfh[18:22], size)
		binary.LittleEndian.PutUint32(lfh[22:26], size)
		binary.LittleEndian.PutUint16(lfh[26:28], uint16(len(nameBytes)))
		binary.LittleEndian.PutUint16(lfh[28:30], 0)

		buf.Write(lfh[:])
		buf.Write(nameBytes)
		buf.Write(e.Data)

		records = append(records, cdRecord{
			name:   nameBytes,
			crc:    crc,
			size:   size,
			offset: offset,
		})
	}

	cdOffset := uint32(buf.Len())
	for _, r := range records {
		var cdh [46]byte
		binary.LittleEndian.PutUint32(cdh[0:4], 0x02014b50)
		binary.LittleEndian.PutUint16(cdh[4:6], 20)
		binary.LittleEndian.PutUint16(cdh[6:8], 20)
		binary.LittleEndian.PutUint16(cdh[8:10], 0x0800)
		binary.LittleEndian.PutUint16(cdh[10:12], 0)
		binary.LittleEndian.PutUint16(cdh[12:14], dosTime)
		binary.LittleEndian.PutUint16(cdh[14:16], dosDate)
		binary.LittleEndian.PutUint32(cdh[16:20], r.crc)
		binary.LittleEndian.PutUint32(cdh[20:24], r.size)
		binary.LittleEndian.PutUint32(cdh[24:28], r.size)
		binary.LittleEndian.PutUint16(cdh[28:30], uint16(len(r.name)))
		binary.LittleEndian.PutUint16(cdh[30:32], 0)
		binary.LittleEndian.PutUint16(cdh[32:34], 0)
		binary.LittleEndian.PutUint16(cdh[34:36], 0)
		binary.LittleEndian.PutUint16(cdh[36:38], 0)
		binary.LittleEndian.PutUint32(cdh[38:42], 0)
		binary.LittleEndian.PutUint32(cdh[42:46], r.offset)
		buf.Write(cdh[:])
		buf.Write(r.name)
	}
	cdSize := uint32(buf.Len()) - cdOffset

	var eocd [22]byte
	binary.LittleEndian.PutUint32(eocd[0:4], 0x06054b50)
	binary.LittleEndian.PutUint16(eocd[4:6], 0)
	binary.LittleEndian.PutUint16(eocd[6:8], 0)
	binary.LittleEndian.PutUint16(eocd[8:10], uint16(len(records)))
	binary.LittleEndian.PutUint16(eocd[10:12], uint16(len(records)))
	binary.LittleEndian.PutUint32(eocd[12:16], cdSize)
	binary.LittleEndian.PutUint32(eocd[16:20], cdOffset)
	binary.LittleEndian.PutUint16(eocd[20:22], 0)
	buf.Write(eocd[:])

	return buf.Bytes(), nil
}

// NormalizePathPrefix ensures prefix starts with "/" and ends with "/".
func NormalizePathPrefix(prefix string) string {
	p := strings.TrimSpace(prefix)
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if !strings.HasSuffix(p, "/") {
		p += "/"
	}
	return p
}

// ValidHex6 reports whether s is a valid #rrggbb hex color.
func ValidHex6(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// BuildManifest generates a formatted site.webmanifest JSON string.
func BuildManifest(opts ManifestOptions) (string, error) {
	name := strings.TrimSpace(opts.Name)
	shortName := strings.TrimSpace(opts.ShortName)
	if name == "" {
		name = "My App"
	}
	if shortName == "" {
		shortName = name
	}
	theme := strings.ToLower(strings.TrimSpace(opts.ThemeColor))
	if theme == "" {
		theme = "#ffffff"
	}
	if !ValidHex6(theme) {
		return "", errors.New("theme color must be a 6-digit hex color like #ffffff")
	}
	bg := strings.ToLower(strings.TrimSpace(opts.BackgroundColor))
	if bg == "" {
		bg = "#ffffff"
	}
	if !ValidHex6(bg) {
		return "", errors.New("background color must be a 6-digit hex color like #ffffff")
	}
	prefix := NormalizePathPrefix(opts.PathPrefix)

	type icon struct {
		Src   string `json:"src"`
		Sizes string `json:"sizes"`
		Type  string `json:"type"`
	}
	doc := struct {
		Name            string `json:"name"`
		ShortName       string `json:"short_name"`
		Icons           []icon `json:"icons"`
		ThemeColor      string `json:"theme_color"`
		BackgroundColor string `json:"background_color"`
		Display         string `json:"display"`
	}{
		Name:      name,
		ShortName: shortName,
		Icons: []icon{
			{Src: prefix + "android-chrome-192x192.png", Sizes: "192x192", Type: "image/png"},
			{Src: prefix + "android-chrome-512x512.png", Sizes: "512x512", Type: "image/png"},
		},
		ThemeColor:      theme,
		BackgroundColor: bg,
		Display:         "standalone",
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// HTMLTags returns copyable HTML <link> and <meta> tags for a page <head>.
func HTMLTags(pathPrefix, themeColor string) string {
	prefix := NormalizePathPrefix(pathPrefix)
	theme := strings.ToLower(strings.TrimSpace(themeColor))
	if !ValidHex6(theme) {
		theme = "#ffffff"
	}
	escPrefix := escapeHTMLAttr(prefix)
	lines := []string{
		`<link rel="icon" href="` + escPrefix + `favicon.ico" sizes="any">`,
		`<link rel="icon" type="image/png" sizes="32x32" href="` + escPrefix + `favicon-32x32.png">`,
		`<link rel="icon" type="image/png" sizes="16x16" href="` + escPrefix + `favicon-16x16.png">`,
		`<link rel="apple-touch-icon" sizes="180x180" href="` + escPrefix + `apple-touch-icon.png">`,
		`<link rel="manifest" href="` + escPrefix + `site.webmanifest">`,
		`<meta name="theme-color" content="` + theme + `">`,
	}
	return strings.Join(lines, "\n")
}

// ValidateMonogram checks monogram generator parameters.
func ValidateMonogram(opts MonogramOptions) error {
	text := strings.TrimSpace(opts.Text)
	if text == "" {
		return errors.New("monogram text cannot be empty")
	}
	if utf8.RuneCountInString(text) > 4 {
		return errors.New("monogram text must be 4 characters or fewer")
	}
	switch opts.Shape {
	case "square", "rounded", "circle":
	default:
		return fmt.Errorf("unsupported icon shape %q", opts.Shape)
	}
	if !ValidHex6(opts.Background) {
		return errors.New("background color must be a 6-digit hex color")
	}
	if !ValidHex6(opts.Foreground) {
		return errors.New("text color must be a 6-digit hex color")
	}
	return nil
}

func escapeHTMLAttr(s string) string {
	r := strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}
