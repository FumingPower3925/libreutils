// Package jwttool reads, checks and writes JSON Web Tokens (RFC 7519) in their
// signed form (JWS, RFC 7515), using nothing but the Go standard library.
//
// It is the reference the browser script of the JWT Inspector & Signer is
// held to: the same way of cleaning pasted text, the same errors for the same
// malformed tokens, the same pretty-printed JSON, the same claim status and
// the same signatures. HMAC and RSASSA-PKCS1-v1_5 signatures are the same
// bytes in both; the others are checked by verifying what the other side
// signed.
//
// Only signed tokens are handled. A token whose alg is "none" is parsed and
// shown but never verified, and never produced.
package jwttool

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Errors that callers may test for with errors.Is. Every other failure is a
// plain message meant for people.
var (
	// ErrAlgNone reports a token that claims to need no signature.
	ErrAlgNone = errors.New("the token is unsigned (alg is none), so there is nothing to verify")
	// ErrInvalidSignature reports a signature that does not match.
	ErrInvalidSignature = errors.New("the signature does not match")
	// ErrNoKey reports that no key or secret was given.
	ErrNoKey = errors.New("enter the key or secret to verify the signature")
	// ErrUnsupportedAlgorithm reports an alg this package does not implement.
	ErrUnsupportedAlgorithm = errors.New("unsupported algorithm")
	// ErrKeyMismatch reports a key of another kind than the algorithm needs.
	ErrKeyMismatch = errors.New("the key does not suit the algorithm")
	// ErrCritical reports a token that depends on header extensions
	// (the crit parameter) that this package does not understand.
	ErrCritical = errors.New("the header lists critical extensions (crit), which are not supported")
)

// Token is a parsed JWS in its compact form. Nothing in it has been verified.
type Token struct {
	// Header, Payload and Signature are the three segments as written.
	Header, Payload, Signature string
	// HeaderJSON and PayloadJSON are the decoded segments, exactly as signed.
	HeaderJSON, PayloadJSON []byte
	// SignatureBytes is the decoded signature; it is empty for unsigned tokens.
	SignatureBytes []byte
	// Algorithm is the alg of the header, or "" when it has none.
	Algorithm string
	// Critical reports whether the header has a crit parameter.
	Critical bool
}

// SigningInput is what the signature covers: header "." payload.
func (t *Token) SigningInput() string {
	return t.Header + "." + t.Payload
}

// whitespace is what Clean removes. It is spelled out so that the browser
// script, which has its own idea of white space, can follow it exactly.
const whitespace = " \t\n\r\f\v\u00a0"

var prefixPattern = regexp.MustCompile(`(?i)^(?:authorization[ \t\n\r\f\v\x{a0}]*:[ \t\n\r\f\v\x{a0}]*)?(?:bearer[ \t\n\r\f\v\x{a0}]+)?`)

// Clean turns pasted text into a bare token: it drops surrounding quotes, an
// optional "Authorization:" and "Bearer " prefix, and every white space, so
// that a token wrapped over several lines still reads.
func Clean(text string) string {
	text = strings.Trim(text, whitespace)
	text = strings.Trim(text, `"'`)
	text = strings.Trim(text, whitespace)
	text = prefixPattern.ReplaceAllString(text, "")
	text = strings.Map(func(r rune) rune {
		if strings.ContainsRune(whitespace, r) {
			return -1
		}
		return r
	}, text)
	return strings.Trim(text, `"'`)
}

var segmentPattern = regexp.MustCompile(`^[A-Za-z0-9_-]*$`)

// decodeSegment reads one Base64URL segment and says what is wrong with it
// in terms of what people paste: padding, or the standard alphabet.
func decodeSegment(name, segment string) ([]byte, error) {
	if !segmentPattern.MatchString(segment) {
		switch {
		case strings.ContainsAny(segment, "+/"):
			return nil, fmt.Errorf("the %s uses + or /, the standard Base64 alphabet; a JWT uses Base64URL (- and _)", name)
		case strings.Contains(segment, "="):
			return nil, fmt.Errorf("the %s has = padding, which a JWT leaves out", name)
		}
		return nil, fmt.Errorf("the %s holds characters that are not Base64URL", name)
	}
	if len(segment)%4 == 1 {
		return nil, fmt.Errorf("the %s is not valid Base64URL (it has an impossible length)", name)
	}
	decoded, err := base64.RawURLEncoding.DecodeString(segment)
	if err != nil {
		return nil, fmt.Errorf("the %s is not valid Base64URL", name)
	}
	return decoded, nil
}

// decodeObject checks that data is UTF-8 holding one JSON object.
func decodeObject(name string, data []byte) (map[string]json.RawMessage, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("the %s is not valid UTF-8 text", name)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil || object == nil {
		if json.Valid(data) {
			return nil, fmt.Errorf("the %s is JSON, but not a JSON object", name)
		}
		return nil, fmt.Errorf("the %s is not valid JSON", name)
	}
	return object, nil
}

// Parse reads a token. It accepts what people paste (see Clean) and refuses
// whatever is not a signed JWT, with a message that says why.
func Parse(text string) (*Token, error) {
	cleaned := Clean(text)
	if cleaned == "" {
		return nil, errors.New("paste a token to inspect it")
	}
	parts := strings.Split(cleaned, ".")
	switch {
	case len(parts) == 5:
		return nil, errors.New("this token has five parts: it is an encrypted token (JWE), and only signed tokens can be inspected")
	case len(parts) != 3:
		return nil, fmt.Errorf("a JWT has three parts separated by dots (header.payload.signature); this has %d", len(parts))
	}
	token := &Token{Header: parts[0], Payload: parts[1], Signature: parts[2]}
	if token.Header == "" || token.Payload == "" {
		return nil, errors.New("the header and the payload may not be empty")
	}

	var err error
	if token.HeaderJSON, err = decodeSegment("header", token.Header); err != nil {
		return nil, err
	}
	if token.PayloadJSON, err = decodeSegment("payload", token.Payload); err != nil {
		return nil, err
	}
	if token.SignatureBytes, err = decodeSegment("signature", token.Signature); err != nil {
		return nil, err
	}
	header, err := decodeObject("header", token.HeaderJSON)
	if err != nil {
		return nil, err
	}
	if _, err := decodeObject("payload", token.PayloadJSON); err != nil {
		return nil, err
	}
	if raw, ok := header["alg"]; ok {
		var alg string
		if json.Unmarshal(raw, &alg) == nil {
			token.Algorithm = alg
		}
	}
	_, token.Critical = header["crit"]
	return token, nil
}

// Pretty indents JSON by two spaces, keeping every key, number and string
// exactly as written.
func Pretty(data []byte) (string, error) {
	var out bytes.Buffer
	if err := json.Indent(&out, data, "", "  "); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

// Compact removes the white space between the tokens of JSON.
func Compact(data []byte) (string, error) {
	var out bytes.Buffer
	if err := json.Compact(&out, data); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

// Encode is the Base64URL encoding without padding used by JWTs.
func Encode(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}

// IsNone reports whether alg names an unsigned token, in any capitalization.
func IsNone(alg string) bool {
	return strings.EqualFold(alg, "none")
}
