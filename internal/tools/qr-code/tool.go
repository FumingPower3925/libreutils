// Package qrcode is the QR Code Generator & Reader tool: its catalog entry,
// its page and its script.
package qrcode

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "qr-code",
	Name:        "QR Code Generator & Reader",
	Description: "Generate ISO QR codes for URLs, Wi-Fi, vCards, and email as SVG or PNG, and decode QR images offline using built-in Reed-Solomon recovery.",
	Category:    registry.CategoryImage,
	Engine:      registry.EngineCanvas,
	Keywords:    []string{"qr", "qrcode", "barcode", "generator", "reader", "scanner", "decoder", "wifi", "vcard", "svg", "png"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "encode",
			Title:       "Generate QR Code",
			Description: "Encode text, Wi-Fi, vCard, or email payloads into a QR code as SVG or PNG.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Raw text or URL to encode."},"payload_type":{"type":"string","description":"Payload type: text, wifi, vcard, email (default text).","enum":["text","wifi","vcard","email"]},"wifi":{"type":"object","description":"Wi-Fi payload {ssid, password, security, hidden}."},"vcard":{"type":"object","description":"vCard payload {name, org, phone, email, url}."},"email":{"type":"object","description":"Email payload {to, subject, body}."},"level":{"type":"string","description":"Error correction level: L, M, Q, H (default M).","enum":["L","M","Q","H"]},"format":{"type":"string","description":"Output format: svg or png (default svg).","enum":["svg","png"]},"scale":{"type":"integer","description":"Pixels per module for PNG output (default 8)."},"margin":{"type":"integer","description":"Quiet-zone margin in modules (default 4)."},"fg":{"type":"string","description":"Foreground hex color (default #000000)."},"bg":{"type":"string","description":"Background hex color (default #ffffff)."},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}}}`,
			Idempotent:  true,
			Writes:      true,
		},
		{
			Name:        "decode",
			Title:       "Decode QR Code",
			Description: "Decode a QR code from a PNG, JPEG, GIF, BMP, TIFF, or WebP image.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
