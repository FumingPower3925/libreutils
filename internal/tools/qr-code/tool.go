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
}
