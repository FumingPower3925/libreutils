package asciiart

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFontsCoverAllPrintableASCIIWithUniformGlyphWidths(t *testing.T) {
	for r := rune(0x20); r <= 0x7E; r++ {
		if r >= 'a' && r <= 'z' {
			continue
		}
		std, ok := standardGlyphs[r]
		if !ok {
			t.Errorf("standardGlyphs missing %q (0x%02x)", r, r)
			continue
		}
		w := len(std[0])
		if w == 0 {
			t.Errorf("standardGlyphs[%q] has zero width", r)
		}
		for row := range 5 {
			if len(std[row]) != w {
				t.Errorf("standardGlyphs[%q] row %d width = %d, want %d", r, row, len(std[row]), w)
			}
			for i := range len(std[row]) {
				if std[row][i] != '#' && std[row][i] != ' ' {
					t.Errorf("standardGlyphs[%q] row %d has invalid char %q", r, row, std[row][i])
				}
			}
		}

		sl, ok := slantGlyphs[r]
		if !ok {
			t.Errorf("slantGlyphs missing %q (0x%02x)", r, r)
			continue
		}
		sw := utf8.RuneCountInString(sl[0])
		if sw == 0 {
			t.Errorf("slantGlyphs[%q] has zero width", r)
		}
		for row := range 5 {
			if got := utf8.RuneCountInString(sl[row]); got != sw {
				t.Errorf("slantGlyphs[%q] row %d width = %d (%q), want %d (%q)", r, row, got, sl[row], sw, sl[0])
			}
		}
	}
}

func TestRenderBannerFontsAndComments(t *testing.T) {
	for _, font := range Fonts() {
		res, err := RenderBanner("Libre 2027!", BannerOptions{Font: font.ID, Comment: "none"})
		if err != nil {
			t.Fatalf("font %s failed: %v", font.ID, err)
		}
		if res.Warning != "" || len(res.Replaced) != 0 {
			t.Errorf("font %s unexpected warning: %q", font.ID, res.Warning)
		}
		wantLines := 5
		if font.ID == "double" {
			wantLines = 6
		}
		if res.Lines != wantLines {
			t.Errorf("font %s lines = %d, want %d", font.ID, res.Lines, wantLines)
		}
		if res.Width < 20 {
			t.Errorf("font %s width = %d, too narrow", font.ID, res.Width)
		}
	}

	// Comment wrapping.
	slash, err := RenderBanner("HI", BannerOptions{Font: "standard", Comment: "slash"})
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(slash.Output, "\n") {
		if !strings.HasPrefix(line, "// ") {
			t.Errorf("slash line missing prefix: %q", line)
		}
	}

	hash, err := RenderBanner("HI", BannerOptions{Font: "standard", Comment: "hash"})
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(hash.Output, "\n") {
		if !strings.HasPrefix(line, "# ") {
			t.Errorf("hash line missing prefix: %q", line)
		}
	}

	block, err := RenderBanner("HI*/", BannerOptions{Font: "slant", Comment: "block"})
	if err != nil {
		t.Fatal(err)
	}
	blockLines := strings.Split(block.Output, "\n")
	if blockLines[0] != "/*" || blockLines[len(blockLines)-1] != " */" {
		t.Errorf("block comment bounds wrong: first=%q last=%q", blockLines[0], blockLines[len(blockLines)-1])
	}
	// Ensure interior lines never contain raw "*/".
	for _, line := range blockLines[1 : len(blockLines)-1] {
		if strings.Contains(line, "*/") {
			t.Errorf("block comment interior contains raw terminator: %q", line)
		}
	}
}

func TestRenderBannerDiagnostics(t *testing.T) {
	if _, err := RenderBanner("   \n  ", BannerOptions{Font: "standard"}); err == nil {
		t.Error("expected error on whitespace-only banner")
	}
	if _, err := RenderBanner("hi", BannerOptions{Font: "nope"}); err == nil {
		t.Error("expected error on unknown font")
	}
	if _, err := RenderBanner("hi", BannerOptions{Font: "standard", Comment: "nope"}); err == nil {
		t.Error("expected error on unknown comment style")
	}
	if _, err := RenderBanner(strings.Repeat("A", MaxBannerLen+1), BannerOptions{Font: "standard"}); err == nil {
		t.Error("expected error on oversized banner")
	}

	res, err := RenderBanner("Café 中!", BannerOptions{Font: "standard"})
	if err != nil {
		t.Fatalf("non-ASCII banner should warn, not fail: %v", err)
	}
	if len(res.Replaced) != 2 || res.Replaced[0] != "é" || res.Replaced[1] != "中" {
		t.Errorf("replaced = %v, want [é 中]", res.Replaced)
	}
	if !strings.Contains(res.Warning, "2 unsupported non-ASCII characters") {
		t.Errorf("warning = %q", res.Warning)
	}
}

func TestRenderBox(t *testing.T) {
	for _, style := range BoxStyles() {
		res, err := RenderBox("Hello\nLibreUtils", BoxOptions{
			Style:    style.ID,
			Padding:  2,
			VPadding: 1,
			Align:    "center",
			Title:    "Notice",
		})
		if err != nil {
			t.Fatalf("style %s failed: %v", style.ID, err)
		}
		lines := strings.Split(res.Output, "\n")
		if len(lines) != 6 {
			t.Errorf("style %s lines = %d, want 6", style.ID, len(lines))
		}
		if !strings.Contains(lines[0], "Notice") {
			t.Errorf("style %s top border missing title: %q", style.ID, lines[0])
		}
		w0 := utf8.RuneCountInString(lines[0])
		for i, l := range lines {
			if got := utf8.RuneCountInString(l); got != w0 {
				t.Errorf("style %s line %d width = %d, want %d (%q)", style.ID, i, got, w0, l)
			}
		}
	}

	// Title wider than content expands box cleanly.
	wide, err := RenderBox("Hi", BoxOptions{Style: "rounded", Padding: 1, Align: "right", Title: "Very Long Header Title"})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(wide.Output, "\n")
	if utf8.RuneCountInString(lines[0]) != utf8.RuneCountInString(lines[2]) {
		t.Errorf("title-expanded box misaligned:\n%s", wide.Output)
	}
	if !strings.HasPrefix(lines[0], "╭─ Very Long Header Title ") || !strings.HasSuffix(lines[0], "╮") {
		t.Errorf("rounded top border = %q", lines[0])
	}

	// Error paths.
	if _, err := RenderBox("   ", BoxOptions{}); err == nil {
		t.Error("expected error on empty box text")
	}
	if _, err := RenderBox("hi", BoxOptions{Style: "unknown"}); err == nil {
		t.Error("expected error on unknown style")
	}
	if _, err := RenderBox("hi", BoxOptions{Align: "justify"}); err == nil {
		t.Error("expected error on unknown align")
	}
	if _, err := RenderBox("hi", BoxOptions{Padding: -1}); err == nil {
		t.Error("expected error on negative padding")
	}
	if _, err := RenderBox("hi", BoxOptions{Padding: MaxPadding + 1}); err == nil {
		t.Error("expected error on excessive padding")
	}
}

func TestRenderTree(t *testing.T) {
	input := strings.Join([]string{
		"project/",
		"  cmd/",
		"    main.go",
		"  pkg/",
		"    util/",
		"      helper.go",
		"    README.md",
		"  go.mod",
	}, "\n")

	res, err := RenderTree(input, TreeOptions{Style: "unicode"})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"project/",
		"├── cmd/",
		"│   └── main.go",
		"├── pkg/",
		"│   ├── util/",
		"│   │   └── helper.go",
		"│   └── README.md",
		"└── go.mod",
	}, "\n")
	if res.Output != want {
		t.Errorf("tree mismatch:\ngot:\n%s\nwant:\n%s", res.Output, want)
	}
	if res.Nodes != 8 || res.Depth != 4 || res.Warning != "" {
		t.Errorf("tree metrics = %+v, want nodes=8 depth=4 warning=''", res)
	}

	asciiRes, err := RenderTree("a\n  b\n  c", TreeOptions{Style: "ascii"})
	if err != nil {
		t.Fatal(err)
	}
	if asciiRes.Output != "a\n|-- b\n\\-- c" {
		t.Errorf("ascii tree = %q", asciiRes.Output)
	}

	// Multiple roots.
	multi, err := RenderTree("src/\n  app.js\ndocs/\n  index.md", TreeOptions{Style: "unicode"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(multi.Output, "├── src/") || !strings.Contains(multi.Output, "└── docs/") {
		t.Errorf("multi-root tree unexpected:\n%s", multi.Output)
	}

	// Errors.
	if _, err := RenderTree("  \n\t", TreeOptions{}); err == nil {
		t.Error("expected error on empty tree")
	}
	if _, err := RenderTree("a", TreeOptions{Style: "fancy"}); err == nil {
		t.Error("expected error on unknown tree style")
	}
}
