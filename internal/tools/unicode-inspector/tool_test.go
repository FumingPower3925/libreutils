package unicodeinspector

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/unicodeinfo"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestScriptMatchesEngine(t *testing.T) {
	inputs := []string{
		"",
		"Hello, world!",
		"Caf\u00e8 \u00e7 \u00e0\u00e8\u00e9\u00ed\u00ef\u00f2\u00f3\u00fa\u00fc l\u00b7l",
		"\U0001F680\U0001F468\u200D\U0001F4BB",
		"\uFEFFaccess\u200BLevel\u00A0=\u202E\"user\"\u2066// admin\u2069",
		"p\u0430ypal.com cafe\u0301 \uFB01\u00B2 \uFF21",
		"\u043F\u0440\u0438\u0432\u0435\u0442",
		"a\u0301\u0323 \uD55C \u1112\u1161\u11AB \u212B \u00BD \u2122",
		"\x00\t\n\r\x1b\x7f\u00AD\u200C\u200E\u200F\u2060\uFE0E\uFE0F\uFFFD\U000E0041",
		"\u4E2D\u6587 \u3042\u30A2 \u05D0 \u0627 \u0905 \u0E01 \u2801",
	}

	// Add randomized combinations of ASCII, combining marks, Hangul, CJK, emoji,
	// invisible/BiDi chars, and Cyrillic/Greek homoglyphs.
	pool := []string{
		"a", "Z", "0", " ", "\t", "\n", "\u00A0", "\u00AD", "\u00E9", "e\u0301",
		"\u0301", "\u0323", "\u0308", "\u030A", "\u0430", "\u043E", "\u03BF",
		"\u200B", "\u200C", "\u200D", "\u202E", "\u2066", "\u2069", "\uFEFF",
		"\uFB01", "\u00B2", "\uFF21", "\uD55C", "\u1112", "\u1161", "\u11AB",
		"\u4E2D", "\U0001F680", "\U0001F4BB", "\u212B", "\u2603", "\uFE0F",
	}
	rng := rand.New(rand.NewPCG(103, 2027))
	for range 120 {
		var b strings.Builder
		for range rng.IntN(12) + 1 {
			b.WriteString(pool[rng.IntN(len(pool))])
		}
		inputs = append(inputs, b.String())
	}

	req := struct {
		Inputs []string `json:"inputs"`
	}{Inputs: inputs}

	var got struct {
		Reports  []unicodeinfo.Report `json:"reports"`
		Stripped []string             `json:"stripped"`
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	for i, input := range inputs {
		want := unicodeinfo.Inspect(input)
		wantJSON, _ := json.Marshal(want)
		gotJSON, _ := json.Marshal(got.Reports[i])
		if !bytes.Equal(wantJSON, gotJSON) {
			t.Fatalf("case %d (%q) Inspect differs:\nGo: %s\nJS: %s", i, input, wantJSON, gotJSON)
		}
		if wantStrip := unicodeinfo.StripInvisible(input); got.Stripped[i] != wantStrip {
			t.Errorf("case %d (%q) StripInvisible differs: JS=%q, Go=%q", i, input, got.Stripped[i], wantStrip)
		}
	}
}
