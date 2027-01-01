package baseconverter

import (
	"bytes"
	"math/big"
	"math/rand/v2"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/numbase"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

// Everything the script needs from the page is there, and the page asks the
// script for nothing that is not.
func TestPageAndScriptAgreeOnIDs(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, match := range regexp.MustCompile(`\$\('#([a-z-]+)'\)`).FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("the script looks for #%s, which the page does not have", match[1])
		}
	}
	for _, want := range []string{"nb-bin", "nb-oct", "nb-dec", "nb-hex", "nb-custom", "nb-base", "nb-width", "nb-bits", "nb-amount", "nb-unsigned", "nb-signed", "nb-be", "nb-le", "nb-status"} {
		if !strings.Contains(html, `id="`+want+`"`) {
			t.Errorf("the page lacks #%s", want)
		}
	}
	for _, want := range []string{`data-copy-target="nb-hex"`, "Nothing is sent"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "parseInt(", "parseFloat("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
	for _, s := range samples {
		if !strings.Contains(html, `data-sample="`+s.key+`"`) || !bytes.Contains(Tool.Script, []byte(s.key+":")) {
			t.Errorf("the sample %q is not on the page and in the script", s.key)
		}
	}
	for _, o := range operations {
		if !strings.Contains(html, `data-op="`+o.key+`"`) || !slices.Contains(numbase.Operations, o.key) {
			t.Errorf("the operation %q is not on the page and in the engine", o.key)
		}
	}
}

type result struct {
	Value string `json:"value"`
	Error string `json:"error"`
}

type jsLayout struct {
	Width        int      `json:"width"`
	Bits         string   `json:"bits"`
	Unsigned     string   `json:"unsigned"`
	Signed       string   `json:"signed"`
	Overflow     bool     `json:"overflow"`
	BigEndian    []string `json:"bigEndian"`
	LittleEndian []string `json:"littleEndian"`
}

type layoutResult struct {
	Value jsLayout `json:"value"`
	Error string   `json:"error"`
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestScriptMatchesEngine(t *testing.T) {
	type textCase struct {
		Text string `json:"text"`
		Base int    `json:"base"`
	}
	type formatCase struct {
		Decimal string `json:"decimal"`
		Base    int    `json:"base"`
	}
	type groupCase struct {
		Text string `json:"text"`
		Size int    `json:"size"`
	}
	type describeCase struct {
		Decimal string `json:"decimal"`
		Width   int    `json:"width"`
	}
	type applyCase struct {
		Decimal string `json:"decimal"`
		Width   int    `json:"width"`
		Op      string `json:"op"`
		Amount  int    `json:"amount"`
	}
	var request struct {
		Parses    []textCase     `json:"parses"`
		Formats   []formatCase   `json:"formats"`
		Groups    []groupCase    `json:"groups"`
		Describes []describeCase `json:"describes"`
		Applies   []applyCase    `json:"applies"`
		Allowed   []int          `json:"allowed"`
	}

	for _, text := range []string{
		"", "   ", "0", "255", "-255", "+7", "0xFF", "0XfF", "0b101", "0o17", "0x", "-", "102", "12G4", "1.5", "é", "1 000 000", "1_0", "0b1",
		"FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFF", "340282366920938463463374607431768211455", "zz", "ZZ", "\t 12\n", "--1", "0x-1", "😀", "12\t3",
		strings.Repeat("9", 4096), strings.Repeat("9", 4097),
	} {
		for _, base := range []int{0, 1, 2, 8, 10, 11, 16, 36, 37} {
			request.Parses = append(request.Parses, textCase{text, base})
		}
	}
	values := []string{"0", "1", "-1", "127", "128", "255", "256", "-128", "-129", "3735928559", "-559038737", "18446744073709551615", "18446744073709551616",
		"-9223372036854775808", "340282366920938463463374607431768211455", "-340282366920938463463374607431768211455"}
	rng := rand.New(rand.NewPCG(7, 8))
	for range 60 {
		raw := make([]byte, rng.IntN(20)+1)
		for i := range raw {
			raw[i] = byte(rng.UintN(256))
		}
		n := new(big.Int).SetBytes(raw)
		if rng.IntN(2) == 0 {
			n.Neg(n)
		}
		values = append(values, n.String())
	}
	for _, v := range values {
		for base := 2; base <= 36; base++ {
			request.Formats = append(request.Formats, formatCase{v, base})
		}
		for _, width := range []int{7, 8, 16, 32, 64} {
			request.Describes = append(request.Describes, describeCase{v, width})
			for _, op := range append(slices.Clone(numbase.Operations), "swap") {
				for _, amount := range []int{-1, 0, 1, 3, 8, width - 1, width, width + 1} {
					request.Applies = append(request.Applies, applyCase{v, width, op, amount})
				}
			}
		}
	}
	request.Groups = append(request.Groups, []groupCase{{"11111111", 4}, {"1111111", 4}, {"-1234567", 3}, {"12", 4}, {"1234", 0}, {"", 4}, {"-1", 1}, {"-123", 3}, {"FFFFFFFF", 2}}...)
	for base := -1; base <= 40; base++ {
		request.Allowed = append(request.Allowed, base)
	}

	var got struct {
		Parses    []result       `json:"parses"`
		Formats   []string       `json:"formats"`
		Groups    []string       `json:"groups"`
		Describes []layoutResult `json:"describes"`
		Applies   []result       `json:"applies"`
		Allowed   []string       `json:"allowed"`
	}
	jstest.Run(t, "testdata/parity.mjs", request, &got)

	if len(got.Parses) != len(request.Parses) || len(got.Formats) != len(request.Formats) || len(got.Describes) != len(request.Describes) || len(got.Applies) != len(request.Applies) {
		t.Fatal("the script answered a different number of questions")
	}
	for i, c := range request.Parses {
		n, err := numbase.Parse(c.Text, c.Base)
		want := result{Error: errText(err)}
		if err == nil {
			want.Value = n.String()
		}
		if got.Parses[i] != want {
			t.Errorf("Parse(%.40q, %d): script says %+v, engine says %+v", c.Text, c.Base, got.Parses[i], want)
		}
	}
	for i, c := range request.Formats {
		n, _ := new(big.Int).SetString(c.Decimal, 10)
		if want := numbase.Format(n, c.Base); got.Formats[i] != want {
			t.Errorf("Format(%s, %d): script says %q, engine says %q", c.Decimal, c.Base, got.Formats[i], want)
		}
	}
	for i, c := range request.Groups {
		if want := numbase.Group(c.Text, c.Size); got.Groups[i] != want {
			t.Errorf("Group(%q, %d): script says %q, engine says %q", c.Text, c.Size, got.Groups[i], want)
		}
	}
	for i, c := range request.Describes {
		n, _ := new(big.Int).SetString(c.Decimal, 10)
		l, err := numbase.Describe(n, c.Width)
		want := layoutResult{Error: errText(err)}
		if err == nil {
			want.Value = jsLayout{l.Width, l.Bits, l.Unsigned, l.Signed, l.Overflow, l.BigEndian, l.LittleEndian}
		}
		if !reflect.DeepEqual(got.Describes[i], want) {
			t.Errorf("Describe(%s, %d): script says %+v, engine says %+v", c.Decimal, c.Width, got.Describes[i], want)
		}
	}
	for i, c := range request.Applies {
		n, _ := new(big.Int).SetString(c.Decimal, 10)
		r, err := numbase.Apply(n, c.Width, c.Op, c.Amount)
		want := result{Error: errText(err)}
		if err == nil {
			want.Value = r.String()
		}
		if got.Applies[i] != want {
			t.Errorf("Apply(%s, %d, %s, %d): script says %+v, engine says %+v", c.Decimal, c.Width, c.Op, c.Amount, got.Applies[i], want)
		}
	}
	for i, base := range request.Allowed {
		if base < 2 {
			continue
		}
		if want := numbase.Allowed(base); got.Allowed[i] != want {
			t.Errorf("Allowed(%d): script says %q, engine says %q", base, got.Allowed[i], want)
		}
	}
}
