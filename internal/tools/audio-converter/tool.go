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
	Ops: []registry.Op{
		{
			Name:        "inspect",
			Title:       "Inspect Audio File",
			Description: "Inspect container, codec, sample rate, channels, bit depth, and duration of an audio file.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "convert",
			Title:       "Convert Audio (WAV/FLAC to WAV/FLAC/MP3)",
			Description: "Decode WAV/FLAC, optionally resample/trim/normalize/mix channels, and encode WAV, FLAC, or MP3. MP3/Ogg/M4A decode and Opus/AAC encode are browser-only.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"target_format":{"type":"string","description":"Target format: wav, flac, or mp3 (opus/ogg/aac/m4a/webm return unsupported_in_native)."},"sample_rate":{"type":"integer","description":"Target sample rate in Hz (optional)."},"channels":{"type":"integer","description":"Target channel count: 1 or 2 (optional)."},"bits":{"type":"integer","description":"Bit depth for WAV/FLAC (e.g. 16, 24)."},"mp3_kbps":{"type":"integer","description":"Bitrate in kbps for MP3 output (default 192)."},"resample_mode":{"type":"string","description":"Resample filter: sinc or linear.","enum":["sinc","linear"]},"trim_start":{"type":"number","description":"Trim start time in seconds."},"trim_end":{"type":"number","description":"Trim end time in seconds."},"normalize":{"type":"boolean","description":"Peak-normalize audio samples."},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}},"required":["target_format"]}`,
			Idempotent:  true,
			Writes:      true,
		},
	},
}
