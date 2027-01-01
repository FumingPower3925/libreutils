// Package audioconverter is the Audio Converter tool: its catalog entry, its
// page and its script.
package audioconverter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. The browser decodes the audio; a browser script
// resamples, mixes, trims and encodes it, held to the pure-Go reference engine
// pkg/tools/audioconv by the tests.
var Tool = registry.Tool{
	Slug:        "audio-converter",
	Name:        "Audio Converter",
	Description: "Convert audio between MP3, Ogg Opus, WAV, FLAC, WebM and M4A, with resampling, trimming and normalising, in your browser. Files never leave your device.",
	Category:    registry.CategoryFile,
	Engine:      registry.EngineJavaScript,
	Keywords: []string{
		"audio", "convert", "converter", "mp3", "ogg", "opus", "wav", "flac", "webm", "m4a", "aac", "lossless", "lossy", "bitrate", "kbps",
		"sample", "rate", "resample", "trim", "cut", "normalize", "normalise", "mono", "stereo", "waveform", "music", "sound", "podcast", "encode", "decode",
	},
	Page:   page,
	Script: script,
}
