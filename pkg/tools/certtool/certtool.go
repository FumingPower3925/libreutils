// Package certtool decodes X.509 SSL/TLS certificates and chains from PEM or
// raw DER bytes and computes SHA-256 and SHA-1 fingerprints.
//
// The package is pure Go on top of the standard library: no syscall/js and no
// external modules.
package certtool

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // SHA-1 certificate fingerprints are widely used for legacy comparison alongside SHA-256.
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Limits guarding parser memory and chain depth.
const (
	MaxInputBytes = 1 << 20 // 1 MiB
	MaxChainLen   = 32
)

// Validity states returned by ClassifyValidity.
const (
	ValidityValid       = "valid"
	ValidityExpiring    = "expiring"
	ValidityExpired     = "expired"
	ValidityNotYetValid = "not-yet-valid"
)

// SANEntry is one Subject Alternative Name entry.
type SANEntry struct {
	Type  string // "DNS", "IP", "Email", or "URI"
	Value string
}

// BasicConstraintsInfo holds decoded X.509 basic constraints.
type BasicConstraintsInfo struct {
	Present       bool
	IsCA          bool
	HasMaxPathLen bool
	MaxPathLen    int
}

// CertInfo holds the decoded fields of a single X.509 certificate.
type CertInfo struct {
	Version            int
	SerialNumber       string
	Subject            string
	Issuer             string
	CommonName         string
	IsSelfSigned       bool
	NotBefore          string
	NotAfter           string
	NotBeforeUnix      int64
	NotAfterUnix       int64
	ValidityState      string
	ValidityDetail     string
	PublicKeyAlgorithm string
	PublicKeyBits      int
	PublicKeyDetail    string
	SignatureAlgorithm string
	SANs               []SANEntry
	KeyUsage           []string
	ExtKeyUsage        []string
	BasicConstraints   BasicConstraintsInfo
	FingerprintSHA256  string
	FingerprintSHA1    string
}

// Parse decodes one or more X.509 certificates from PEM text (single cert or
// chain) or raw DER bytes, evaluating validity relative to now.
func Parse(input []byte, now time.Time) ([]CertInfo, error) {
	if len(input) > MaxInputBytes {
		return nil, fmt.Errorf("input exceeds maximum size of %d bytes", MaxInputBytes)
	}
	trimmed := bytes.TrimSpace(input)
	if len(trimmed) == 0 {
		return nil, errors.New("certificate input is empty")
	}

	if bytes.Contains(trimmed, []byte("-----BEGIN ")) {
		return parsePEM(trimmed, now)
	}
	// Try raw DER (must begin with ASN.1 SEQUENCE tag 0x30).
	if trimmed[0] != 0x30 {
		return nil, errors.New("input is neither PEM text nor a DER-encoded X.509 certificate")
	}
	info, err := parseDER(input, now)
	if err != nil {
		return nil, fmt.Errorf("malformed DER certificate: %w", err)
	}
	return []CertInfo{info}, nil
}

func parsePEM(data []byte, now time.Time) ([]CertInfo, error) {
	upper := string(bytes.ToUpper(data))
	if strings.Contains(upper, "PRIVATE KEY-----") {
		return nil, errors.New("this looks like a private key, not a certificate — never share private keys; paste a public certificate instead")
	}
	if strings.Contains(upper, "CERTIFICATE REQUEST-----") {
		return nil, errors.New("this is a certificate signing request (CSR), not a signed certificate")
	}

	var certs []CertInfo
	rest := data
	for {
		block, remaining := pem.Decode(rest)
		if block == nil {
			if len(certs) == 0 {
				return nil, errors.New("malformed PEM block: missing or corrupted -----BEGIN/END CERTIFICATE-----")
			}
			// Check if leftover non-whitespace looks like a broken BEGIN block.
			if bytes.Contains(bytes.TrimSpace(remaining), []byte("-----BEGIN ")) {
				return nil, errors.New("malformed PEM block in certificate chain")
			}
			break
		}
		rest = remaining

		blockType := strings.ToUpper(strings.TrimSpace(block.Type))
		if strings.Contains(blockType, "PRIVATE KEY") {
			return nil, errors.New("this looks like a private key, not a certificate — never share private keys; paste a public certificate instead")
		}
		if blockType != "CERTIFICATE" && blockType != "X509 CERTIFICATE" && blockType != "TRUSTED CERTIFICATE" {
			return nil, fmt.Errorf("unsupported PEM block type %q (expected CERTIFICATE)", block.Type)
		}
		if len(certs) >= MaxChainLen {
			return nil, fmt.Errorf("certificate chain exceeds maximum of %d certificates", MaxChainLen)
		}
		info, err := parseDER(block.Bytes, now)
		if err != nil {
			return nil, fmt.Errorf("certificate #%d: %w", len(certs)+1, err)
		}
		certs = append(certs, info)
	}
	if len(certs) == 0 {
		return nil, errors.New("no certificate blocks found in PEM input")
	}
	return certs, nil
}

func parseDER(der []byte, now time.Time) (CertInfo, error) {
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return CertInfo{}, err
	}

	sha256Sum := sha256.Sum256(cert.Raw)
	sha1Sum := sha1.Sum(cert.Raw) //nolint:gosec // SHA-1 fingerprint for legacy certificate matching.

	pubAlg, pubBits, pubDetail := describePublicKey(cert)
	state, detail := ClassifyValidity(cert.NotBefore, cert.NotAfter, now)

	var bc BasicConstraintsInfo
	if cert.BasicConstraintsValid {
		bc.Present = true
		bc.IsCA = cert.IsCA
		if cert.MaxPathLen > 0 || cert.MaxPathLenZero {
			bc.HasMaxPathLen = true
			bc.MaxPathLen = cert.MaxPathLen
		}
	}

	var sans []SANEntry
	for _, dns := range cert.DNSNames {
		sans = append(sans, SANEntry{Type: "DNS", Value: dns})
	}
	for _, ip := range cert.IPAddresses {
		sans = append(sans, SANEntry{Type: "IP", Value: ip.String()})
	}
	for _, email := range cert.EmailAddresses {
		sans = append(sans, SANEntry{Type: "Email", Value: email})
	}
	for _, u := range cert.URIs {
		sans = append(sans, SANEntry{Type: "URI", Value: u.String()})
	}

	return CertInfo{
		Version:            cert.Version,
		SerialNumber:       formatSerial(cert.SerialNumber.Bytes()),
		Subject:            formatName(cert.Subject),
		Issuer:             formatName(cert.Issuer),
		CommonName:         cert.Subject.CommonName,
		IsSelfSigned:       bytes.Equal(cert.RawSubject, cert.RawIssuer),
		NotBefore:          cert.NotBefore.UTC().Format("2006-01-02T15:04:05Z"),
		NotAfter:           cert.NotAfter.UTC().Format("2006-01-02T15:04:05Z"),
		NotBeforeUnix:      cert.NotBefore.UTC().Unix(),
		NotAfterUnix:       cert.NotAfter.UTC().Unix(),
		ValidityState:      state,
		ValidityDetail:     detail,
		PublicKeyAlgorithm: pubAlg,
		PublicKeyBits:      pubBits,
		PublicKeyDetail:    pubDetail,
		SignatureAlgorithm: formatSigAlg(cert.SignatureAlgorithm),
		SANs:               sans,
		KeyUsage:           formatKeyUsage(cert.KeyUsage),
		ExtKeyUsage:        formatExtKeyUsage(cert.ExtKeyUsage, cert.UnknownExtKeyUsage),
		BasicConstraints:   bc,
		FingerprintSHA256:  colonHex(sha256Sum[:]),
		FingerprintSHA1:    colonHex(sha1Sum[:]),
	}, nil
}

// ClassifyValidity returns the validity state ("valid", "expiring", "expired",
// or "not-yet-valid") and a human-readable countdown string relative to now.
func ClassifyValidity(notBefore, notAfter, now time.Time) (state, detail string) {
	nowSec := now.UTC().Unix()
	nbSec := notBefore.UTC().Unix()
	naSec := notAfter.UTC().Unix()

	if nowSec < nbSec {
		return ValidityNotYetValid, "Not valid for " + formatDuration(nbSec-nowSec)
	}
	if nowSec > naSec {
		return ValidityExpired, "Expired " + formatDuration(nowSec-naSec) + " ago"
	}
	rem := naSec - nowSec
	if rem <= 30*86400 {
		return ValidityExpiring, "Expires in " + formatDuration(rem)
	}
	return ValidityValid, "Expires in " + formatDuration(rem)
}

func formatDuration(seconds int64) string {
	if seconds < 0 {
		seconds = -seconds
	}
	if seconds < 60 {
		if seconds == 1 {
			return "1 second"
		}
		return fmt.Sprintf("%d seconds", seconds)
	}
	if seconds < 3600 {
		m := seconds / 60
		if m == 1 {
			return "1 minute"
		}
		return fmt.Sprintf("%d minutes", m)
	}
	if seconds < 86400 {
		h := seconds / 3600
		if h == 1 {
			return "1 hour"
		}
		return fmt.Sprintf("%d hours", h)
	}
	d := int64(math.Floor(float64(seconds) / 86400))
	if d == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", d)
}

func formatSerial(b []byte) string {
	for len(b) > 1 && b[0] == 0 {
		b = b[1:]
	}
	if len(b) == 0 {
		return "00"
	}
	return colonHex(b)
}

func colonHex(b []byte) string {
	const hexChars = "0123456789ABCDEF"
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

var dnOIDNames = map[string]string{
	"2.5.4.3":              "CN",
	"2.5.4.5":              "SERIALNUMBER",
	"2.5.4.6":              "C",
	"2.5.4.7":              "L",
	"2.5.4.8":              "ST",
	"2.5.4.9":              "STREET",
	"2.5.4.10":             "O",
	"2.5.4.11":             "OU",
	"1.2.840.113549.1.9.1": "E",
}

func formatName(name pkix.Name) string {
	if len(name.Names) == 0 {
		return "(empty)"
	}
	parts := make([]string, 0, len(name.Names))
	for _, atv := range name.Names {
		oid := atv.Type.String()
		label, ok := dnOIDNames[oid]
		if !ok {
			label = oid
		}
		parts = append(parts, fmt.Sprintf("%s=%v", label, atv.Value))
	}
	return strings.Join(parts, ", ")
}

func describePublicKey(cert *x509.Certificate) (alg string, bits int, detail string) {
	switch pub := cert.PublicKey.(type) {
	case *rsa.PublicKey:
		bits = pub.N.BitLen()
		return "RSA", bits, fmt.Sprintf("RSA (%d bits)", bits)
	case *ecdsa.PublicKey:
		bits = pub.Curve.Params().BitSize
		curve := pub.Curve.Params().Name
		return "ECDSA", bits, fmt.Sprintf("ECDSA %s (%d bits)", curve, bits)
	case ed25519.PublicKey:
		return "Ed25519", 256, "Ed25519 (256 bits)"
	default:
		return cert.PublicKeyAlgorithm.String(), 0, cert.PublicKeyAlgorithm.String()
	}
}

func formatSigAlg(alg x509.SignatureAlgorithm) string {
	switch alg {
	case x509.MD5WithRSA:
		return "MD5-RSA"
	case x509.SHA1WithRSA:
		return "SHA1-RSA"
	case x509.SHA256WithRSA:
		return "SHA256-RSA"
	case x509.SHA384WithRSA:
		return "SHA384-RSA"
	case x509.SHA512WithRSA:
		return "SHA512-RSA"
	case x509.SHA256WithRSAPSS, x509.SHA384WithRSAPSS, x509.SHA512WithRSAPSS:
		return "RSA-PSS"
	case x509.ECDSAWithSHA1:
		return "ECDSA-SHA1"
	case x509.ECDSAWithSHA256:
		return "ECDSA-SHA256"
	case x509.ECDSAWithSHA384:
		return "ECDSA-SHA384"
	case x509.ECDSAWithSHA512:
		return "ECDSA-SHA512"
	case x509.PureEd25519:
		return "Ed25519"
	default:
		return alg.String()
	}
}

func formatKeyUsage(ku x509.KeyUsage) []string {
	type entry struct {
		bit  x509.KeyUsage
		name string
	}
	table := []entry{
		{x509.KeyUsageDigitalSignature, "Digital Signature"},
		{x509.KeyUsageContentCommitment, "Content Commitment"},
		{x509.KeyUsageKeyEncipherment, "Key Encipherment"},
		{x509.KeyUsageDataEncipherment, "Data Encipherment"},
		{x509.KeyUsageKeyAgreement, "Key Agreement"},
		{x509.KeyUsageCertSign, "Certificate Sign"},
		{x509.KeyUsageCRLSign, "CRL Sign"},
		{x509.KeyUsageEncipherOnly, "Encipher Only"},
		{x509.KeyUsageDecipherOnly, "Decipher Only"},
	}
	var out []string
	for _, e := range table {
		if ku&e.bit != 0 {
			out = append(out, e.name)
		}
	}
	return out
}

var extKeyUsageNames = map[x509.ExtKeyUsage]string{
	x509.ExtKeyUsageAny:                        "Any Extended Key Usage",
	x509.ExtKeyUsageServerAuth:                 "Server Auth",
	x509.ExtKeyUsageClientAuth:                 "Client Auth",
	x509.ExtKeyUsageCodeSigning:                "Code Signing",
	x509.ExtKeyUsageEmailProtection:            "Email Protection",
	x509.ExtKeyUsageIPSECEndSystem:             "IPsec End System",
	x509.ExtKeyUsageIPSECTunnel:                "IPsec Tunnel",
	x509.ExtKeyUsageIPSECUser:                  "IPsec User",
	x509.ExtKeyUsageTimeStamping:               "Time Stamping",
	x509.ExtKeyUsageOCSPSigning:                "OCSP Signing",
	x509.ExtKeyUsageMicrosoftServerGatedCrypto: "Microsoft SGC",
	x509.ExtKeyUsageNetscapeServerGatedCrypto:  "Netscape SGC",
}

func formatExtKeyUsage(known []x509.ExtKeyUsage, unknown []asn1.ObjectIdentifier) []string {
	var out []string
	for _, k := range known {
		if name, ok := extKeyUsageNames[k]; ok {
			out = append(out, name)
		}
	}
	for _, oid := range unknown {
		out = append(out, oid.String())
	}
	return out
}
