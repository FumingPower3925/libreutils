// Package videoconverter is the Video Converter and Compressor tool: its
// catalog entry, its page and its browser-local WebCodecs script.
package videoconverter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "video-converter",
	Name:        "Video Converter and Compressor",
	Description: "Convert and compress MP4, WebM, MOV and MKV videos, export animated GIFs, strip audio, or extract WAV and OGG/Opus audio locally in your browser.",
	Category:    registry.CategoryFile,
	Engine:      registry.EngineJavaScript,
	Keywords: []string{
		"video", "convert", "compress", "mp4", "webm", "mov", "mkv",
		"gif", "animated", "audio", "extract", "wav", "ogg", "opus",
		"mute", "strip", "h264", "vp9", "vp8", "webcodecs", "shrink", "resize",
	},
	Page:   page,
	Script: script,
}
