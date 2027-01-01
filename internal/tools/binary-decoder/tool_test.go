package binarydecoder

import (
	"encoding/base64"
	"errors"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/bindec"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestGoJSParity(t *testing.T) {
	type protoCase struct {
		Input    string `json:"input"`
		Encoding string `json:"encoding"`
		FieldMap string `json:"fieldMap"`
	}
	type mpCase struct {
		Input    string `json:"input"`
		Encoding string `json:"encoding"`
	}
	sampleProtoRaw, err := bindec.DecodeInputBytes(bindec.SampleProtobufHex(), "hex")
	if err != nil {
		t.Fatal(err)
	}
	sampleProtoB64 := base64.StdEncoding.EncodeToString(sampleProtoRaw)

	req := struct {
		Proto    []protoCase `json:"proto"`
		MPDecode []mpCase    `json:"mpDecode"`
		MPEncode []string    `json:"mpEncode"`
	}{
		Proto: []protoCase{
			{Input: bindec.SampleProtobufHex(), Encoding: "hex", FieldMap: bindec.SampleProtobufFieldMap()},
			{Input: sampleProtoB64, Encoding: "base64", FieldMap: `{"1":"id","2":"svc"}`},
			{Input: "0x08 0x96 0x01", Encoding: "hex"},
			{Input: "08 80", Encoding: "hex"},
			{Input: "0e", Encoding: "hex"},
			{Input: "08 zz", Encoding: "hex"},
		},
		MPDecode: []mpCase{
			{Input: bindec.SampleMsgPackHex(), Encoding: "hex"},
			{Input: "c4 02 ca fe", Encoding: "hex"},
			{Input: "d6 ff 00 00 00 01", Encoding: "hex"},
			{Input: "ff", Encoding: "hex"},
			{Input: "91 c1", Encoding: "hex"},
			{Input: "93 01", Encoding: "hex"},
		},
		MPEncode: []string{
			bindec.SampleMsgPackJSON(),
			`{"neg":-42,"big":70000,"arr":[true,false,null]}`,
			`{invalid}`,
		},
	}

	var out struct {
		ProtoResults []struct {
			OK    *bindec.ProtoResult `json:"ok"`
			Error *bindec.DecodeError `json:"error"`
		} `json:"protoResults"`
		MPDecodeResults []struct {
			OK    *bindec.MsgPackDecodeResult `json:"ok"`
			Error *bindec.DecodeError         `json:"error"`
		} `json:"mpDecodeResults"`
		MPEncodeResults []struct {
			OK    *bindec.MsgPackEncodeResult `json:"ok"`
			Error *bindec.DecodeError         `json:"error"`
		} `json:"mpEncodeResults"`
	}
	jstest.Run(t, "testdata/parity.mjs", req, &out)

	for i, tc := range req.Proto {
		raw, gErr := bindec.DecodeInputBytes(tc.Input, tc.Encoding)
		var gRes bindec.ProtoResult
		if gErr == nil {
			var fmap map[string]string
			fmap, gErr = bindec.ParseFieldMap(tc.FieldMap)
			if gErr == nil {
				gRes, gErr = bindec.DecodeProtobuf(raw, fmap)
			}
		}
		js := out.ProtoResults[i]
		if gErr != nil {
			if js.Error == nil {
				t.Errorf("proto[%d]: Go errored (%v), JS succeeded", i, gErr)
				continue
			}
			var de *bindec.DecodeError
			if errors.As(gErr, &de) && js.Error.Offset != de.Offset {
				t.Errorf("proto[%d]: offset mismatch Go=%d JS=%d", i, de.Offset, js.Error.Offset)
			}
			continue
		}
		if js.Error != nil {
			t.Errorf("proto[%d]: Go ok, JS errored: %+v", i, js.Error)
			continue
		}
		if js.OK.JSON != gRes.JSON || js.OK.ByteLength != gRes.ByteLength || len(js.OK.Fields) != len(gRes.Fields) {
			t.Errorf("proto[%d] mismatch:\nGo:\n%s\nJS:\n%s", i, gRes.JSON, js.OK.JSON)
		}
	}

	for i, tc := range req.MPDecode {
		raw, gErr := bindec.DecodeInputBytes(tc.Input, tc.Encoding)
		var gRes bindec.MsgPackDecodeResult
		if gErr == nil {
			gRes, gErr = bindec.DecodeMsgPack(raw)
		}
		js := out.MPDecodeResults[i]
		if gErr != nil {
			if js.Error == nil {
				t.Errorf("mpDecode[%d]: Go errored (%v), JS succeeded", i, gErr)
				continue
			}
			var de *bindec.DecodeError
			if errors.As(gErr, &de) && js.Error.Offset != de.Offset {
				t.Errorf("mpDecode[%d]: offset mismatch Go=%d JS=%d", i, de.Offset, js.Error.Offset)
			}
			continue
		}
		if js.Error != nil {
			t.Errorf("mpDecode[%d]: Go ok, JS errored: %+v", i, js.Error)
			continue
		}
		if js.OK.JSON != gRes.JSON {
			t.Errorf("mpDecode[%d] mismatch:\nGo:\n%s\nJS:\n%s", i, gRes.JSON, js.OK.JSON)
		}
	}

	for i, jsonText := range req.MPEncode {
		gRes, gErr := bindec.EncodeJSONToMsgPack(jsonText)
		js := out.MPEncodeResults[i]
		if gErr != nil {
			if js.Error == nil {
				t.Errorf("mpEncode[%d]: Go errored (%v), JS succeeded", i, gErr)
			}
			continue
		}
		if js.Error != nil {
			t.Errorf("mpEncode[%d]: Go ok, JS errored: %+v", i, js.Error)
			continue
		}
		if js.OK.Hex != gRes.Hex || js.OK.Base64 != gRes.Base64 || js.OK.ByteLength != gRes.ByteLength {
			t.Errorf("mpEncode[%d] mismatch:\nGo: %+v\nJS: %+v", i, gRes, js.OK)
		}
	}
}
