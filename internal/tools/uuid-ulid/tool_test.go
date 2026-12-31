package uuidulidtool

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/uuidulid"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPageAndScriptAgreeOnIDsAndCSP(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, match := range regexp.MustCompile(`\$\('#([a-z0-9-]+)'\)`).FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("script looks for #%s, which the page does not define", match[1])
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("script uses forbidden pattern %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("rendered page contains an inline style attribute")
	}
}

type jsResult[T any] struct {
	Value *T      `json:"value"`
	Error *string `json:"error"`
}

// TestScriptMatchesEngine proves that tool.js and pkg/tools/uuidulid agree on
// constants, RFC 9562 vectors, v5 SHA-1 hashing, monotonic v7/ULID generation,
// timestamp extraction, lossless UUID<->ULID conversion, formatting, byte layout,
// batch serialization and invalid input rejection.
func TestScriptMatchesEngine(t *testing.T) {
	inspectInputs := []string{
		"",
		"   ",
		"00000000-0000-0000-0000-000000000000",
		"ffffffff-ffff-ffff-ffff-ffffffffffff",
		"C232AB00-9414-11EC-B3C8-9F6BDECED846",          // v1
		"5df41881-3aed-3515-88a7-2f4a814cf09e",          // v3
		"919108f7-52d1-4320-9bac-f847db4148a8",          // v4
		"2ed6657d-e927-568b-95e1-2665a8aea6a2",          // v5
		"1EC9414C-232A-6B00-B3C8-9F6BDECED846",          // v6
		"017F22E2-79B0-7CC3-98C4-DC0C0C07398F",          // v7
		"2489E9AD-2EE2-8E00-8EC9-32D5F69181C0",          // v8
		"00000000-0000-1000-8000-000000000000",          // v1 epoch 1582-10-15
		"00000000-0000-4000-0000-000000000001",          // NCS variant
		"00000000-0000-4000-c000-000000000001",          // Microsoft variant
		"00000000-0000-4000-e000-000000000001",          // Reserved variant
		"017f22e279b07cc398c4dc0c0c07398f",              // compact hex
		"urn:uuid:017f22e2-79b0-7cc3-98c4-dc0c0c07398f", // URN
		"{017F22E2-79B0-7CC3-98C4-DC0C0C07398F}",        // braced
		"01ARZ3NDEKTSV4RRFFQ69G5FAV",                    // ULID
		"01arz3ndektsv4rrffq69g5fav",                    // lowercase ULID
		"01ARYZ6S41TSV4RRFFQ69G5FAV",                    // ULID 2
		"00000000000000000000000000",                    // min ULID
		"7ZZZZZZZZZZZZZZZZZZZZZZZZZ",                    // max ULID (year 10889)
		"80000000000000000000000000",                    // overflow ULID
		"01ARZ3NDEKTSV4RRFFQ69G5FAI",                    // invalid char I
		"01ARZ3NDEKTSV4RRFFQ69G5FAL",                    // invalid char L
		"01ARZ3NDEKTSV4RRFFQ69G5FAO",                    // invalid char O
		"01ARZ3NDEKTSV4RRFFQ69G5FAU",                    // invalid char U
		"not-a-valid-identifier",
		"017f22e2-79b0-7cc3-98c4-dc0c0c07398g",
		"{017f22e2-79b0-7cc3-98c4-dc0c0c07398f",
		"urn:uuid:017f22e279b07cc398c4dc0c0c07398f",
	}

	type formatCase struct {
		UUID      string `json:"uuid"`
		Style     string `json:"style"`
		Uppercase bool   `json:"uppercase"`
	}
	var formatCases []formatCase
	for _, style := range []string{"plain", "compact", "urn", "braces", "invalid"} {
		for _, upper := range []bool{false, true} {
			formatCases = append(formatCases, formatCase{
				UUID:      "017f22e2-79b0-7cc3-98c4-dc0c0c07398f",
				Style:     style,
				Uppercase: upper,
			})
		}
	}

	type v5Case struct {
		Namespace string `json:"namespace"`
		Name      string `json:"name"`
	}
	v5Cases := []v5Case{
		{uuidulid.NamespaceDNS.String(), "www.example.com"},
		{uuidulid.NamespaceDNS.String(), "python.org"},
		{uuidulid.NamespaceURL.String(), "https://libreutils.org/tools/uuid-ulid/"},
		{uuidulid.NamespaceOID.String(), "1.3.6.1.4.1"},
		{uuidulid.NamespaceX500.String(), "CN=LibreUtils,O=Open"},
		{uuidulid.NamespaceDNS.String(), ""},
		{uuidulid.NamespaceDNS.String(), "café-🚀-unicode"},
		// Exercise SHA-1 multi-block padding boundaries (16-byte ns + name).
		{uuidulid.NamespaceDNS.String(), strings.Repeat("a", 39)},
		{uuidulid.NamespaceDNS.String(), strings.Repeat("a", 40)},
		{uuidulid.NamespaceDNS.String(), strings.Repeat("a", 47)},
		{uuidulid.NamespaceDNS.String(), strings.Repeat("a", 48)},
		{uuidulid.NamespaceDNS.String(), strings.Repeat("a", 120)},
		{"not-a-namespace", "example"},
	}

	uuidToUlidInputs := []string{
		"00000000-0000-0000-0000-000000000000",
		"ffffffff-ffff-ffff-ffff-ffffffffffff",
		"017f22e2-79b0-7cc3-98c4-dc0c0c07398f",
		"6ba7b810-9dad-11d1-80b4-00c04fd430c8",
		"bad",
	}
	ulidToUuidInputs := []string{
		"00000000000000000000000000",
		"7ZZZZZZZZZZZZZZZZZZZZZZZZZ",
		"01ARZ3NDEKTSV4RRFFQ69G5FAV",
		"80000000000000000000000000",
	}

	type batchCase struct {
		Items  []string `json:"items"`
		Format string   `json:"format"`
	}
	batchCases := []batchCase{
		{[]string{"017f22e2-79b0-7cc3-98c4-dc0c0c07398f", "2ed6657d-e927-568b-95e1-2665a8aea6a2"}, "newline"},
		{[]string{"017f22e2-79b0-7cc3-98c4-dc0c0c07398f", "2ed6657d-e927-568b-95e1-2665a8aea6a2"}, "json"},
		{[]string{"017f22e2-79b0-7cc3-98c4-dc0c0c07398f", "2ed6657d-e927-568b-95e1-2665a8aea6a2"}, "csv"},
		{[]string{}, "json"},
		{[]string{"a,b"}, "csv"},
		{[]string{"x"}, "unknown"},
	}

	const fixedMs int64 = 1735689600123
	monotonicTimes := make([]int64, 52)
	for i := range 50 {
		monotonicTimes[i] = fixedMs
	}
	monotonicTimes[50] = fixedMs - 1000 // clock rollback
	monotonicTimes[51] = fixedMs + 5000 // clock advance

	var got struct {
		Alphabet       string            `json:"alphabet"`
		MaxTimestampMs int64             `json:"maxTimestampMs"`
		Limits         map[string]int    `json:"limits"`
		Namespaces     map[string]string `json:"namespaces"`
		Kinds          []struct{ ID, Label string }
		Styles         []struct{ ID, Label string }
		ExportFormats  []struct{ ID, Label string }
		MonotonicV7    []string
		MonotonicULID  []string
		V4Samples      []string
		Inspected      []jsResult[uuidulid.Info]
		Formatted      []jsResult[string]
		V5s            []jsResult[string]
		UUIDToULID     []jsResult[string]
		ULIDToUUID     []jsResult[string]
		Batches        []jsResult[string]
	}

	jstest.Run(t, "testdata/parity.mjs", map[string]any{
		"inspectInputs":      inspectInputs,
		"formatCases":        formatCases,
		"v5Cases":            v5Cases,
		"uuidToUlid":         uuidToUlidInputs,
		"ulidToUuid":         ulidToUuidInputs,
		"batchCases":         batchCases,
		"monotonicV7Times":   monotonicTimes,
		"monotonicULIDTimes": monotonicTimes,
		"v4Count":            24,
	}, &got)

	// Constants and options parity.
	if got.Alphabet != uuidulid.CrockfordAlphabet {
		t.Errorf("alphabet = %q, want %q", got.Alphabet, uuidulid.CrockfordAlphabet)
	}
	if got.MaxTimestampMs != uuidulid.MaxTimestampMs {
		t.Errorf("maxTimestampMs = %d, want %d", got.MaxTimestampMs, uuidulid.MaxTimestampMs)
	}
	if got.Limits["minQuantity"] != uuidulid.MinQuantity || got.Limits["maxQuantity"] != uuidulid.MaxQuantity || got.Limits["defaultQuantity"] != uuidulid.DefaultQuantity {
		t.Errorf("limits = %+v", got.Limits)
	}
	for _, ns := range uuidulid.Namespaces() {
		if got.Namespaces[ns.ID] != ns.UUID {
			t.Errorf("namespace %s = %q, want %q", ns.ID, got.Namespaces[ns.ID], ns.UUID)
		}
	}
	checkOptions(t, "kinds", got.Kinds, uuidulid.Kinds())
	checkOptions(t, "styles", got.Styles, uuidulid.Styles())
	checkOptions(t, "exportFormats", got.ExportFormats, uuidulid.ExportFormats())

	// Inspect parity across every valid and invalid input.
	for i, input := range inspectInputs {
		want, wantErr := uuidulid.Inspect(input)
		res := got.Inspected[i]
		if (wantErr != nil) != (res.Error != nil) {
			t.Errorf("inspect(%q): Go err=%v, JS err=%v", input, wantErr, res.Error)
			continue
		}
		if wantErr != nil {
			continue
		}
		wantJSON, _ := json.Marshal(want)
		gotJSON, _ := json.Marshal(res.Value)
		if !bytes.Equal(wantJSON, gotJSON) {
			t.Errorf("inspect(%q) differs:\n  JS: %s\n  Go: %s", input, gotJSON, wantJSON)
		}
	}

	// Formatting parity.
	for i, tc := range formatCases {
		b, _, _ := uuidulid.ParseUUID(tc.UUID)
		want, wantErr := uuidulid.FormatUUID(b, uuidulid.FormatOptions{Style: tc.Style, Uppercase: tc.Uppercase})
		res := got.Formatted[i]
		if (wantErr != nil) != (res.Error != nil) || (wantErr == nil && *res.Value != want) {
			t.Errorf("format(%+v): Go=(%q, %v), JS=%+v", tc, want, wantErr, res)
		}
	}

	// UUID v5 SHA-1 parity.
	for i, tc := range v5Cases {
		nsBytes, _, nsErr := uuidulid.ParseUUID(tc.Namespace)
		res := got.V5s[i]
		if (nsErr != nil) != (res.Error != nil) {
			t.Errorf("v5(%+v): Go err=%v, JS err=%v", tc, nsErr, res.Error)
			continue
		}
		if nsErr != nil {
			continue
		}
		want := uuidulid.GenerateV5(nsBytes, tc.Name).String()
		if *res.Value != want {
			t.Errorf("v5(%q, len=%d): JS=%q, Go=%q", tc.Namespace, len(tc.Name), *res.Value, want)
		}
	}

	// UUID <-> ULID conversions.
	for i, in := range uuidToUlidInputs {
		want, wantErr := uuidulid.UUIDToULID(in)
		res := got.UUIDToULID[i]
		if (wantErr != nil) != (res.Error != nil) || (wantErr == nil && *res.Value != want) {
			t.Errorf("uuidToULID(%q): Go=(%q, %v), JS=%+v", in, want, wantErr, res)
		}
	}
	for i, in := range ulidToUuidInputs {
		want, wantErr := uuidulid.ULIDToUUID(in)
		res := got.ULIDToUUID[i]
		if (wantErr != nil) != (res.Error != nil) || (wantErr == nil && *res.Value != want) {
			t.Errorf("ulidToUUID(%q): Go=(%q, %v), JS=%+v", in, want, wantErr, res)
		}
	}

	// Batch serialization parity.
	for i, tc := range batchCases {
		want, wantErr := uuidulid.FormatBatch(tc.Items, tc.Format)
		res := got.Batches[i]
		if (wantErr != nil) != (res.Error != nil) || (wantErr == nil && *res.Value != want) {
			t.Errorf("formatBatch(%+v): Go=(%q, %v), JS=%+v", tc, want, wantErr, res)
		}
	}

	// JS v4 samples validate as RFC 9562 v4 and are distinct.
	seenV4 := map[string]bool{}
	for _, s := range got.V4Samples {
		info, err := uuidulid.Inspect(s)
		if err != nil || info.Type != "UUID v4" || info.Variant != "RFC 9562 / RFC 4122" {
			t.Errorf("JS v4 sample %q invalid: %+v, err=%v", s, info, err)
		}
		if seenV4[s] {
			t.Errorf("duplicate JS v4 sample %q", s)
		}
		seenV4[s] = true
	}

	// JS monotonic v7 & ULID streams validate in Go and remain strictly increasing.
	for i, s := range got.MonotonicV7 {
		info, err := uuidulid.Inspect(s)
		if err != nil || info.Type != "UUID v7" || info.Variant != "RFC 9562 / RFC 4122" {
			t.Fatalf("JS v7[%d] %q invalid: %+v, err=%v", i, s, info, err)
		}
		if i > 0 && s <= got.MonotonicV7[i-1] {
			t.Fatalf("JS v7 not strictly monotonic at %d: %s <= %s", i, s, got.MonotonicV7[i-1])
		}
	}
	if !slices.IsSorted(got.MonotonicV7) {
		t.Error("JS v7 list is not sorted")
	}

	for i, s := range got.MonotonicULID {
		info, err := uuidulid.Inspect(s)
		if err != nil || info.Type != "ULID" {
			t.Fatalf("JS ULID[%d] %q invalid: %+v, err=%v", i, s, info, err)
		}
		if i > 0 && s <= got.MonotonicULID[i-1] {
			t.Fatalf("JS ULID not strictly monotonic at %d: %s <= %s", i, s, got.MonotonicULID[i-1])
		}
	}
}

func checkOptions(t *testing.T, name string, got []struct{ ID, Label string }, want []uuidulid.Option) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: JS has %d options, Go has %d", name, len(got), len(want))
	}
	for i := range want {
		if got[i].ID != want[i].ID || got[i].Label != want[i].Label {
			t.Errorf("%s[%d]: JS=%+v, Go=%+v", name, i, got[i], want[i])
		}
	}
}
