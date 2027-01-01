package linetoolkit

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/linetool"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestScriptMatchesEngine(t *testing.T) {
	type testCase struct {
		Input   string           `json:"input"`
		Options linetool.Options `json:"options"`
	}

	rng := rand.New(rand.NewPCG(106, 2027))
	pick := func(list []string) string { return list[rng.IntN(len(list))] }

	sortModes := []linetool.SortMode{
		linetool.SortNone, linetool.SortAsc, linetool.SortDesc,
		linetool.SortNaturalAsc, linetool.SortNaturalDesc,
		linetool.SortLengthAsc, linetool.SortLengthDesc, linetool.SortReverse,
	}
	dedupModes := []linetool.DedupMode{
		linetool.DedupNone, linetool.DedupUniqueFirst,
		linetool.DedupDuplicatesOnly, linetool.DedupUniqueOnly, linetool.DedupFrequency,
	}
	trimModes := []linetool.TrimMode{
		linetool.TrimNone, linetool.TrimBoth, linetool.TrimLeading, linetool.TrimTrailing,
	}
	filterModes := []linetool.FilterMode{
		linetool.FilterNone, linetool.FilterKeep, linetool.FilterRemove,
	}
	numberModes := []linetool.NumberMode{
		linetool.NumberNone, linetool.NumberDot, linetool.NumberColon, linetool.NumberTab, linetool.NumberPadded,
	}
	sampleLines := []string{
		"item1", "item2", "item10", "item02", "Item2", "  apple  ", "\tbanana\t",
		"", "   ", "café", "CAFÉ", "català", "αβγ", "ΑΒΓ", "z9", "z100", "a,b,c", "err: 404", "ok: 200",
	}
	patterns := []string{"", "item", "^item\\d+$", "caf", "[unclosed", "(bad", "err|ok"}

	var cases []testCase
	// Fixed edge cases
	cases = append(cases,
		testCase{"", linetool.DefaultOptions()},
		testCase{"a\r\nb\r\nc\r\n", linetool.DefaultOptions()},
		testCase{"a, b, c", linetool.Options{SplitDelimiter: ",", Trim: linetool.TrimBoth, NumberMode: linetool.NumberPadded, NumberStart: 1, JoinLines: true, JoinDelimiter: " | "}},
		testCase{"x\ny", linetool.Options{FilterMode: linetool.FilterKeep, FilterPattern: "[broken", FilterRegex: true}},
	)
	for range 300 {
		var b strings.Builder
		n := rng.IntN(10)
		for i := range n {
			if i > 0 {
				b.WriteString(pick([]string{"\n", "\r\n", "\r"}))
			}
			b.WriteString(pick(sampleLines))
		}
		if rng.IntN(2) == 0 && n > 0 {
			b.WriteByte('\n')
		}
		opts := linetool.Options{
			SplitDelimiter:   pick([]string{"", "", "", ","}),
			Trim:             trimModes[rng.IntN(len(trimModes))],
			RemoveBlank:      rng.IntN(2) == 0,
			FilterMode:       filterModes[rng.IntN(len(filterModes))],
			FilterPattern:    pick(patterns),
			FilterRegex:      rng.IntN(2) == 0,
			FilterIgnoreCase: rng.IntN(2) == 0,
			Sort:             sortModes[rng.IntN(len(sortModes))],
			Dedup:            dedupModes[rng.IntN(len(dedupModes))],
			IgnoreCase:       rng.IntN(2) == 0,
			Prefix:           pick([]string{"", "", "- ", "["}),
			Suffix:           pick([]string{"", "", ";", "]"}),
			NumberMode:       numberModes[rng.IntN(len(numberModes))],
			NumberStart:      rng.IntN(5) - 1,
			JoinLines:        rng.IntN(4) == 0,
			JoinDelimiter:    pick([]string{", ", " | ", ""}),
		}
		cases = append(cases, testCase{Input: b.String(), Options: opts})
	}

	naturalPairs := [][2]string{
		{"item2", "item10"},
		{"item02", "item2"},
		{"v1.2.3", "v1.10.0"},
		{"a", "a1"},
		{"100", "20"},
		{"é1", "é2"},
		{"", "0"},
		{"99999999999999999999", "100000000000000000000"},
	}

	req := struct {
		Cases   []testCase  `json:"cases"`
		Natural [][2]string `json:"natural"`
	}{Cases: cases, Natural: naturalPairs}

	var got struct {
		Results []struct {
			Result *linetool.Result `json:"result"`
			Error  string           `json:"error"`
		} `json:"results"`
		Natural []int `json:"natural"`
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	errCount := 0
	for i, tc := range cases {
		want, err := linetool.Transform(tc.Input, tc.Options)
		js := got.Results[i]
		if err != nil {
			errCount++
			if js.Error == "" {
				t.Errorf("case %d: Go returned error %q, JS succeeded", i, err)
			}
			continue
		}
		if js.Error != "" || js.Result == nil {
			t.Errorf("case %d: JS returned error %q, Go succeeded", i, js.Error)
			continue
		}
		wantJSON, _ := json.Marshal(want)
		gotJSON, _ := json.Marshal(js.Result)
		if !bytes.Equal(wantJSON, gotJSON) {
			t.Errorf("case %d differs:\nopts: %+v\ninput: %q\nGo: %s\nJS: %s", i, tc.Options, tc.Input, wantJSON, gotJSON)
		}
	}
	if errCount == 0 {
		t.Error("expected at least one invalid-regex error case")
	}

	for i, pair := range naturalPairs {
		want := linetool.CompareNatural(pair[0], pair[1])
		if got.Natural[i] != want {
			t.Errorf("compareNatural(%q, %q): JS=%d, Go=%d", pair[0], pair[1], got.Natural[i], want)
		}
	}
}
