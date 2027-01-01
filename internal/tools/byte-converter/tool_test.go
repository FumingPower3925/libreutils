package byteconverter

import (
	"bytes"
	"math/big"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/datasize"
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
	for _, want := range []string{"bc-size", "bc-unit", "bc-body", "bc-gap-body", "bc-speed", "bc-eff", "bc-time", "bc-times-body", "bc-copy-all", "Nothing is sent"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "parseFloat("} {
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
	for i, s := range speeds {
		if !bytes.Contains(Tool.Script, []byte("'"+s+"'")) {
			t.Errorf("the speed %q (button %d) is not in the script", s, i)
		}
	}
}

type result[T any] struct {
	Value T      `json:"value"`
	Error string `json:"error"`
}

type jsRow struct {
	Unit  string `json:"unit"`
	Group string `json:"group"`
	Value string `json:"value"`
}

type parsed struct {
	Bits string  `json:"bits"`
	Rows []jsRow `json:"rows"`
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestScriptMatchesEngine(t *testing.T) {
	type parseCase struct {
		Text     string `json:"text"`
		Fallback string `json:"fallback"`
	}
	type timeCase struct {
		Size       string `json:"size"`
		Rate       string `json:"rate"`
		Efficiency string `json:"efficiency"`
	}
	var request struct {
		Parses       []parseCase `json:"parses"`
		Rates        []string    `json:"rates"`
		Efficiencies []string    `json:"efficiencies"`
		Times        []timeCase  `json:"times"`
		Gaps         []int       `json:"gaps"`
		UnitParses   []string    `json:"unitParses"`
	}
	sizes := []string{
		"", "  ", "1", "1 B", "1B", "1 KB", "1 kB", "1 kb", "1 Kb", "1 MB", "1 mb", "1 Mb", "1 GiB", "1 GIB", "1.5 GB", ".5 KiB", "5. b", "0", "0 TB", "0.000001 B",
		"-1", "-1 MB", "abc", "MB", ".", "1.2.3", "1,5 GB", "1_000 B", "5 GBB", "5 bytes", "5 byte", "3 bits", "3 bit", "12345678901234567890 PiB", "0.3 Gb",
		"1 PB", "1 PiB", "999 b", "1000 b", "  2.50   TiB  ", "100Mb", "1e3 B", strings.Repeat("9", 100) + " B", strings.Repeat("9", 101) + " B",
		"0.1 B", "1 Tb", "7 KiB", "123.456789 MB",
	}
	for _, s := range sizes {
		for _, fallback := range []string{"", "MB", "Gb"} {
			request.Parses = append(request.Parses, parseCase{s, fallback})
		}
	}
	request.Rates = []string{"", "100 Mbps", "1 Gbps", "10Gbps", "100 mbps", "56 kbps", "56 Kbps", "12.5 MB/s", "1 MiB/s", "8 bps", "1 Bps", "0 Mbps", "-1 Mbps", "100", "100 Mb",
		"100 ps", "100 Xbps", "fast", "1,5 Gbps", "1 TB/s", "1 tbps", "40 Gbps", "2.5 Gbps", "5 mb/s", "1 GiB/s"}
	request.Efficiencies = []string{"", " ", "100", "100%", "95 %", "87.5", "1", "0", "0%", "101", "abc", "-5", "5 MB", "0.001", "99.999", "1,5"}
	for _, size := range []string{"1 GB", "1 GiB", "1 TB", "1 MB", "1 b", "0", "100 PB", "700 MB", "4.7 GB", "3 KiB", "1 PiB", "1234.5678 MB"} {
		for _, rate := range []string{"10 Mbps", "100 Mbps", "1 Gbps", "10 Gbps", "56 kbps", "1 Tbps", "1 MB/s"} {
			for _, eff := range []string{"100", "50", "87.5", "1"} {
				request.Times = append(request.Times, timeCase{size, rate, eff})
			}
		}
	}
	request.Times = append(request.Times, timeCase{"1 GB", "0 Mbps", "100"}, timeCase{"1 GB", "1 Gbps", "0"}, timeCase{"x", "1 Gbps", "100"})
	request.Gaps = []int{1, 2, 3, 4, 5, 6, 8}
	for _, u := range datasize.Units {
		request.UnitParses = append(request.UnitParses, u.Name)
	}
	request.UnitParses = append(request.UnitParses, "kB", "kb", "byte", "bytes", "bit", "bits", "mb", "gb", "tb", "pb", "Pb", "KIB", "", "MBps")

	var got struct {
		Parses       []result[parsed] `json:"parses"`
		Rates        []result[string] `json:"rates"`
		Efficiencies []result[string] `json:"efficiencies"`
		Times        []result[string] `json:"times"`
		Gaps         []string         `json:"gaps"`
		Units        []struct {
			Name  string `json:"name"`
			Group string `json:"group"`
			Level int    `json:"level"`
			Bytes string `json:"bytes"`
		} `json:"units"`
		UnitParses []result[string] `json:"unitParses"`
	}
	jstest.Run(t, "testdata/parity.mjs", request, &got)

	for i, c := range request.Parses {
		s, err := datasize.Parse(c.Text, c.Fallback)
		want := result[parsed]{Error: errText(err)}
		if err == nil {
			want.Value.Bits = s.Bits.String()
			for _, r := range s.Convert() {
				want.Value.Rows = append(want.Value.Rows, jsRow{r.Unit, r.Group, r.Value})
			}
		}
		if !reflect.DeepEqual(got.Parses[i], want) {
			t.Errorf("Parse(%.40q, %q): script says %+v, engine says %+v", c.Text, c.Fallback, got.Parses[i], want)
		}
	}
	for i, text := range request.Rates {
		r, err := datasize.ParseRate(text)
		want := result[string]{Error: errText(err)}
		if err == nil {
			want.Value = r.String()
		}
		if got.Rates[i] != want {
			t.Errorf("ParseRate(%q): script says %+v, engine says %+v", text, got.Rates[i], want)
		}
	}
	for i, text := range request.Efficiencies {
		r, err := datasize.ParseEfficiency(text)
		want := result[string]{Error: errText(err)}
		if err == nil {
			want.Value = r.String()
		}
		if got.Efficiencies[i] != want {
			t.Errorf("ParseEfficiency(%q): script says %+v, engine says %+v", text, got.Efficiencies[i], want)
		}
	}
	for i, c := range request.Times {
		want := result[string]{}
		s, err := datasize.Parse(c.Size, "B")
		if err == nil {
			rate, rateErr := datasize.ParseRate(c.Rate)
			err = rateErr
			if err == nil {
				var eff *big.Rat
				if eff, err = datasize.ParseEfficiency(c.Efficiency); err == nil {
					want.Value = datasize.Duration(datasize.TransferSeconds(s, rate, eff))
				}
			}
		}
		want.Error = errText(err)
		if got.Times[i] != want {
			t.Errorf("transfer of %s at %s, %s%%: script says %+v, engine says %+v", c.Size, c.Rate, c.Efficiency, got.Times[i], want)
		}
	}
	for i, level := range request.Gaps {
		if want := datasize.Gap(level); got.Gaps[i] != want {
			t.Errorf("Gap(%d): script says %s, engine says %s", level, got.Gaps[i], want)
		}
	}
	if len(got.Units) != len(datasize.Units) {
		t.Fatalf("the script has %d units, the engine %d", len(got.Units), len(datasize.Units))
	}
	for i, u := range datasize.Units {
		j := got.Units[i]
		if j.Name != u.Name || j.Group != u.Group || j.Level != u.Level || j.Bytes != u.Bytes() {
			t.Errorf("unit %d: script says %+v, engine says %s %s %d %s", i, j, u.Name, u.Group, u.Level, u.Bytes())
		}
	}
	for i, name := range request.UnitParses {
		u, err := datasize.ParseUnit(name)
		want := result[string]{Error: errText(err)}
		if err == nil {
			want.Value = u.Name
		}
		if got.UnitParses[i] != want {
			t.Errorf("ParseUnit(%q): script says %+v, engine says %+v", name, got.UnitParses[i], want)
		}
	}
}
