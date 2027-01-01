package site

import (
	"fmt"

	g "maragu.dev/gomponents"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

// toolGlyphs holds the line icon of each tool, as one path on a 24 unit
// grid. A tool without one gets fallbackGlyph, so a new tool never breaks
// the catalog.
var toolGlyphs = map[string]glyphPath{
	// A crate with its lid lifted.
	"archive-manager": {"M3.5 8.5h17V20h-17zM2.5 4.5h19v4h-19zM10 12.5h4"},
	// A framed uppercase A representing ASCII banners and box drawing.
	"ascii-art": {"M3.5 4.5h17v15h-17zM8 15.5l4-7.5 4 7.5M9.5 13h5"},
	// A frame with a smaller frame set inside it, the shape of a ratio.
	"aspect-ratio": {"M3.5 5.5h17v13h-17zM7.5 9.5h9v5h-9z"},
	// Bars of a waveform, tall in the middle.
	"audio-converter": {"M4 10.5v3M8 7v10M12 3.5v17M16 7v10M20 10.5v3"},
	// A grid of four bit cells, holding ones and zeros.
	"base-converter": {"M3.5 3.5h7v7h-7zM13.5 3.5h7v7h-7zM3.5 13.5h7v7h-7zM13.5 13.5h7v7h-7zM7 5.75v2.5M17 5.5c-.75 0-1.25.75-1.25 2s.5 2 1.25 2 1.25-.75 1.25-2-.5-2-1.25-2zM7 15.5c-.75 0-1.25.75-1.25 2s.5 2 1.25 2 1.25-.75 1.25-2-.5-2-1.25-2zM17 15.75v2.5"},
	// A wire frame of binary packets: zero and one cells across two rows.
	"binary-decoder": {"M3.5 4.5h17v15h-17zM12 4.5v15M3.5 12h17M6.5 7.25h2.5v2.25H6.5zM16 7v2.75M7.75 14.25V17M15 14.5h2.5v2.25H15z"},
	// A ruler marked in bytes.
	"byte-converter": {"M3 8.5h18v7H3zM6.5 8.5v3M10 8.5v4.5M13.5 8.5v3M17 8.5v4.5"},
	// A capital A beside a small a: the same letter in two cases.
	"case-converter": {"M3 18.5l4.5-13 4.5 13M4.8 14h5.4M17.5 11.5a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM20.5 11v7.5"},
	// A certificate document with a wax seal and ribbon tails.
	"cert-decoder": {"M4 4.5h16v12H4zM7.5 8.5h9M7.5 11.5h5M15.5 13a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5zM14.25 17.5V21l1.25-1 1.25 1v-3.5"},
	// The number sign, as in a digest.
	"checksum-generator": {"M10 3.5 8 20.5M16 3.5l-2 17M4.5 8.75h16M3.5 15.25h16"},
	// A three by three grid of permission boxes: read, write and execute for three classes of users.
	"chmod-calculator": {"M4 4h4.5v4.5H4zM9.75 4h4.5v4.5h-4.5zM15.5 4H20v4.5h-4.5zM4 9.75h4.5v4.5H4zM9.75 9.75h4.5v4.5h-4.5zM15.5 9.75H20v4.5h-4.5zM4 15.5h4.5V20H4zM9.75 15.5h4.5V20h-4.5zM15.5 15.5H20V20h-4.5z"},
	// Indented code lines flanked by angle brackets.
	"code-formatter": {"M6.5 7.5 3 12l3.5 4.5M17.5 7.5 21 12l-3.5 4.5M9.5 8.5h5M10.5 12h4.5M9.5 15.5h5"},
	// A palette wheel with three pigment wells.
	"color-studio": {"M12 3.5a8.5 8.5 0 1 0 8.5 8.5c0-1.6-1.2-2.5-2.5-2.5h-2a2 2 0 0 1-2-2V6c0-1.3-.9-2.5-2-2.5zM8.5 11a1 1 0 1 0 0 2 1 1 0 1 0 0-2zM11.5 7.5a1 1 0 1 0 0 2 1 1 0 1 0 0-2zM9.5 15a1 1 0 1 0 0 2 1 1 0 1 0 0-2z"},
	// Two arrows in opposite directions: one format becomes another.
	"config-converter": {"M4.5 8.5h13M14 5l3.5 3.5L14 12M19.5 15.5h-13M10 12l-3.5 3.5L10 19"},
	// A calendar page with marked days.
	"cron-parser": {"M3.5 5.5h17v15h-17zM3.5 10h17M8 3.5v4M16 3.5v4M7.5 13.5h2M14.5 13.5h2M7.5 16.75h2"},
	// Layered offset cards for box shadows and gradients.
	"css-effects": {"M4 4h11v11H4zM9 15v5h11V9h-5M6.5 7.5l6 6M10 6.5l3.5 3.5"},
	// A ruler with its tick marks.
	"css-units": {"M2.5 8h19v8h-19zM6.5 8v3M10.5 8v4M14.5 8v3M18.5 8v4"},
	// A table: a frame with two rules across and one column rule.
	"csv-json": {"M3.5 4.5h17v15h-17zM3.5 9.5h17M3.5 14.5h17M9.5 4.5v15"},
	// A split comparison frame: minus on the left, plus on the right.
	"diff-checker": {"M3.5 4.5h17v15h-17zM12 4.5v15M5.75 12h4M14.25 12h4M16.25 10v4"},
	// Two pages with a swap arrow between them: one document format becomes another.
	"document-converter": {"M3.5 4.5h7v8h-7zM5.5 7.5h3M5.5 10h3M13.5 11.5h7v8h-7zM15.5 14.5h3M15.5 17h3M12 6.5h4.5a2 2 0 0 1 2 2V9.5M10.5 16.5H7.5a2 2 0 0 1-2-2V14"},
	// A document with bidirectional encoding-conversion arrows.
	"encoding-converter": {"M4 4.5h10l5 5V20H4zM14 4.5v5h5M8 13h8M13.5 10.5 16 13l-2.5 2.5M16 17H8M10.5 14.5 8 17l2.5 2.5"},
	// A padlock.
	"encryption-decryption": {"M5 11h14v9.5H5zM8 11V7.5a4 4 0 0 1 8 0V11M12 14.5v2.5"},
	// Side-by-side environment key-value columns.
	"env-compare": {"M3.5 4.5h17v15h-17zM12 4.5v15M5.75 9h4M5.75 13h3M14.25 9h4M14.25 13h4M14.25 16.5h2.5"},
	// A browser tab frame with a square favicon mark.
	"favicon-generator": {"M3 5.5h18v13H3zM3 10h18M6.5 7.25h1.5v1.5H6.5zM10.5 8h4M8 14h8"},
	// A path slash beside a wildcard asterisk and file rows.
	"glob-tester": {"M4 17.5 8.5 6.5M14.5 6v7M11.5 7.75l6 3.5M11.5 11.25l6-3.5M10 17.5h10"},
	// HTML angle bracket paired with a JSX curly brace.
	"html-jsx": {"M9.5 7 4.5 12l5 5M14.5 5.5c2 0 2.5 1 2.5 2.75v1.75c0 1 .65 2 2 2-1.35 0-2 1-2 2v1.75c0 1.75-.5 2.75-2.5 2.75"},
	// A panel of header lines: names on the left, values on the right.
	"http-headers": {"M3.5 4.5h17v15h-17zM7 9h3M12 9h5M7 12h3M12 12h5M7 15h3M12 15h3"},
	// A picture frame with a horizon and a sun.
	"image-compressor": {"M3.5 5h17v14h-17zM3.5 15.5l5-5 5 5 2.5-2.5 4.5 4.5M15.5 7.75a1.25 1.25 0 1 0 0 2.5 1.25 1.25 0 0 0 0-2.5z"},
	// Overlapping image frames with opposite conversion arrows.
	"image-converter": {"M3.5 4.5h9.5v9.5H3.5zM11 10h9.5v9.5H11zM16 4.5h4.5V9M20.5 4.5 16 9M8 19.5H3.5V15M3.5 19.5 8 15"},
	// Curly braces, as around an object.
	"json-formatter": {"M8.5 4.5C6 4.5 5.5 5.5 5.5 7.5v2.25c0 1.1-.7 2.25-2.25 2.25 1.55 0 2.25 1.15 2.25 2.25v2.25c0 2 .5 3 3 3M15.5 4.5c2.5 0 3 1 3 3v2.25c0 1.1.7 2.25 2.25 2.25-1.55 0-2.25 1.15-2.25 2.25v2.25c0 2-.5 3-3 3"},
	// A capital T and a closing brace: a type drawn from a document.
	"json-to-types": {"M3.5 5.5h10M8.5 5.5v13M16 5.5c1.6 0 2.5.6 2.5 2.2v1.6c0 1 .6 2.7 2 2.7-1.4 0-2 1.7-2 2.7v1.6c0 1.6-.9 2.2-2.5 2.2"},
	// A token in its three parts: header, payload and signature.
	"jwt-inspector": {"M3.5 6.5h17v11h-17zM9.25 6.5v11M14.75 6.5v11M5.25 12h2.25M10.875 12h2.25M16.5 12h2.25"},
	// Text lines beside an up-and-down sort arrow.
	"line-toolkit": {"M4 6.5h10M4 12h10M4 17.5h7M18 5.5v13M15.5 8 18 5.5 20.5 8M15.5 16 18 18.5 20.5 16"},
	// A placeholder document layout with text lines and an inset image box.
	"lorem-ipsum": {"M4 4.5h16v15H4zM7 8.5h5M7 11.5h5M7 15h10M14.5 8h2.5v4h-2.5z"},
	// A three-column, three-row table grid.
	"markdown-table": {"M3.5 5h17v14h-17zM3.5 9.5h17M3.5 14.25h17M9.25 5v14M14.75 5v14"},
	// An eye, struck through.
	"metadata-scrubber": {"M2.5 12S6 6.5 12 6.5s9.5 5.5 9.5 5.5-3.5 5.5-9.5 5.5S2.5 12 2.5 12zM12 9.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5zM4.5 19.5l15-15"},
	// A die: a rounded square with three pips.
	"mock-data": {"M6.5 3.5h11a3 3 0 0 1 3 3v11a3 3 0 0 1-3 3h-11a3 3 0 0 1-3-3v-11a3 3 0 0 1 3-3zM8.5 8.5h.01M12 12h.01M15.5 15.5h.01"},
	// A social share card with cover frame and headline lines.
	"og-preview": {"M3.5 4.5h17v15h-17zM3.5 12h17M6.5 15h6M6.5 17.5h10M7.5 7.25a1 1 0 1 0 0 2 1 1 0 1 0 0-2zM11 10.5l2.5-2.5 3.5 3.5"},
	// A masked field: three asterisks on a line.
	"password-generator": {"M5 7.5v6M2.4 9l5.2 3M2.4 12l5.2-3M12 7.5v6M9.4 9l5.2 3M9.4 12l5.2-3M19 7.5v6M16.4 9l5.2 3M16.4 12l5.2-3M3 18h18"},
	// A padlock sealed with a hash sign.
	"password-hasher": {"M4.5 10.5h15v9.5h-15zM8 10.5V7.5a4 4 0 0 1 8 0v3M10.5 13l-1 4.5M14.5 13l-1 4.5M8.5 14.5h7M8 16.5h7"},
	// A PDF page with a folded corner and bidirectional conversion arrows.
	"pdf-converter": {"M5.5 3.5h8.5l4.5 4.5v12.5h-13zM14 3.5V8h4.5M8.5 12h7M13.5 10l2 2-2 2M15.5 16h-7M10.5 14l-2 2 2 2"},
	// Stacked pages with a folded corner.
	"pdf-tools": {"M6.5 3.5h8l4 4v13h-12zM14.5 3.5v4h4M4.5 6.5v14h10M9 12h6M9 15.5h4"},
	// Three QR finder squares and data modules.
	"qr-code": {"M3.5 3.5h6v6h-6zM14.5 3.5h6v6h-6zM3.5 14.5h6v6h-6zM6.5 6.5h.01M17.5 6.5h.01M6.5 17.5h.01M14.5 14.5h2.5v2.5M18 18h2.5v2.5M14.5 20.5h1.5M20.5 14.5v1.5"},
	// A regex literal: /.* / — two slashes around a dot and an asterisk.
	"regex-tester": {"M6.5 4.5l-3.5 15M21 4.5l-3.5 15M8.5 15.25a1 1 0 1 0 0 2 1 1 0 1 0 0-2zM14 7v7M11 8.75l6 3.5M11 12.25l6-3.5"},
	// A grid with a header row and an arrow leaving it: a sheet becomes another format.
	"spreadsheet-converter": {"M3.5 4.5h11v10h-11zM3.5 8h11M8.5 4.5v10M16.5 10.5h4M18.5 8.5l2 2-2 2M3.5 18.5h17"},
	// A database cylinder with query bands.
	"sql-formatter": {"M5 7c0-1.65 3.13-3 7-3s7 1.35 7 3-3.13 3-7 3-7-1.35-7-3zM5 7v10c0 1.65 3.13 3 7 3s7-1.35 7-3V7M5 12c0 1.65 3.13 3 7 3s7-1.35 7-3"},
	// A key with a bow ring and notched bit.
	"ssh-keygen": {"M7.5 8a4.5 4.5 0 1 0 0 9 4.5 4.5 0 0 0 0-9zM7.5 11.25a1.25 1.25 0 1 0 0 2.5 1.25 1.25 0 0 0 0-2.5zM12 12.5h9M17.5 12.5V16M20.5 12.5V15"},
	// A network tree: one block that branches into three subnets.
	"subnet-calculator": {"M9.5 3.5h5v5h-5zM12 8.5v4M5.5 12.5h13M5.5 12.5v3M18.5 12.5v3M12 12.5v3M3 15.5h5v5H3zM9.5 15.5h5v5h-5zM16 15.5h5v5h-5z"},
	// A vector Bezier curve with control handles and anchor nodes.
	"svg-optimizer": {"M4 18C6 7 18 7 20 18M4 7h16M3 6h2v2H3zM19 6h2v2h-2zM11 7h2v2h-2zM3 17h2v2H3zM19 17h2v2h-2z"},
	// Angle brackets around a slash.
	"text-encoder": {"M8 7l-5 5 5 5M16 7l5 5-5 5M13.5 4.5l-3 15"},
	// A clock dial with ticks at the quarter hours and its hands.
	"timestamp-converter": {"M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17zM12 3.5V5.5M20.5 12H18.5M12 20.5V18.5M3.5 12H5.5M12 8v4l3.25 1.9"},
	// A shield holding a rotating 2FA dial and keyhole tick.
	"totp-authenticator": {"M12 3L4.5 6v5.5c0 4.6 3.2 8.2 7.5 9.5 4.3-1.3 7.5-4.9 7.5-9.5V6L12 3zM12 8.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7zM12 10.5v1.5l1.25 1"},
	// A magnifying glass inspecting a U glyph for Unicode.
	"unicode-inspector": {"M10.5 4a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13zM15.2 15.2 20 20M8.25 7.75v3.25a2.25 2.25 0 0 0 4.5 0V7.75"},
	// A globe: a circle with its equator and two meridians.
	"url-parser": {"M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17zM3.5 12h17M12 3.5c-2.4 2.3-3.6 5.1-3.6 8.5s1.2 6.2 3.6 8.5M12 3.5c2.4 2.3 3.6 5.1 3.6 8.5s-1.2 6.2-3.6 8.5"},
	// An identifier card with segmented hexadecimal groups.
	"uuid-ulid": {"M3 5.5h18v13H3zM6 10h4.5M12.5 10h2M16.5 10h1.5M6 14h2M10 14h4.5M16.5 14h1.5"},
	// A film frame with a play triangle in the center.
	"video-converter": {"M3.5 5h17v14h-17zM7 5v14M17 5v14M3.5 9.5H7M3.5 14.5H7M17 9.5h3.5M17 14.5h3.5M10.5 9.5l4.5 2.5-4.5 2.5z"},
	// Lines of text, the last one short, and the caret after it.
	"word-counter": {"M4 6.5h16M4 11h16M4 15.5h8M15.5 13.5v4.5"},
}

// glyphPath is the d attribute of an SVG path.
type glyphPath struct{ d string }

var fallbackGlyph = glyphPath{"M4.5 4.5h15v15h-15zM9 12h6"}

// arrowGlyph points onwards, at the foot of a catalog entry.
const arrowGlyph = "M4 12h15M13.5 6.5 19 12l-5.5 5.5"

func toolGlyph(slug, class string) g.Node {
	path, ok := toolGlyphs[slug]
	if !ok {
		path = fallbackGlyph
	}
	return ui.Glyph(class, path.d)
}

// index is the two-digit number of the n-th entry, counted from one.
func index(n int) string {
	return fmt.Sprintf("%02d", n+1)
}
