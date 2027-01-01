// Package sshkey generates Ed25519, ECDSA, and RSA SSH key pairs in OpenSSH
// format and inspects OpenSSH public keys to compute SHA-256/MD5 fingerprints
// and Drunken Bishop ASCII randomart.
//
// The package is pure Go on top of the standard library: no syscall/js and no
// external modules.
package sshkey

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/md5" //nolint:gosec // OpenSSH legacy MD5 fingerprints are explicitly requested alongside SHA-256.
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// Supported key generation presets.
const (
	AlgEd25519   = "ed25519"
	AlgECDSAP256 = "ecdsa-p256"
	AlgECDSAP384 = "ecdsa-p384"
	AlgRSA2048   = "rsa-2048"
	AlgRSA4096   = "rsa-4096"
)

const (
	openSSHKeyMagic  = "openssh-key-v1\x00"
	openSSHPrivBegin = "-----BEGIN OPENSSH PRIVATE KEY-----"
	openSSHPrivEnd   = "-----END OPENSSH PRIVATE KEY-----"
)

// KeyPair holds a generated OpenSSH public/private key pair and its metadata.
type KeyPair struct {
	PublicKey  string
	PrivateKey string
	Info       KeyInfo
}

// KeyInfo holds inspected OpenSSH public key metadata, fingerprints, and randomart.
type KeyInfo struct {
	KeyType   string
	Algorithm string
	Bits      int
	Comment   string
	SHA256    string
	MD5       string
	Randomart string
}

// Algorithms returns the supported generation preset identifiers.
func Algorithms() []string {
	return []string{AlgEd25519, AlgECDSAP256, AlgECDSAP384, AlgRSA2048, AlgRSA4096}
}

// Generate creates a new SSH key pair for alg ("ed25519", "ecdsa-p256",
// "ecdsa-p384", "rsa-2048", or "rsa-4096") with an optional comment.
func Generate(alg, comment string) (KeyPair, error) {
	cleanComment := sanitizeComment(comment)
	checkInt, err := randomUint32()
	if err != nil {
		return KeyPair{}, err
	}

	var keyType string
	var pubBlob []byte
	var privBody []byte

	switch strings.ToLower(strings.TrimSpace(alg)) {
	case AlgEd25519:
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return KeyPair{}, err
		}
		keyType = "ssh-ed25519"
		pubBlob = encodeEd25519Pub(pub)
		privBody = encodeEd25519Priv(pub, priv)
	case AlgECDSAP256:
		priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return KeyPair{}, err
		}
		keyType = "ecdsa-sha2-nistp256"
		pubBlob, privBody, err = encodeECDSAPair(keyType, "nistp256", priv)
		if err != nil {
			return KeyPair{}, err
		}
	case AlgECDSAP384:
		priv, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
		if err != nil {
			return KeyPair{}, err
		}
		keyType = "ecdsa-sha2-nistp384"
		pubBlob, privBody, err = encodeECDSAPair(keyType, "nistp384", priv)
		if err != nil {
			return KeyPair{}, err
		}
	case AlgRSA2048:
		priv, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return KeyPair{}, err
		}
		keyType = "ssh-rsa"
		pubBlob, privBody = encodeRSAPair(priv)
	case AlgRSA4096:
		priv, err := rsa.GenerateKey(rand.Reader, 4096)
		if err != nil {
			return KeyPair{}, err
		}
		keyType = "ssh-rsa"
		pubBlob, privBody = encodeRSAPair(priv)
	default:
		return KeyPair{}, fmt.Errorf("unsupported SSH key algorithm %q", alg)
	}

	pubLine := keyType + " " + base64.StdEncoding.EncodeToString(pubBlob)
	if cleanComment != "" {
		pubLine += " " + cleanComment
	}

	privPEM := formatOpenSSHPrivateKey(pubBlob, privBody, cleanComment, checkInt)
	info, err := InspectPublicKey(pubLine)
	if err != nil {
		return KeyPair{}, err
	}
	return KeyPair{
		PublicKey:  pubLine,
		PrivateKey: privPEM,
		Info:       info,
	}, nil
}

// InspectPublicKey parses an OpenSSH authorized_keys public key line and
// computes its SHA-256 and MD5 fingerprints, bit length, and randomart.
func InspectPublicKey(raw string) (KeyInfo, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return KeyInfo{}, errors.New("SSH public key is empty")
	}
	if strings.Contains(strings.ToUpper(trimmed), "PRIVATE KEY-----") {
		return KeyInfo{}, errors.New("this looks like a private key, not an OpenSSH public key — paste a public key line (e.g. ssh-ed25519 AAAA...)")
	}
	if strings.ContainsAny(trimmed, "\r\n") {
		return KeyInfo{}, errors.New("paste a single OpenSSH public key line without line breaks")
	}

	fields := strings.Fields(trimmed)
	if len(fields) < 2 {
		return KeyInfo{}, errors.New("malformed OpenSSH public key: expected '<type> <base64> [comment]'")
	}
	prefixType := fields[0]
	blob, err := base64.StdEncoding.DecodeString(fields[1])
	if err != nil {
		return KeyInfo{}, fmt.Errorf("invalid Base64 key data: %w", err)
	}

	// Preserve original spacing in comment if present.
	comment := ""
	if len(fields) >= 3 {
		idx := strings.Index(trimmed, fields[1])
		if idx >= 0 {
			comment = strings.TrimSpace(trimmed[idx+len(fields[1]):])
		}
	}

	return inspectKeyBlob(prefixType, blob, comment)
}

func inspectKeyBlob(prefixType string, blob []byte, comment string) (KeyInfo, error) {
	r := wireReader{b: blob}
	innerTypeBytes, err := r.readString()
	if err != nil {
		return KeyInfo{}, fmt.Errorf("malformed SSH key blob: %w", err)
	}
	innerType := string(innerTypeBytes)
	if prefixType != "" && innerType != prefixType {
		return KeyInfo{}, fmt.Errorf("key type mismatch: prefix says %q, blob encodes %q", prefixType, innerType)
	}

	var alg string
	var bits int
	switch innerType {
	case "ssh-ed25519":
		pub, err := r.readString()
		if err != nil {
			return KeyInfo{}, fmt.Errorf("malformed Ed25519 key: %w", err)
		}
		if len(pub) != ed25519.PublicKeySize {
			return KeyInfo{}, fmt.Errorf("invalid Ed25519 public key length (%d bytes, expected 32)", len(pub))
		}
		alg = "ED25519"
		bits = 256
	case "ecdsa-sha2-nistp256", "ecdsa-sha2-nistp384", "ecdsa-sha2-nistp521":
		curveBytes, err := r.readString()
		if err != nil {
			return KeyInfo{}, fmt.Errorf("malformed ECDSA curve: %w", err)
		}
		point, err := r.readString()
		if err != nil {
			return KeyInfo{}, fmt.Errorf("malformed ECDSA point: %w", err)
		}
		wantCurve := strings.TrimPrefix(innerType, "ecdsa-sha2-")
		if string(curveBytes) != wantCurve {
			return KeyInfo{}, fmt.Errorf("ECDSA curve mismatch: expected %q, got %q", wantCurve, string(curveBytes))
		}
		wantPointLen := map[string]int{"nistp256": 65, "nistp384": 97, "nistp521": 133}[wantCurve]
		if len(point) != wantPointLen || point[0] != 0x04 {
			return KeyInfo{}, fmt.Errorf("invalid uncompressed ECDSA %s point (%d bytes)", wantCurve, len(point))
		}
		alg = "ECDSA"
		bits = map[string]int{"nistp256": 256, "nistp384": 384, "nistp521": 521}[wantCurve]
	case "ssh-rsa":
		expBytes, err := r.readString()
		if err != nil {
			return KeyInfo{}, fmt.Errorf("malformed RSA exponent: %w", err)
		}
		modBytes, err := r.readString()
		if err != nil {
			return KeyInfo{}, fmt.Errorf("malformed RSA modulus: %w", err)
		}
		if len(expBytes) == 0 || len(modBytes) == 0 {
			return KeyInfo{}, errors.New("empty RSA key parameter")
		}
		mod := new(big.Int).SetBytes(modBytes)
		bits = mod.BitLen()
		if bits < 512 {
			return KeyInfo{}, fmt.Errorf("RSA modulus too small (%d bits)", bits)
		}
		alg = "RSA"
	default:
		return KeyInfo{}, fmt.Errorf("unsupported SSH key type %q (supported: ssh-ed25519, ssh-rsa, ecdsa-sha2-nistp256/384/521)", innerType)
	}
	if r.remaining() != 0 {
		return KeyInfo{}, fmt.Errorf("unexpected trailing bytes in SSH key blob (%d bytes)", r.remaining())
	}

	sha256Sum := sha256.Sum256(blob)
	md5Sum := md5.Sum(blob) //nolint:gosec // OpenSSH legacy MD5 fingerprint format.

	return KeyInfo{
		KeyType:   innerType,
		Algorithm: alg,
		Bits:      bits,
		Comment:   comment,
		SHA256:    "SHA256:" + base64.RawStdEncoding.EncodeToString(sha256Sum[:]),
		MD5:       "MD5:" + colonHexLower(md5Sum[:]),
		Randomart: Randomart(sha256Sum[:], alg, bits),
	}, nil
}

// ParsePrivateKey validates an unencrypted OpenSSH private key PEM block and
// returns the inspected KeyInfo of its embedded public key.
func ParsePrivateKey(pemText string) (KeyInfo, error) {
	trimmed := strings.TrimSpace(pemText)
	if !strings.HasPrefix(trimmed, openSSHPrivBegin) || !strings.HasSuffix(trimmed, openSSHPrivEnd) {
		return KeyInfo{}, errors.New("not an OpenSSH private key PEM block")
	}
	inner := strings.TrimPrefix(trimmed, openSSHPrivBegin)
	inner = strings.TrimSuffix(inner, openSSHPrivEnd)
	inner = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, inner)
	raw, err := base64.StdEncoding.DecodeString(inner)
	if err != nil {
		return KeyInfo{}, fmt.Errorf("invalid private key Base64: %w", err)
	}
	if !bytes.HasPrefix(raw, []byte(openSSHKeyMagic)) {
		return KeyInfo{}, errors.New("invalid OpenSSH private key magic header")
	}
	r := wireReader{b: raw[len(openSSHKeyMagic):]}
	cipherName, err := r.readString()
	if err != nil {
		return KeyInfo{}, err
	}
	kdfName, err := r.readString()
	if err != nil {
		return KeyInfo{}, err
	}
	if _, err := r.readString(); err != nil { // kdfoptions
		return KeyInfo{}, err
	}
	if string(cipherName) != "none" || string(kdfName) != "none" {
		return KeyInfo{}, fmt.Errorf("encrypted private key (%s/%s) is not supported here", cipherName, kdfName)
	}
	numKeys, err := r.readUint32()
	if err != nil || numKeys != 1 {
		return KeyInfo{}, errors.New("expected exactly 1 key in OpenSSH private key")
	}
	pubBlob, err := r.readString()
	if err != nil {
		return KeyInfo{}, err
	}
	privSection, err := r.readString()
	if err != nil {
		return KeyInfo{}, err
	}
	if r.remaining() != 0 {
		return KeyInfo{}, errors.New("trailing bytes in OpenSSH private key")
	}
	if len(privSection)%8 != 0 {
		return KeyInfo{}, errors.New("private key section is not 8-byte aligned")
	}

	pr := wireReader{b: privSection}
	c1, err := pr.readUint32()
	if err != nil {
		return KeyInfo{}, err
	}
	c2, err := pr.readUint32()
	if err != nil || c1 != c2 {
		return KeyInfo{}, errors.New("OpenSSH private key checkint mismatch")
	}
	privTypeBytes, err := pr.readString()
	if err != nil {
		return KeyInfo{}, err
	}
	privType := string(privTypeBytes)

	switch privType {
	case "ssh-ed25519":
		pub, err := pr.readString()
		if err != nil || len(pub) != 32 {
			return KeyInfo{}, errors.New("invalid Ed25519 public key in private section")
		}
		priv, err := pr.readString()
		if err != nil || len(priv) != 64 {
			return KeyInfo{}, errors.New("invalid Ed25519 private key length")
		}
		if !bytes.Equal(priv[32:], pub) {
			return KeyInfo{}, errors.New("Ed25519 private key suffix does not match public key")
		}
		derived := ed25519.NewKeyFromSeed(priv[:32])
		if !bytes.Equal(derived[32:], pub) {
			return KeyInfo{}, errors.New("Ed25519 seed does not derive public key")
		}
	case "ecdsa-sha2-nistp256", "ecdsa-sha2-nistp384":
		if _, err := pr.readString(); err != nil { // curve
			return KeyInfo{}, err
		}
		if _, err := pr.readString(); err != nil { // point
			return KeyInfo{}, err
		}
		if _, err := pr.readString(); err != nil { // scalar d
			return KeyInfo{}, err
		}
	case "ssh-rsa":
		for range 6 { // n, e, d, iqmp, p, q
			if _, err := pr.readString(); err != nil {
				return KeyInfo{}, err
			}
		}
	default:
		return KeyInfo{}, fmt.Errorf("unsupported private key type %q", privType)
	}

	commentBytes, err := pr.readString()
	if err != nil {
		return KeyInfo{}, err
	}
	// Verify deterministic 1, 2, 3, ... padding.
	pad := pr.b[pr.off:]
	for i, b := range pad {
		if int(b) != i+1 {
			return KeyInfo{}, errors.New("invalid OpenSSH private key padding")
		}
	}

	return inspectKeyBlob(privType, pubBlob, string(commentBytes))
}

// Randomart renders OpenSSH's 17x9 Drunken Bishop ASCII visualization for a
// SHA-256 digest, matching `ssh-keygen -lv`.
func Randomart(digest []byte, alg string, bits int) string {
	const (
		width  = 17
		height = 9
		chars  = " .o+=*BOX@%&#/^SE"
	)
	var field [height][width]byte
	x, y := width/2, height/2 // (8, 4)

	for _, b := range digest {
		v := b
		for range 4 {
			if v&0x01 != 0 {
				x++
			} else {
				x--
			}
			if v&0x02 != 0 {
				y++
			} else {
				y--
			}
			x = max(0, min(width-1, x))
			y = max(0, min(height-1, y))
			if field[y][x] < 14 {
				field[y][x]++
			}
			v >>= 2
		}
	}
	field[height/2][width/2] = 15 // 'S'
	field[y][x] = 16              // 'E'

	var out strings.Builder
	out.WriteString(randomartBorder(fmt.Sprintf("[%s %d]", alg, bits), width))
	out.WriteByte('\n')
	for row := range height {
		out.WriteByte('|')
		for col := range width {
			out.WriteByte(chars[field[row][col]])
		}
		out.WriteString("|\n")
	}
	out.WriteString(randomartBorder("[SHA256]", width))
	return out.String()
}

func randomartBorder(label string, width int) string {
	if len(label) > width {
		label = label[:width]
	}
	left := (width - len(label)) / 2
	right := width - len(label) - left
	return "+" + strings.Repeat("-", left) + label + strings.Repeat("-", right) + "+"
}

func sanitizeComment(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", ""))
}

func randomUint32() (uint32, error) {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(buf[:]), nil
}

func appendUint32(dst []byte, v uint32) []byte {
	return binary.BigEndian.AppendUint32(dst, v)
}

func appendString(dst, s []byte) []byte {
	dst = appendUint32(dst, uint32(len(s)))
	return append(dst, s...)
}

func appendMPIntBytes(dst, raw []byte) []byte {
	for len(raw) > 0 && raw[0] == 0 {
		raw = raw[1:]
	}
	if len(raw) == 0 {
		return appendUint32(dst, 0)
	}
	if raw[0]&0x80 != 0 {
		dst = appendUint32(dst, uint32(len(raw)+1))
		dst = append(dst, 0)
		return append(dst, raw...)
	}
	return appendString(dst, raw)
}

func appendMPInt(dst []byte, n *big.Int) []byte {
	if n == nil || n.Sign() == 0 {
		return appendUint32(dst, 0)
	}
	return appendMPIntBytes(dst, n.Bytes())
}

func encodeEd25519Pub(pub ed25519.PublicKey) []byte {
	var out []byte
	out = appendString(out, []byte("ssh-ed25519"))
	out = appendString(out, pub)
	return out
}

func encodeEd25519Priv(pub ed25519.PublicKey, priv ed25519.PrivateKey) []byte {
	var out []byte
	out = appendString(out, []byte("ssh-ed25519"))
	out = appendString(out, pub)
	out = appendString(out, priv)
	return out
}

func encodeECDSAPair(keyType, curveName string, priv *ecdsa.PrivateKey) (pubBlob, privBody []byte, err error) {
	ecdhKey, err := priv.ECDH()
	if err != nil {
		return nil, nil, err
	}
	point := ecdhKey.PublicKey().Bytes()
	pubBlob = appendString(pubBlob, []byte(keyType))
	pubBlob = appendString(pubBlob, []byte(curveName))
	pubBlob = appendString(pubBlob, point)

	privBody = appendString(privBody, []byte(keyType))
	privBody = appendString(privBody, []byte(curveName))
	privBody = appendString(privBody, point)
	privBody = appendMPIntBytes(privBody, ecdhKey.Bytes())
	return pubBlob, privBody, nil
}

func encodeRSAPair(priv *rsa.PrivateKey) (pubBlob, privBody []byte) {
	e := big.NewInt(int64(priv.E))
	pubBlob = appendString(pubBlob, []byte("ssh-rsa"))
	pubBlob = appendMPInt(pubBlob, e)
	pubBlob = appendMPInt(pubBlob, priv.N)

	iqmp := new(big.Int).ModInverse(priv.Primes[1], priv.Primes[0])
	privBody = appendString(privBody, []byte("ssh-rsa"))
	privBody = appendMPInt(privBody, priv.N)
	privBody = appendMPInt(privBody, e)
	privBody = appendMPInt(privBody, priv.D)
	privBody = appendMPInt(privBody, iqmp)
	privBody = appendMPInt(privBody, priv.Primes[0])
	privBody = appendMPInt(privBody, priv.Primes[1])
	return pubBlob, privBody
}

func formatOpenSSHPrivateKey(pubBlob, privBody []byte, comment string, checkInt uint32) string {
	var privSection []byte
	privSection = appendUint32(privSection, checkInt)
	privSection = appendUint32(privSection, checkInt)
	privSection = append(privSection, privBody...)
	privSection = appendString(privSection, []byte(comment))
	for pad := byte(1); len(privSection)%8 != 0; pad++ {
		privSection = append(privSection, pad)
	}

	var raw []byte
	raw = append(raw, openSSHKeyMagic...)
	raw = appendString(raw, []byte("none"))
	raw = appendString(raw, []byte("none"))
	raw = appendString(raw, nil)
	raw = appendUint32(raw, 1)
	raw = appendString(raw, pubBlob)
	raw = appendString(raw, privSection)

	b64 := base64.StdEncoding.EncodeToString(raw)
	var pemOut strings.Builder
	pemOut.WriteString(openSSHPrivBegin)
	pemOut.WriteByte('\n')
	for i := 0; i < len(b64); i += 70 {
		end := min(i+70, len(b64))
		pemOut.WriteString(b64[i:end])
		pemOut.WriteByte('\n')
	}
	pemOut.WriteString(openSSHPrivEnd)
	pemOut.WriteByte('\n')
	return pemOut.String()
}

func colonHexLower(b []byte) string {
	const hexChars = "0123456789abcdef"
	if len(b) == 0 {
		return ""
	}
	out := make([]byte, len(b)*3-1)
	for i, v := range b {
		out[i*3] = hexChars[v>>4]
		out[i*3+1] = hexChars[v&0x0f]
		if i < len(b)-1 {
			out[i*3+2] = ':'
		}
	}
	return string(out)
}

type wireReader struct {
	b   []byte
	off int
}

func (r *wireReader) remaining() int {
	return len(r.b) - r.off
}

func (r *wireReader) readUint32() (uint32, error) {
	if r.remaining() < 4 {
		return 0, errors.New("unexpected end of SSH key data")
	}
	v := binary.BigEndian.Uint32(r.b[r.off : r.off+4])
	r.off += 4
	return v, nil
}

func (r *wireReader) readString() ([]byte, error) {
	n, err := r.readUint32()
	if err != nil {
		return nil, err
	}
	if uint64(n) > uint64(r.remaining()) {
		return nil, errors.New("truncated SSH wire field")
	}
	out := r.b[r.off : r.off+int(n)]
	r.off += int(n)
	return out, nil
}
