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
	certdecoder "github.com/FumingPower3925/libreutils/internal/tools/cert-decoder"
	checksumgenerator "github.com/FumingPower3925/libreutils/internal/tools/checksum-generator"
	diffchecker "github.com/FumingPower3925/libreutils/internal/tools/diff-checker"
	encryptiondecryption "github.com/FumingPower3925/libreutils/internal/tools/encryption-decryption"
	imagecompressor "github.com/FumingPower3925/libreutils/internal/tools/image-compressor"
	jsonformatter "github.com/FumingPower3925/libreutils/internal/tools/json-formatter"
	jwtinspector "github.com/FumingPower3925/libreutils/internal/tools/jwt-inspector"
	metadatascrubber "github.com/FumingPower3925/libreutils/internal/tools/metadata-scrubber"
	passwordgenerator "github.com/FumingPower3925/libreutils/internal/tools/password-generator"
	passwordhasher "github.com/FumingPower3925/libreutils/internal/tools/password-hasher"
	regextester "github.com/FumingPower3925/libreutils/internal/tools/regex-tester"
	sshkeygen "github.com/FumingPower3925/libreutils/internal/tools/ssh-keygen"
	textencoder "github.com/FumingPower3925/libreutils/internal/tools/text-encoder"
	timestampconverter "github.com/FumingPower3925/libreutils/internal/tools/timestamp-converter"
	totpauthenticator "github.com/FumingPower3925/libreutils/internal/tools/totp-authenticator"
	urlparser "github.com/FumingPower3925/libreutils/internal/tools/url-parser"
	uuidulidtool "github.com/FumingPower3925/libreutils/internal/tools/uuid-ulid"
)

// All is every tool, sorted by slug.
var All = []registry.Tool{
	archivemanager.Tool,
	certdecoder.Tool,
	checksumgenerator.Tool,
	diffchecker.Tool,
	encryptiondecryption.Tool,
	imagecompressor.Tool,
	jsonformatter.Tool,
	jwtinspector.Tool,
	metadatascrubber.Tool,
	passwordgenerator.Tool,
	passwordhasher.Tool,
	regextester.Tool,
	sshkeygen.Tool,
	textencoder.Tool,
	timestampconverter.Tool,
	totpauthenticator.Tool,
	urlparser.Tool,
	uuidulidtool.Tool,
}
