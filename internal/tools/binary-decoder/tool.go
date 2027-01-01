// Package binarydecoder is the Protobuf / MessagePack Decoder & Encoder tool:
// its catalog entry, its page and its script.
package binarydecoder

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "binary-decoder",
	Name:        "Protobuf & MessagePack Decoder",
	Description: "Decode schemaless Protobuf wire payloads into a field tree and JSON with optional field names, and decode or encode MessagePack from hex, Base64 or files.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"protobuf", "proto", "wire", "msgpack", "messagepack", "binary", "decode", "encode", "hex", "base64", "varint"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "decode_protobuf",
			Title:       "Decode Protobuf",
			Description: "Decode a schemaless Protobuf wire-format payload from hex, base64, or file.",
			InputSchema: `{"type":"object","properties":{"input_hex":{"type":"string","description":"Hex-encoded Protobuf bytes."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"input_path":{"type":"string","description":"Input file path relative to root."},"field_map":{"type":"string","description":"Optional field-number-to-name mapping text (e.g. '1=id\\n2=name')."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "decode_msgpack",
			Title:       "Decode MessagePack",
			Description: "Decode a MessagePack payload from hex, base64, or file into JSON.",
			InputSchema: `{"type":"object","properties":{"input_hex":{"type":"string","description":"Hex-encoded MessagePack bytes."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"input_path":{"type":"string","description":"Input file path relative to root."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "encode_msgpack",
			Title:       "Encode MessagePack",
			Description: "Encode JSON text into MessagePack bytes (hex and base64).",
			InputSchema: `{"type":"object","properties":{"json_text":{"type":"string","description":"JSON value to encode as MessagePack."}},"required":["json_text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
