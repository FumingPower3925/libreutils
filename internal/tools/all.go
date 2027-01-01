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
	baseconverter "github.com/FumingPower3925/libreutils/internal/tools/base-converter"
	binarydecoder "github.com/FumingPower3925/libreutils/internal/tools/binary-decoder"
	byteconverter "github.com/FumingPower3925/libreutils/internal/tools/byte-converter"
	certdecoder "github.com/FumingPower3925/libreutils/internal/tools/cert-decoder"
	checksumgenerator "github.com/FumingPower3925/libreutils/internal/tools/checksum-generator"
	chmodcalculator "github.com/FumingPower3925/libreutils/internal/tools/chmod-calculator"
	codeformatter "github.com/FumingPower3925/libreutils/internal/tools/code-formatter"
	cronparser "github.com/FumingPower3925/libreutils/internal/tools/cron-parser"
	diffchecker "github.com/FumingPower3925/libreutils/internal/tools/diff-checker"
	encryptiondecryption "github.com/FumingPower3925/libreutils/internal/tools/encryption-decryption"
	envcompare "github.com/FumingPower3925/libreutils/internal/tools/env-compare"
	globtester "github.com/FumingPower3925/libreutils/internal/tools/glob-tester"
	htmljsxtool "github.com/FumingPower3925/libreutils/internal/tools/html-jsx"
	imagecompressor "github.com/FumingPower3925/libreutils/internal/tools/image-compressor"
	jsonformatter "github.com/FumingPower3925/libreutils/internal/tools/json-formatter"
	jwtinspector "github.com/FumingPower3925/libreutils/internal/tools/jwt-inspector"
	metadatascrubber "github.com/FumingPower3925/libreutils/internal/tools/metadata-scrubber"
	passwordgenerator "github.com/FumingPower3925/libreutils/internal/tools/password-generator"
	passwordhasher "github.com/FumingPower3925/libreutils/internal/tools/password-hasher"
	pdftools "github.com/FumingPower3925/libreutils/internal/tools/pdf-tools"
	qrcode "github.com/FumingPower3925/libreutils/internal/tools/qr-code"
	regextester "github.com/FumingPower3925/libreutils/internal/tools/regex-tester"
	sqlformatter "github.com/FumingPower3925/libreutils/internal/tools/sql-formatter"
	sshkeygen "github.com/FumingPower3925/libreutils/internal/tools/ssh-keygen"
	subnetcalculator "github.com/FumingPower3925/libreutils/internal/tools/subnet-calculator"
	textencoder "github.com/FumingPower3925/libreutils/internal/tools/text-encoder"
	timestampconverter "github.com/FumingPower3925/libreutils/internal/tools/timestamp-converter"
	totpauthenticator "github.com/FumingPower3925/libreutils/internal/tools/totp-authenticator"
	urlparser "github.com/FumingPower3925/libreutils/internal/tools/url-parser"
	uuidulidtool "github.com/FumingPower3925/libreutils/internal/tools/uuid-ulid"
)

// All is every tool, sorted by slug.
var All = []registry.Tool{
	archivemanager.Tool,
	baseconverter.Tool,
	binarydecoder.Tool,
	byteconverter.Tool,
	certdecoder.Tool,
	checksumgenerator.Tool,
	chmodcalculator.Tool,
	codeformatter.Tool,
	cronparser.Tool,
	diffchecker.Tool,
	encryptiondecryption.Tool,
	envcompare.Tool,
	globtester.Tool,
	htmljsxtool.Tool,
	imagecompressor.Tool,
	jsonformatter.Tool,
	jwtinspector.Tool,
	metadatascrubber.Tool,
	passwordgenerator.Tool,
	passwordhasher.Tool,
	pdftools.Tool,
	qrcode.Tool,
	regextester.Tool,
	sqlformatter.Tool,
	sshkeygen.Tool,
	subnetcalculator.Tool,
	textencoder.Tool,
	timestampconverter.Tool,
	totpauthenticator.Tool,
	urlparser.Tool,
	uuidulidtool.Tool,
}
