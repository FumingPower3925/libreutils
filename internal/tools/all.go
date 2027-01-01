// Package tools lists every tool of the catalog.
//
// A tool lives in a directory of its own under internal/tools, named after
// its slug, and describes itself with one registry.Tool value. Adding a tool
// means adding that directory and one line to All; the site generator, the
// build and the tests take everything else from there.
package tools

import (
	"github.com/FumingPower3925/libreutils/internal/registry"
	archivemanager "github.com/FumingPower3925/libreutils/internal/tools/archive-manager"
	asciiarttool "github.com/FumingPower3925/libreutils/internal/tools/ascii-art"
	aspectratio "github.com/FumingPower3925/libreutils/internal/tools/aspect-ratio"
	audioconverter "github.com/FumingPower3925/libreutils/internal/tools/audio-converter"
	baseconverter "github.com/FumingPower3925/libreutils/internal/tools/base-converter"
	binarydecoder "github.com/FumingPower3925/libreutils/internal/tools/binary-decoder"
	byteconverter "github.com/FumingPower3925/libreutils/internal/tools/byte-converter"
	caseconverter "github.com/FumingPower3925/libreutils/internal/tools/case-converter"
	certdecoder "github.com/FumingPower3925/libreutils/internal/tools/cert-decoder"
	checksumgenerator "github.com/FumingPower3925/libreutils/internal/tools/checksum-generator"
	chmodcalculator "github.com/FumingPower3925/libreutils/internal/tools/chmod-calculator"
	codeformatter "github.com/FumingPower3925/libreutils/internal/tools/code-formatter"
	colorstudio "github.com/FumingPower3925/libreutils/internal/tools/color-studio"
	configconverter "github.com/FumingPower3925/libreutils/internal/tools/config-converter"
	cronparser "github.com/FumingPower3925/libreutils/internal/tools/cron-parser"
	csseffects "github.com/FumingPower3925/libreutils/internal/tools/css-effects"
	cssunits "github.com/FumingPower3925/libreutils/internal/tools/css-units"
	csvjsonconverter "github.com/FumingPower3925/libreutils/internal/tools/csv-json"
	diffchecker "github.com/FumingPower3925/libreutils/internal/tools/diff-checker"
	documentconverter "github.com/FumingPower3925/libreutils/internal/tools/document-converter"
	encodingconverter "github.com/FumingPower3925/libreutils/internal/tools/encoding-converter"
	encryptiondecryption "github.com/FumingPower3925/libreutils/internal/tools/encryption-decryption"
	envcompare "github.com/FumingPower3925/libreutils/internal/tools/env-compare"
	favicongenerator "github.com/FumingPower3925/libreutils/internal/tools/favicon-generator"
	globtester "github.com/FumingPower3925/libreutils/internal/tools/glob-tester"
	htmljsxtool "github.com/FumingPower3925/libreutils/internal/tools/html-jsx"
	httpheaders "github.com/FumingPower3925/libreutils/internal/tools/http-headers"
	imagecompressor "github.com/FumingPower3925/libreutils/internal/tools/image-compressor"
	imageconverter "github.com/FumingPower3925/libreutils/internal/tools/image-converter"
	jsonformatter "github.com/FumingPower3925/libreutils/internal/tools/json-formatter"
	jsontotypes "github.com/FumingPower3925/libreutils/internal/tools/json-to-types"
	jwtinspector "github.com/FumingPower3925/libreutils/internal/tools/jwt-inspector"
	linetoolkit "github.com/FumingPower3925/libreutils/internal/tools/line-toolkit"
	loremtool "github.com/FumingPower3925/libreutils/internal/tools/lorem-ipsum"
	mdtabletool "github.com/FumingPower3925/libreutils/internal/tools/markdown-table"
	metadatascrubber "github.com/FumingPower3925/libreutils/internal/tools/metadata-scrubber"
	mockdata "github.com/FumingPower3925/libreutils/internal/tools/mock-data"
	ogpreview "github.com/FumingPower3925/libreutils/internal/tools/og-preview"
	passwordgenerator "github.com/FumingPower3925/libreutils/internal/tools/password-generator"
	passwordhasher "github.com/FumingPower3925/libreutils/internal/tools/password-hasher"
	pdfconverter "github.com/FumingPower3925/libreutils/internal/tools/pdf-converter"
	pdftools "github.com/FumingPower3925/libreutils/internal/tools/pdf-tools"
	qrcode "github.com/FumingPower3925/libreutils/internal/tools/qr-code"
	regextester "github.com/FumingPower3925/libreutils/internal/tools/regex-tester"
	spreadsheetconverter "github.com/FumingPower3925/libreutils/internal/tools/spreadsheet-converter"
	sqlformatter "github.com/FumingPower3925/libreutils/internal/tools/sql-formatter"
	sshkeygen "github.com/FumingPower3925/libreutils/internal/tools/ssh-keygen"
	subnetcalculator "github.com/FumingPower3925/libreutils/internal/tools/subnet-calculator"
	svgoptimizer "github.com/FumingPower3925/libreutils/internal/tools/svg-optimizer"
	textencoder "github.com/FumingPower3925/libreutils/internal/tools/text-encoder"
	timestampconverter "github.com/FumingPower3925/libreutils/internal/tools/timestamp-converter"
	totpauthenticator "github.com/FumingPower3925/libreutils/internal/tools/totp-authenticator"
	unicodeinspector "github.com/FumingPower3925/libreutils/internal/tools/unicode-inspector"
	urlparser "github.com/FumingPower3925/libreutils/internal/tools/url-parser"
	uuidulidtool "github.com/FumingPower3925/libreutils/internal/tools/uuid-ulid"
	videoconverter "github.com/FumingPower3925/libreutils/internal/tools/video-converter"
	wordcounter "github.com/FumingPower3925/libreutils/internal/tools/word-counter"
)

// All is every tool, sorted by slug.
var All = []registry.Tool{
	archivemanager.Tool,
	asciiarttool.Tool,
	aspectratio.Tool,
	audioconverter.Tool,
	baseconverter.Tool,
	binarydecoder.Tool,
	byteconverter.Tool,
	caseconverter.Tool,
	certdecoder.Tool,
	checksumgenerator.Tool,
	chmodcalculator.Tool,
	codeformatter.Tool,
	colorstudio.Tool,
	configconverter.Tool,
	cronparser.Tool,
	csseffects.Tool,
	cssunits.Tool,
	csvjsonconverter.Tool,
	diffchecker.Tool,
	documentconverter.Tool,
	encodingconverter.Tool,
	encryptiondecryption.Tool,
	envcompare.Tool,
	favicongenerator.Tool,
	globtester.Tool,
	htmljsxtool.Tool,
	httpheaders.Tool,
	imagecompressor.Tool,
	imageconverter.Tool,
	jsonformatter.Tool,
	jsontotypes.Tool,
	jwtinspector.Tool,
	linetoolkit.Tool,
	loremtool.Tool,
	mdtabletool.Tool,
	metadatascrubber.Tool,
	mockdata.Tool,
	ogpreview.Tool,
	passwordgenerator.Tool,
	passwordhasher.Tool,
	pdfconverter.Tool,
	pdftools.Tool,
	qrcode.Tool,
	regextester.Tool,
	spreadsheetconverter.Tool,
	sqlformatter.Tool,
	sshkeygen.Tool,
	subnetcalculator.Tool,
	svgoptimizer.Tool,
	textencoder.Tool,
	timestampconverter.Tool,
	totpauthenticator.Tool,
	unicodeinspector.Tool,
	urlparser.Tool,
	uuidulidtool.Tool,
	videoconverter.Tool,
	wordcounter.Tool,
}
