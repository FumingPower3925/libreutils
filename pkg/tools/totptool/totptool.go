// Package totptool implements RFC 6238 TOTP and RFC 4226 HOTP code generation,
// Base32 secret normalization, and otpauth:// URI parsing and building.
//
// The package is pure Go on top of the standard library: no syscall/js and no
// external modules.
package totptool

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 4226 and RFC 6238 specify HMAC-SHA-1 as the default algorithm.
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Supported HMAC algorithms for HOTP and TOTP.
const (
	AlgSHA1   = "SHA1"
	AlgSHA256 = "SHA256"
	AlgSHA512 = "SHA512"
)

// Supported OTP types in otpauth:// URIs.
const (
	TypeTOTP = "totp"
	TypeHOTP = "hotp"
)

// Parameter bounds shared between Go and JavaScript.
const (
	DefaultPeriod = int64(30)
	MinPeriod     = int64(1)
	MaxPeriod     = int64(86400)
	DefaultDigits = 6
	MinSecretBits = 128
)

// Window holds the previous, current, and next OTP codes for a TOTP time step.
type Window struct {
	Previous    string
	Current     string
	Next        string
	Counter     uint64
	Remaining   int64
	Period      int64
	HasPrevious bool
}

// OTPAuth represents a parsed or constructed otpauth:// URI.
type OTPAuth struct {
	Type        string
	Label       string
	Issuer      string
	Account     string
	Secret      string
	SecretBytes int
	Algorithm   string
	Digits      int
	Period      int64
	Counter     uint64
	Warnings    []string
}

// Algorithms returns the supported HMAC algorithm names in display order.
func Algorithms() []string {
	return []string{AlgSHA1, AlgSHA256, AlgSHA512}
}

// NormalizeAlgorithm converts algorithm spellings such as "sha-256" into their
// canonical otpauth form ("SHA1", "SHA256", or "SHA512").
func NormalizeAlgorithm(raw string) (string, error) {
	cleaned := strings.ToUpper(strings.TrimSpace(raw))
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	switch cleaned {
	case AlgSHA1:
		return AlgSHA1, nil
	case AlgSHA256:
		return AlgSHA256, nil
	case AlgSHA512:
		return AlgSHA512, nil
	default:
		return "", fmt.Errorf("unsupported algorithm %q (use SHA1, SHA256, or SHA512)", strings.TrimSpace(raw))
	}
}

// DecodeSecret normalizes a Base32 secret (ignoring spaces, tabs, newlines,
// and hyphens, and tolerating optional trailing '=' padding) and returns the
// raw secret bytes along with the canonical uppercase unpadded Base32 string.
func DecodeSecret(raw string) ([]byte, string, error) {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		switch r {
		case ' ', '\t', '\r', '\n', '-':
			continue
		default:
			if r >= 'a' && r <= 'z' {
				r -= 'a' - 'A'
			}
			b.WriteRune(r)
		}
	}
	cleaned := b.String()
	if cleaned == "" {
		return nil, "", errors.New("secret is empty")
	}

	// Allow optional RFC 4648 trailing '=' padding, but reject '=' in the middle
	// or invalid padding counts.
	unpadded := strings.TrimRight(cleaned, "=")
	padCount := len(cleaned) - len(unpadded)
	if unpadded == "" {
		return nil, "", errors.New("secret contains only padding characters")
	}
	if strings.ContainsRune(unpadded, '=') {
		return nil, "", errors.New("invalid Base32 secret: padding '=' may only appear at the end")
	}
	if padCount > 0 {
		if len(cleaned)%8 != 0 || padCount > 6 {
			return nil, "", errors.New("invalid Base32 secret: incorrect '=' padding length")
		}
	}
	for i := range len(unpadded) {
		c := unpadded[i]
		if (c < 'A' || c > 'Z') && (c < '2' || c > '7') {
			return nil, "", fmt.Errorf("invalid Base32 character %q (allowed: A-Z and 2-7)", string(c))
		}
	}
	rem := len(unpadded) % 8
	if rem == 1 || rem == 3 || rem == 6 {
		return nil, "", fmt.Errorf("invalid Base32 length (%d characters)", len(unpadded))
	}
	// Reject non-zero trailing pad bits only? Standard authenticator apps often
	// tolerate unaligned keys, while Go's base32.NoPadding accepts valid lengths.
	decoded, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(unpadded)
	if err != nil {
		return nil, "", fmt.Errorf("invalid Base32 secret: %w", err)
	}
	if len(decoded) == 0 {
		return nil, "", errors.New("secret decoded to zero bytes")
	}
	return decoded, unpadded, nil
}

// FormatCode adds a visual space in the middle of a 6- or 8-digit OTP code.
func FormatCode(code string) string {
	switch len(code) {
	case 6:
		return code[:3] + " " + code[3:]
	case 8:
		return code[:4] + " " + code[4:]
	default:
		return code
	}
}

// HOTP computes an RFC 4226 HMAC-based one-time password.
func HOTP(secret []byte, counter uint64, digits int, alg string) (string, error) {
	if len(secret) == 0 {
		return "", errors.New("secret is empty")
	}
	if digits != 6 && digits != 8 {
		return "", fmt.Errorf("unsupported digit count %d (use 6 or 8)", digits)
	}
	normAlg, err := NormalizeAlgorithm(alg)
	if err != nil {
		return "", err
	}

	var newHash func() hash.Hash
	switch normAlg {
	case AlgSHA1:
		newHash = sha1.New
	case AlgSHA256:
		newHash = sha256.New
	case AlgSHA512:
		newHash = sha512.New
	}

	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)

	mac := hmac.New(newHash, secret)
	_, _ = mac.Write(msg[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	binCode := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])

	mod := uint32(1_000_000)
	if digits == 8 {
		mod = 100_000_000
	}
	return fmt.Sprintf("%0*d", digits, binCode%mod), nil
}

// TOTP computes an RFC 6238 time-based one-time password at unixSec.
func TOTP(secret []byte, unixSec, period int64, digits int, alg string) (code string, counter uint64, remaining int64, err error) {
	if period < MinPeriod || period > MaxPeriod {
		return "", 0, 0, fmt.Errorf("period must be between %d and %d seconds", MinPeriod, MaxPeriod)
	}
	if unixSec < 0 {
		return "", 0, 0, errors.New("timestamp must not be negative")
	}
	counter = uint64(unixSec / period)
	remaining = period - (unixSec % period)
	code, err = HOTP(secret, counter, digits, alg)
	if err != nil {
		return "", 0, 0, err
	}
	return code, counter, remaining, nil
}

// TOTPWindow computes the previous, current, and next TOTP codes at unixSec.
func TOTPWindow(secret []byte, unixSec, period int64, digits int, alg string) (Window, error) {
	current, counter, remaining, err := TOTP(secret, unixSec, period, digits, alg)
	if err != nil {
		return Window{}, err
	}
	next, err := HOTP(secret, counter+1, digits, alg)
	if err != nil {
		return Window{}, err
	}
	win := Window{
		Current:   current,
		Next:      next,
		Counter:   counter,
		Remaining: remaining,
		Period:    period,
	}
	if counter > 0 {
		prev, err := HOTP(secret, counter-1, digits, alg)
		if err != nil {
			return Window{}, err
		}
		win.Previous = prev
		win.HasPrevious = true
	}
	return win, nil
}

// ParseURI parses an otpauth://totp/... or otpauth://hotp/... URI and flags
// weak or non-standard parameters as warnings.
func ParseURI(raw string) (OTPAuth, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return OTPAuth{}, errors.New("otpauth URI is empty")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return OTPAuth{}, fmt.Errorf("malformed otpauth URI: %w", err)
	}
	if !strings.EqualFold(parsed.Scheme, "otpauth") {
		return OTPAuth{}, fmt.Errorf("URI scheme must be otpauth://, got %q", parsed.Scheme)
	}

	kind := strings.ToLower(parsed.Host)
	if kind != TypeTOTP && kind != TypeHOTP {
		return OTPAuth{}, fmt.Errorf("unsupported OTP type %q (expected totp or hotp)", parsed.Host)
	}

	// Decode the label path cleanly without '+' turning into space.
	rawPath := strings.TrimPrefix(parsed.EscapedPath(), "/")
	label, err := url.PathUnescape(rawPath)
	if err != nil {
		return OTPAuth{}, fmt.Errorf("invalid percent-encoding in label: %w", err)
	}

	var labelIssuer, account string
	if before, after, hasColon := strings.Cut(label, ":"); hasColon {
		labelIssuer = strings.TrimSpace(before)
		account = strings.TrimSpace(after)
	} else {
		account = strings.TrimSpace(label)
	}

	query, err := parseStrictQuery(parsed.RawQuery)
	if err != nil {
		return OTPAuth{}, err
	}

	var warnings []string
	if strings.TrimSpace(label) == "" {
		warnings = append(warnings, "Label is empty; authenticator apps usually expect an account name.")
	}

	rawSecret, hasSecret := query["secret"]
	if !hasSecret || strings.TrimSpace(rawSecret) == "" {
		return OTPAuth{}, errors.New("missing required secret parameter")
	}
	secretBytes, canonicalSecret, err := DecodeSecret(rawSecret)
	if err != nil {
		return OTPAuth{}, fmt.Errorf("invalid secret parameter: %w", err)
	}
	if len(secretBytes)*8 < MinSecretBits {
		warnings = append(warnings, fmt.Sprintf("Secret is %d bits (%d bytes); RFC 4226 recommends at least 128 bits.", len(secretBytes)*8, len(secretBytes)))
	}

	queryIssuer := strings.TrimSpace(query["issuer"])
	issuer := queryIssuer
	if issuer == "" {
		issuer = labelIssuer
	} else if labelIssuer != "" && labelIssuer != queryIssuer {
		warnings = append(warnings, fmt.Sprintf("Label issuer %q does not match issuer parameter %q.", labelIssuer, queryIssuer))
	}

	alg := AlgSHA1
	if rawAlg, ok := query["algorithm"]; ok && strings.TrimSpace(rawAlg) != "" {
		alg, err = NormalizeAlgorithm(rawAlg)
		if err != nil {
			return OTPAuth{}, err
		}
		if alg != AlgSHA1 {
			warnings = append(warnings, fmt.Sprintf("Algorithm %s is less widely supported than SHA1 in older authenticator apps.", alg))
		}
	}

	digits := DefaultDigits
	if rawDigits, ok := query["digits"]; ok && strings.TrimSpace(rawDigits) != "" {
		d, err := strconv.Atoi(strings.TrimSpace(rawDigits))
		if err != nil || (d != 6 && d != 8) {
			return OTPAuth{}, fmt.Errorf("unsupported digits parameter %q (use 6 or 8)", rawDigits)
		}
		digits = d
		if digits != DefaultDigits {
			warnings = append(warnings, "8-digit codes may not be supported by all authenticator apps.")
		}
	}

	var period int64
	var counter uint64
	switch kind {
	case TypeTOTP:
		period = DefaultPeriod
		if rawPeriod, ok := query["period"]; ok && strings.TrimSpace(rawPeriod) != "" {
			p, err := strconv.ParseInt(strings.TrimSpace(rawPeriod), 10, 64)
			if err != nil || p < MinPeriod || p > MaxPeriod {
				return OTPAuth{}, fmt.Errorf("invalid period parameter %q (must be between %d and %d seconds)", rawPeriod, MinPeriod, MaxPeriod)
			}
			period = p
			if period != DefaultPeriod {
				warnings = append(warnings, fmt.Sprintf("Non-standard period (%ds); most authenticator apps expect 30 seconds.", period))
			}
		}
		if _, hasCounter := query["counter"]; hasCounter {
			warnings = append(warnings, "Counter parameter is ignored for TOTP URIs.")
		}
	case TypeHOTP:
		rawCounter, hasCounter := query["counter"]
		if !hasCounter || strings.TrimSpace(rawCounter) == "" {
			return OTPAuth{}, errors.New("HOTP URI is missing required counter parameter")
		}
		c, err := strconv.ParseUint(strings.TrimSpace(rawCounter), 10, 64)
		if err != nil {
			return OTPAuth{}, fmt.Errorf("invalid counter parameter %q (must be a non-negative integer)", rawCounter)
		}
		counter = c
		if _, hasPeriod := query["period"]; hasPeriod {
			warnings = append(warnings, "Period parameter is ignored for HOTP URIs.")
		}
	}

	known := map[string]bool{
		"secret": true, "issuer": true, "algorithm": true,
		"digits": true, "period": true, "counter": true,
	}
	var unknown []string
	for k := range query {
		if !known[k] {
			unknown = append(unknown, k)
		}
	}
	slices.Sort(unknown)
	for _, k := range unknown {
		warnings = append(warnings, fmt.Sprintf("Unrecognized parameter %q.", k))
	}

	return OTPAuth{
		Type:        kind,
		Label:       label,
		Issuer:      issuer,
		Account:     account,
		Secret:      canonicalSecret,
		SecretBytes: len(secretBytes),
		Algorithm:   alg,
		Digits:      digits,
		Period:      period,
		Counter:     counter,
		Warnings:    warnings,
	}, nil
}

func parseStrictQuery(raw string) (map[string]string, error) {
	out := map[string]string{}
	if raw == "" {
		return out, nil
	}
	for part := range strings.SplitSeq(raw, "&") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		key, err := url.QueryUnescape(k)
		if err != nil {
			return nil, fmt.Errorf("invalid query key %q: %w", k, err)
		}
		val, err := url.QueryUnescape(v)
		if err != nil {
			return nil, fmt.Errorf("invalid query value for %q: %w", key, err)
		}
		key = strings.ToLower(strings.TrimSpace(key))
		if _, exists := out[key]; !exists {
			out[key] = val
		}
	}
	return out, nil
}

// encodeComponent encodes s like JavaScript's encodeURIComponent (RFC 3986
// unreserved plus ! ' ( ) *), ensuring Go and JS produce identical URIs.
func encodeComponent(s string) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '!' || c == '~' || c == '*' || c == '\'' || c == '(' || c == ')' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// BuildURI constructs a canonical otpauth:// URI from o.
func BuildURI(o OTPAuth) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(o.Type))
	if kind != TypeTOTP && kind != TypeHOTP {
		return "", fmt.Errorf("unsupported OTP type %q (expected totp or hotp)", o.Type)
	}
	_, canonicalSecret, err := DecodeSecret(o.Secret)
	if err != nil {
		return "", err
	}
	alg := AlgSHA1
	if strings.TrimSpace(o.Algorithm) != "" {
		alg, err = NormalizeAlgorithm(o.Algorithm)
		if err != nil {
			return "", err
		}
	}
	digits := o.Digits
	if digits == 0 {
		digits = DefaultDigits
	}
	if digits != 6 && digits != 8 {
		return "", fmt.Errorf("unsupported digit count %d (use 6 or 8)", digits)
	}

	issuer := strings.TrimSpace(o.Issuer)
	account := strings.TrimSpace(o.Account)
	if account == "" {
		account = "account"
	}
	var labelEncoded string
	if issuer != "" {
		labelEncoded = encodeComponent(issuer) + ":" + encodeComponent(account)
	} else {
		labelEncoded = encodeComponent(account)
	}

	params := []string{"secret=" + canonicalSecret}
	if issuer != "" {
		params = append(params, "issuer="+encodeComponent(issuer))
	}
	params = append(params, "algorithm="+alg)
	params = append(params, "digits="+strconv.Itoa(digits))

	if kind == TypeTOTP {
		period := o.Period
		if period == 0 {
			period = DefaultPeriod
		}
		if period < MinPeriod || period > MaxPeriod {
			return "", fmt.Errorf("period must be between %d and %d seconds", MinPeriod, MaxPeriod)
		}
		params = append(params, "period="+strconv.FormatInt(period, 10))
	} else {
		params = append(params, "counter="+strconv.FormatUint(o.Counter, 10))
	}

	return "otpauth://" + kind + "/" + labelEncoded + "?" + strings.Join(params, "&"), nil
}
