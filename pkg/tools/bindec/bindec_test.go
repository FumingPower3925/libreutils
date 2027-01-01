package bindec

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestProtobufDecodeAndFieldMap(t *testing.T) {
	raw, err := DecodeInputBytes(SampleProtobufHex(), "hex")
	if err != nil {
		t.Fatal(err)
	}
	fmap, err := ParseFieldMap(SampleProtobufFieldMap())
	if err != nil {
		t.Fatal(err)
	}
	res, err := DecodeProtobuf(raw, fmap)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Fields) != 6 {
		t.Fatalf("fields = %d, want 6", len(res.Fields))
	}
	if res.Fields[0].Uint64 != "150" || res.Fields[0].Name != "id" {
		t.Errorf("field 1 = %+v", res.Fields[0])
	}
	if res.Fields[1].UTF8 == nil || *res.Fields[1].UTF8 != "libreutils" {
		t.Errorf("field 2 = %+v", res.Fields[1])
	}
	if len(res.Fields[2].Nested) != 2 {
		t.Fatalf("field 3 nested = %+v", res.Fields[2].Nested)
	}
	if res.Fields[2].Nested[1].Sint64 != "-42" || res.Fields[2].Nested[1].Name != "delta" {
		t.Errorf("nested zig-zag field = %+v", res.Fields[2].Nested[1])
	}
	if res.Fields[3].Float64 == nil || *res.Fields[3].Float64 != "3.14" {
		t.Errorf("field 4 double = %+v", res.Fields[3])
	}
	for _, want := range []string{`"id": 150`, `"service": "libreutils"`, `"version": "v0.6.0"`, `"score": 3.14`, `"tags": [`} {
		if !strings.Contains(res.JSON, want) {
			t.Errorf("JSON missing %q:\n%s", want, res.JSON)
		}
	}
}

func TestBase64AndPrefixedHex(t *testing.T) {
	raw, err := DecodeInputBytes("0x08 0x96 0x01", "hex")
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.StdEncoding.EncodeToString(raw)
	raw2, err := DecodeInputBytes(b64, "base64")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, raw2) {
		t.Errorf("hex vs base64 mismatch: %x vs %x", raw, raw2)
	}
}

func TestMsgPackRoundTripAndAllTypes(t *testing.T) {
	enc, err := EncodeJSONToMsgPack(SampleMsgPackJSON())
	if err != nil {
		t.Fatal(err)
	}
	dec, err := DecodeMsgPack(enc.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"service": "libreutils"`, `"version": 6`, `"ok": true`, `"ratio": 0.75`, `"note": null`} {
		if !strings.Contains(dec.JSON, want) {
			t.Errorf("decoded JSON missing %q:\n%s", want, dec.JSON)
		}
	}

	// Test bin8, negative fixint, float32, ext timestamp (-1)
	binPayload := []byte{0xc4, 0x02, 0xca, 0xfe}
	binRes, err := DecodeMsgPack(binPayload)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(binRes.JSON, `"hex": "cafe"`) {
		t.Errorf("bin8 decode wrong: %s", binRes.JSON)
	}

	// fixext4 timestamp: 1970-01-01T00:00:01Z
	tsPayload := []byte{0xd6, 0xff, 0x00, 0x00, 0x00, 0x01}
	tsRes, err := DecodeMsgPack(tsPayload)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tsRes.JSON, "1970-01-01T00:00:01Z") {
		t.Errorf("timestamp ext decode wrong: %s", tsRes.JSON)
	}

	// Negative fixint -1 (0xff)
	negRes, err := DecodeMsgPack([]byte{0xff})
	if err != nil || negRes.JSON != "-1" {
		t.Errorf("negative fixint: got %q, %v", negRes.JSON, err)
	}
}

func TestErrorDiagnosticsWithOffsets(t *testing.T) {
	if _, err := DecodeInputBytes("08 zz", "hex"); err == nil {
		t.Error("expected hex error")
	}
	if _, err := DecodeInputBytes("!!!", "base64"); err == nil {
		t.Error("expected base64 error")
	}
	// Truncated protobuf varint
	if _, err := DecodeProtobuf([]byte{0x08, 0x80}, nil); err == nil {
		t.Error("expected truncated varint error")
	} else {
		var de *DecodeError
		if !errors.As(err, &de) || de.Offset != 2 {
			t.Errorf("unexpected error: %v", err)
		}
	}
	// Invalid protobuf wire type 6
	if _, err := DecodeProtobuf([]byte{0x0e}, nil); err == nil {
		t.Error("expected invalid wire type error")
	}
	// MessagePack 0xc1 never used
	if _, err := DecodeMsgPack([]byte{0x91, 0xc1}); err == nil {
		t.Error("expected 0xc1 error")
	} else {
		var de *DecodeError
		if !errors.As(err, &de) || de.Offset != 1 {
			t.Errorf("expected offset 1 for 0xc1, got %v", err)
		}
	}
	// MessagePack truncated array
	if _, err := DecodeMsgPack([]byte{0x93, 0x01}); err == nil {
		t.Error("expected truncated array error")
	}
}

func FuzzDecoders(f *testing.F) {
	if raw, err := DecodeInputBytes(SampleProtobufHex(), "hex"); err == nil {
		f.Add(raw)
	}
	if enc, err := EncodeJSONToMsgPack(SampleMsgPackJSON()); err == nil {
		f.Add(enc.Bytes)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = DecodeProtobuf(data, nil)
		_, _ = DecodeMsgPack(data)
	})
}
