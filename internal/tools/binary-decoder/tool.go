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
}
