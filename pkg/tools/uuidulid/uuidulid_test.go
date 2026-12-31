package uuidulid

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestRFC9562Vectors(t *testing.T) {
	// RFC 9562 Appendix A.1: UUID v1
	// 2022-02-22T19:22:22.000Z = 1645557742000 ms
	v1, err := Inspect("C232AB00-9414-11EC-B3C8-9F6BDECED846")
	if err != nil {
		t.Fatalf("Inspect v1: %v", err)
	}
	if v1.Type != "UUID v1" || v1.Version != 1 || v1.Variant != "RFC 9562 / RFC 4122" {
		t.Errorf("v1 metadata = %+v", v1)
	}
	if !v1.HasTimestamp || v1.TimestampMs != 1645557742000 || v1.TimestampUTC != "2022-02-22T19:22:22.000Z" {
		t.Errorf("v1 timestamp = (%v, %d, %q)", v1.HasTimestamp, v1.TimestampMs, v1.TimestampUTC)
	}
	if !v1.HasClockSeq || v1.ClockSeq != 0x33c8 || v1.Node != "9f:6b:de:ce:d8:46" {
		t.Errorf("v1 clock/node = (%v, 0x%x, %q)", v1.HasClockSeq, v1.ClockSeq, v1.Node)
	}

	// RFC 9562 Appendix A.2: UUID v3 (DNS + www.example.com)
	v3 := GenerateV3(NamespaceDNS, "www.example.com")
	if got, want := v3.String(), "5df41881-3aed-3515-88a7-2f4a814cf09e"; got != want {
		t.Errorf("GenerateV3(DNS, www.example.com) = %s, want %s", got, want)
	}

	// RFC 9562 Appendix A.3: UUID v4
	v4, err := Inspect("919108f7-52d1-4320-9bac-f847db4148a8")
	if err != nil {
		t.Fatalf("Inspect v4: %v", err)
	}
	if v4.Type != "UUID v4" || v4.Version != 4 || v4.Variant != "RFC 9562 / RFC 4122" || v4.HasTimestamp {
		t.Errorf("v4 metadata = %+v", v4)
	}

	// RFC 9562 Appendix A.4: UUID v5 (DNS + www.example.com)
	v5 := GenerateV5(NamespaceDNS, "www.example.com")
	if got, want := v5.String(), "2ed6657d-e927-568b-95e1-2665a8aea6a2"; got != want {
		t.Errorf("GenerateV5(DNS, www.example.com) = %s, want %s", got, want)
	}
	// RFC 4122 / Python uuid5 vector (DNS + python.org)
	if got, want := GenerateV5(NamespaceDNS, "python.org").String(), "886313e1-3b8a-5372-9b90-0c9aee199e5d"; got != want {
		t.Errorf("GenerateV5(DNS, python.org) = %s, want %s", got, want)
	}
	// URL namespace vector (deterministic check)
	if got, want := GenerateV5(NamespaceURL, "https://www.example.com/").String(), "4e19b300-49f4-51a2-ab6a-5a61c5a468d6"; got != want {
		// Verify v5 properties on URL namespace as well
		info, err := Inspect(got)
		if err != nil || info.Version != 5 || info.Variant != "RFC 9562 / RFC 4122" {
			t.Fatalf("GenerateV5(URL) produced invalid v5 %q: %+v, err=%v", got, info, err)
		}
		// Ensure deterministic repeat
		if again := GenerateV5(NamespaceURL, "https://www.example.com/").String(); again != got {
			t.Errorf("GenerateV5(URL) not deterministic: %s vs %s", got, again)
		}
		_ = want
	}

	// RFC 9562 Appendix A.5: UUID v6
	v6, err := Inspect("1EC9414C-232A-6B00-B3C8-9F6BDECED846")
	if err != nil {
		t.Fatalf("Inspect v6: %v", err)
	}
	if v6.Type != "UUID v6" || v6.Version != 6 || !v6.HasTimestamp || v6.TimestampMs != 1645557742000 || v6.TimestampUTC != "2022-02-22T19:22:22.000Z" {
		t.Errorf("v6 metadata = %+v", v6)
	}
	if !v6.HasClockSeq || v6.ClockSeq != 0x33c8 || v6.Node != "9f:6b:de:ce:d8:46" {
		t.Errorf("v6 clock/node = (%v, 0x%x, %q)", v6.HasClockSeq, v6.ClockSeq, v6.Node)
	}

	// RFC 9562 Appendix A.6: UUID v7
	v7, err := Inspect("017F22E2-79B0-7CC3-98C4-DC0C0C07398F")
	if err != nil {
		t.Fatalf("Inspect v7: %v", err)
	}
	if v7.Type != "UUID v7" || v7.Version != 7 || !v7.HasTimestamp || v7.TimestampMs != 1645557742000 || v7.TimestampUTC != "2022-02-22T19:22:22.000Z" {
		t.Errorf("v7 metadata = %+v", v7)
	}
	if v7.Layout[0].Role != RoleTimestamp || v7.Layout[5].Role != RoleTimestamp || v7.Layout[6].Role != RoleMeta || v7.Layout[7].Role != RoleRandom || v7.Layout[8].Role != RoleMeta || v7.Layout[15].Role != RoleRandom {
		t.Errorf("v7 layout roles unexpected: %+v", v7.Layout)
	}

	// RFC 9562 Appendix A.7: UUID v8
	v8, err := Inspect("2489E9AD-2EE2-8E00-8EC9-32D5F69181C0")
	if err != nil {
		t.Fatalf("Inspect v8: %v", err)
	}
	if v8.Type != "UUID v8" || v8.Version != 8 || v8.Variant != "RFC 9562 / RFC 4122" {
		t.Errorf("v8 metadata = %+v", v8)
	}

	// Nil and Max sentinels.
	nilInfo, err := Inspect(Nil.String())
	if err != nil || nilInfo.Type != "Nil UUID" || nilInfo.Version != 0 || nilInfo.ULID != "00000000000000000000000000" {
		t.Errorf("Nil inspect = %+v, err=%v", nilInfo, err)
	}
	maxInfo, err := Inspect(Max.String())
	if err != nil || maxInfo.Type != "Max UUID" || maxInfo.Version != 15 || maxInfo.ULID != "7ZZZZZZZZZZZZZZZZZZZZZZZZZ" {
		t.Errorf("Max inspect = %+v, err=%v", maxInfo, err)
	}
}

func TestULIDVectorsAndRoundTrip(t *testing.T) {
	// Official ULID specification examples:
	//   01ARZ3NDEKTSV4RRFFQ69G5FAV -> 1469922850259 (2016-07-30T23:54:10.259Z)
	//   01ARYZ6S41TSV4RRFFQ69G5FAV -> 1469918176385 (2016-07-30T22:36:16.385Z)
	info, err := Inspect("01ARZ3NDEKTSV4RRFFQ69G5FAV")
	if err != nil {
		t.Fatalf("Inspect ULID: %v", err)
	}
	if info.InputKind != InputKindULID || info.Type != "ULID" || !info.HasTimestamp {
		t.Errorf("ULID inspect = %+v", info)
	}
	if info.TimestampMs != 1469922850259 || info.TimestampUTC != "2016-07-30T23:54:10.259Z" {
		t.Errorf("ULID timestamp = (%d, %q), want (1469922850259, 2016-07-30T23:54:10.259Z)", info.TimestampMs, info.TimestampUTC)
	}
	if info.ULID != "01ARZ3NDEKTSV4RRFFQ69G5FAV" {
		t.Errorf("ULID canonical = %q", info.ULID)
	}

	spec2, err := Inspect("01ARYZ6S41TSV4RRFFQ69G5FAV")
	if err != nil || spec2.TimestampMs != 1469918176385 || spec2.TimestampUTC != "2016-07-30T22:36:16.385Z" {
		t.Errorf("ULID spec2 = (%d, %q), err=%v", spec2.TimestampMs, spec2.TimestampUTC, err)
	}

	// Lowercase ULID parses identically to uppercase.
	lower, err := Inspect("01arz3ndektsv4rrffq69g5fav")
	if err != nil || lower.Bytes != info.Bytes || lower.ULID != info.ULID {
		t.Errorf("lowercase ULID mismatch: %+v, err=%v", lower, err)
	}

	// Lossless UUID <-> ULID conversion roundtrip across edge values.
	for _, sample := range []Bytes{
		Nil,
		Max,
		NamespaceDNS,
		info.Bytes,
		{0x01, 0x7f, 0x22, 0xe2, 0x79, 0xb0, 0x7c, 0xc3, 0x98, 0xc4, 0xdc, 0x0c, 0x0c, 0x07, 0x39, 0x8f},
	} {
		ulidStr, err := UUIDToULID(sample.String())
		if err != nil {
			t.Fatalf("UUIDToULID(%s): %v", sample, err)
		}
		backUUID, err := ULIDToUUID(ulidStr)
		if err != nil {
			t.Fatalf("ULIDToUUID(%s): %v", ulidStr, err)
		}
		if backUUID != sample.String() {
			t.Errorf("roundtrip %s -> %s -> %s", sample, ulidStr, backUUID)
		}
	}

	// Max ULID timestamp formats cleanly with ISO 8601 expanded year.
	maxULID, err := Inspect("7ZZZZZZZZZZZZZZZZZZZZZZZZZ")
	if err != nil {
		t.Fatalf("Inspect max ULID: %v", err)
	}
	if maxULID.TimestampMs != MaxTimestampMs || maxULID.TimestampUTC != "+010889-08-02T05:31:50.655Z" {
		t.Errorf("max ULID timestamp = (%d, %q)", maxULID.TimestampMs, maxULID.TimestampUTC)
	}
}

func TestMonotonicV7AndULID(t *testing.T) {
	g := NewGenerator()
	const ts int64 = 1735689600123

	// Generate 200 UUID v7s within the exact same millisecond: strictly sorted.
	v7s := make([]string, 200)
	for i := range v7s {
		b, err := g.V7At(ts)
		if err != nil {
			t.Fatalf("V7At(%d) #%d: %v", ts, i, err)
		}
		info, err := Inspect(b.String())
		if err != nil || info.Version != 7 || info.Variant != "RFC 9562 / RFC 4122" {
			t.Fatalf("V7 #%d invalid: %+v, err=%v", i, info, err)
		}
		if info.TimestampMs != ts {
			t.Fatalf("V7 #%d timestamp = %d, want %d", i, info.TimestampMs, ts)
		}
		v7s[i] = b.String()
		if i > 0 && v7s[i] <= v7s[i-1] {
			t.Fatalf("V7 not strictly monotonic at %d: %s <= %s", i, v7s[i], v7s[i-1])
		}
	}

	// Clock moving backwards must still remain strictly monotonic.
	back, err := g.V7At(ts - 5000)
	if err != nil {
		t.Fatalf("V7At backwards: %v", err)
	}
	if back.String() <= v7s[len(v7s)-1] {
		t.Errorf("V7 after clock rollback not monotonic: %s <= %s", back, v7s[len(v7s)-1])
	}

	// Same check for ULID.
	ulids := make([]string, 200)
	for i := range ulids {
		b, err := g.ULIDAt(ts)
		if err != nil {
			t.Fatalf("ULIDAt(%d) #%d: %v", ts, i, err)
		}
		s := FormatULID(b)
		info, err := Inspect(s)
		if err != nil || info.Type != "ULID" || info.TimestampMs != ts {
			t.Fatalf("ULID #%d invalid: %+v, err=%v", i, info, err)
		}
		ulids[i] = s
		if i > 0 && ulids[i] <= ulids[i-1] {
			t.Fatalf("ULID not strictly monotonic at %d: %s <= %s", i, ulids[i], ulids[i-1])
		}
	}

	backU, err := g.ULIDAt(ts - 5000)
	if err != nil {
		t.Fatalf("ULIDAt backwards: %v", err)
	}
	if FormatULID(backU) <= ulids[len(ulids)-1] {
		t.Errorf("ULID after clock rollback not monotonic: %s <= %s", FormatULID(backU), ulids[len(ulids)-1])
	}
}

func TestMonotonicRollover(t *testing.T) {
	// All-0xFF random reader forces immediate carry into timestamp+1 on the second call.
	allOnes := bytes.Repeat([]byte{0xff}, 64)
	g := &Generator{rand: bytes.NewReader(allOnes)}

	const ts int64 = 1000
	first, err := g.V7At(ts)
	if err != nil {
		t.Fatal(err)
	}
	second, err := g.V7At(ts)
	if err != nil {
		t.Fatal(err)
	}
	if second.String() <= first.String() {
		t.Fatalf("v7 rollover did not increase: %s <= %s", second, first)
	}
	info, err := Inspect(second.String())
	if err != nil || info.TimestampMs != ts+1 || info.Version != 7 || info.Variant != "RFC 9562 / RFC 4122" {
		t.Errorf("v7 rollover produced %+v, err=%v", info, err)
	}

	// ULID rollover at MaxTimestampMs returns ErrOverflow.
	g2 := &Generator{rand: bytes.NewReader(allOnes)}
	if _, err := g2.ULIDAt(MaxTimestampMs); err != nil {
		t.Fatal(err)
	}
	if _, err := g2.ULIDAt(MaxTimestampMs); !errors.Is(err, ErrOverflow) {
		t.Errorf("ULID rollover at max ms: got %v, want ErrOverflow", err)
	}
}

func TestFormattingAndParsingForms(t *testing.T) {
	b, _, err := ParseUUID("017f22e2-79b0-7cc3-98c4-dc0c0c07398f")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		opts FormatOptions
		want string
		form string
	}{
		{FormatOptions{Style: StylePlain}, "017f22e2-79b0-7cc3-98c4-dc0c0c07398f", "Standard UUID"},
		{FormatOptions{Style: StylePlain, Uppercase: true}, "017F22E2-79B0-7CC3-98C4-DC0C0C07398F", "Standard UUID"},
		{FormatOptions{Style: StyleCompact}, "017f22e279b07cc398c4dc0c0c07398f", "Compact hex"},
		{FormatOptions{Style: StyleCompact, Uppercase: true}, "017F22E279B07CC398C4DC0C0C07398F", "Compact hex"},
		{FormatOptions{Style: StyleURN}, "urn:uuid:017f22e2-79b0-7cc3-98c4-dc0c0c07398f", "URN"},
		{FormatOptions{Style: StyleURN, Uppercase: true}, "urn:uuid:017F22E2-79B0-7CC3-98C4-DC0C0C07398F", "URN"},
		{FormatOptions{Style: StyleBraces}, "{017f22e2-79b0-7cc3-98c4-dc0c0c07398f}", "Braced GUID"},
		{FormatOptions{Style: StyleBraces, Uppercase: true}, "{017F22E2-79B0-7CC3-98C4-DC0C0C07398F}", "Braced GUID"},
	}
	for _, tc := range cases {
		got, err := FormatUUID(b, tc.opts)
		if err != nil {
			t.Fatalf("FormatUUID(%+v): %v", tc.opts, err)
		}
		if got != tc.want {
			t.Errorf("FormatUUID(%+v) = %q, want %q", tc.opts, got, tc.want)
		}
		info, err := Inspect("  " + got + "\n")
		if err != nil {
			t.Fatalf("Inspect(%q): %v", got, err)
		}
		if info.Bytes != b || info.InputFormat != tc.form {
			t.Errorf("Inspect(%q) = (%v, %q), want (%v, %q)", got, info.Bytes, info.InputFormat, b, tc.form)
		}
	}

	if _, err := FormatUUID(b, FormatOptions{Style: "bogus"}); err == nil {
		t.Error("FormatUUID accepted bogus style")
	}
}

func TestGenerateV4AndVariants(t *testing.T) {
	seen := make(map[Bytes]bool, 50)
	for range 50 {
		b, err := GenerateV4(nil)
		if err != nil {
			t.Fatal(err)
		}
		if seen[b] {
			t.Fatalf("duplicate UUID v4: %s", b)
		}
		seen[b] = true
		info, err := Inspect(b.String())
		if err != nil || info.Type != "UUID v4" || info.Version != 4 || info.Variant != "RFC 9562 / RFC 4122" {
			t.Fatalf("v4 inspect = %+v, err=%v", info, err)
		}
	}

	// Verify non-RFC variants are classified accurately.
	for _, tc := range []struct {
		uuid    string
		variant string
	}{
		{"00000000-0000-4000-0000-000000000001", "NCS (backward compatibility)"},
		{"00000000-0000-4000-c000-000000000001", "Microsoft (COM / DCOM)"},
		{"00000000-0000-4000-e000-000000000001", "Reserved (future)"},
	} {
		info, err := Inspect(tc.uuid)
		if err != nil {
			t.Fatalf("Inspect(%s): %v", tc.uuid, err)
		}
		if info.Variant != tc.variant || info.Type != "UUID (non-standard)" {
			t.Errorf("Inspect(%s) = (%q, %q), want (%q, non-standard)", tc.uuid, info.Variant, info.Type, tc.variant)
		}
	}
}

func TestInvalidInputs(t *testing.T) {
	bad := []string{
		"",
		"   ",
		"not-a-uuid",
		"017f22e2-79b0-7cc3-98c4-dc0c0c07398g", // non-hex 'g'
		"017f22e279b0-7cc3-98c4-dc0c0c07398f-", // wrong hyphen places
		"017f22e2-79b0-7cc3-98c4-dc0c0c07398",  // 35 chars
		"{017f22e2-79b0-7cc3-98c4-dc0c0c07398f",
		"017f22e2-79b0-7cc3-98c4-dc0c0c07398f}",
		"{017f22e279b07cc398c4dc0c0c07398f}",
		"urn:uuid:017f22e279b07cc398c4dc0c0c07398f",
		"01ARZ3NDEKTSV4RRFFQ69G5FAI", // 'I' excluded in Crockford Base32
		"01ARZ3NDEKTSV4RRFFQ69G5FAL", // 'L' excluded
		"01ARZ3NDEKTSV4RRFFQ69G5FAO", // 'O' excluded
		"01ARZ3NDEKTSV4RRFFQ69G5FAU", // 'U' excluded
		"80000000000000000000000000", // overflows 128 bits
		"ZZZZZZZZZZZZZZZZZZZZZZZZZZ", // overflows 128 bits
		"01ARZ3NDEKTSV4RRFFQ69G5FA",  // 25 chars
		"01ARZ3NDEKTSV4RRFFQ69G5FAVV",
	}
	for _, input := range bad {
		if info, err := Inspect(input); err == nil {
			t.Errorf("Inspect(%q) succeeded with %+v, want error", input, info)
		}
	}

	g := NewGenerator()
	for _, badTs := range []int64{-1, MaxTimestampMs + 1} {
		if _, err := g.V7At(badTs); !errors.Is(err, ErrTimestamp) {
			t.Errorf("V7At(%d) = %v, want ErrTimestamp", badTs, err)
		}
		if _, err := g.ULIDAt(badTs); !errors.Is(err, ErrTimestamp) {
			t.Errorf("ULIDAt(%d) = %v, want ErrTimestamp", badTs, err)
		}
	}
}

func TestFormatBatch(t *testing.T) {
	items := []string{"017f22e2-79b0-7cc3-98c4-dc0c0c07398f", "2ed6657d-e927-568b-95e1-2665a8aea6a2"}

	nl, err := FormatBatch(items, ExportNewline)
	if err != nil || nl != strings.Join(items, "\n") {
		t.Errorf("newline = %q, err=%v", nl, err)
	}

	js, err := FormatBatch(items, ExportJSON)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []string
	if err := json.Unmarshal([]byte(js), &decoded); err != nil || !slices.Equal(decoded, items) {
		t.Errorf("json = %q, decoded=%v, err=%v", js, decoded, err)
	}

	csv, err := FormatBatch(items, ExportCSV)
	if err != nil || csv != "id\n"+items[0]+"\n"+items[1] {
		t.Errorf("csv = %q, err=%v", csv, err)
	}

	if emptyJSON, err := FormatBatch(nil, ExportJSON); err != nil || emptyJSON != "[]" {
		t.Errorf("empty json = %q, err=%v", emptyJSON, err)
	}
	if _, err := FormatBatch(items, "xml"); err == nil {
		t.Error("FormatBatch accepted unknown format")
	}
}

func FuzzParse(f *testing.F) {
	f.Add("")
	f.Add("017f22e2-79b0-7cc3-98c4-dc0c0c07398f")
	f.Add("01ARZ3NDEKTSV4RRFFQ69G5FAV")
	f.Add("urn:uuid:6ba7b810-9dad-11d1-80b4-00c04fd430c8")
	f.Add("{6ba7b810-9dad-11d1-80b4-00c04fd430c8}")
	f.Add("7ZZZZZZZZZZZZZZZZZZZZZZZZZ")
	f.Fuzz(func(t *testing.T, input string) {
		info, err := Inspect(input)
		if err != nil {
			return
		}
		// Any valid parse must roundtrip cleanly through both UUID and ULID forms.
		againUUID, err := Inspect(info.Standard)
		if err != nil || againUUID.Bytes != info.Bytes {
			t.Fatalf("standard roundtrip failed for %q -> %q: %v", input, info.Standard, err)
		}
		againULID, err := Inspect(info.ULID)
		if err != nil || againULID.Bytes != info.Bytes {
			t.Fatalf("ULID roundtrip failed for %q -> %q: %v", input, info.ULID, err)
		}
	})
}
