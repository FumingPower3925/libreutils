package certtool

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func makeTestCert(t *testing.T, key any, tmpl, parent *x509.Certificate, pub, signer any) ([]byte, []byte) {
	t.Helper()
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, signer)
	if err != nil {
		t.Fatalf("CreateCertificate(%T): %v", key, err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return der, pemBytes
}

func TestParseChainAndKeyTypes(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	caKey, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(0x01020304),
		Subject:               pkix.Name{CommonName: "LibreUtils Test Root CA", Organization: []string{"LibreUtils"}, Country: []string{"US"}},
		NotBefore:             now.Add(-24 * time.Hour),
		NotAfter:              now.Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1,
	}
	_, caPEM := makeTestCert(t, caKey, caTmpl, caTmpl, &caKey.PublicKey, caKey)

	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	uri, _ := url.Parse("spiffe://cluster.local/ns/default/sa/web")
	leafTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(0x7F8091A2B3),
		Subject:               pkix.Name{CommonName: "example.com", Organization: []string{"Example Org"}},
		NotBefore:             now.Add(-24 * time.Hour),
		NotAfter:              now.Add(15 * 24 * time.Hour), // expiring soon (<= 30 days)
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
		DNSNames:              []string{"example.com", "*.example.com"},
		IPAddresses:           []net.IP{net.ParseIP("192.0.2.10"), net.ParseIP("2001:db8::1")},
		EmailAddresses:        []string{"ops@example.com"},
		URIs:                  []*url.URL{uri},
	}
	leafDER, leafPEM := makeTestCert(t, rsaKey, leafTmpl, caTmpl, &rsaKey.PublicKey, caKey)

	// Parse PEM chain (leaf + CA).
	chain := append(append([]byte{}, leafPEM...), caPEM...)
	certs, err := Parse(chain, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(certs) != 2 {
		t.Fatalf("got %d certs, want 2", len(certs))
	}

	leaf := certs[0]
	if leaf.Version != 3 || leaf.SerialNumber != "7F:80:91:A2:B3" || leaf.CommonName != "example.com" || leaf.IsSelfSigned {
		t.Errorf("leaf basics = %+v", leaf)
	}
	if leaf.ValidityState != ValidityExpiring || leaf.ValidityDetail != "Expires in 15 days" {
		t.Errorf("leaf validity = %q / %q", leaf.ValidityState, leaf.ValidityDetail)
	}
	if leaf.PublicKeyAlgorithm != "RSA" || leaf.PublicKeyBits != 2048 || leaf.SignatureAlgorithm != "ECDSA-SHA384" {
		t.Errorf("leaf key/sig = %q %d %q", leaf.PublicKeyAlgorithm, leaf.PublicKeyBits, leaf.SignatureAlgorithm)
	}
	if len(leaf.SANs) != 6 {
		t.Errorf("leaf SANs = %+v, want 6", leaf.SANs)
	}
	if !slices.Equal(leaf.KeyUsage, []string{"Digital Signature", "Key Encipherment"}) {
		t.Errorf("leaf KeyUsage = %v", leaf.KeyUsage)
	}
	if !slices.Equal(leaf.ExtKeyUsage, []string{"Server Auth", "Client Auth"}) {
		t.Errorf("leaf ExtKeyUsage = %v", leaf.ExtKeyUsage)
	}
	if !leaf.BasicConstraints.Present || leaf.BasicConstraints.IsCA {
		t.Errorf("leaf BasicConstraints = %+v", leaf.BasicConstraints)
	}
	if len(strings.Split(leaf.FingerprintSHA256, ":")) != 32 || len(strings.Split(leaf.FingerprintSHA1, ":")) != 20 {
		t.Errorf("fingerprints wrong length: sha256=%q sha1=%q", leaf.FingerprintSHA256, leaf.FingerprintSHA1)
	}

	ca := certs[1]
	if !ca.IsSelfSigned || !ca.BasicConstraints.IsCA || !ca.BasicConstraints.HasMaxPathLen || ca.BasicConstraints.MaxPathLen != 1 {
		t.Errorf("ca = %+v", ca)
	}
	if ca.PublicKeyDetail != "ECDSA P-384 (384 bits)" || ca.ValidityState != ValidityValid {
		t.Errorf("ca key/validity = %q / %q", ca.PublicKeyDetail, ca.ValidityState)
	}

	// Raw DER matches PEM leaf byte-for-byte.
	derCerts, err := Parse(leafDER, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(derCerts) != 1 || derCerts[0].FingerprintSHA256 != leaf.FingerprintSHA256 {
		t.Errorf("DER parse mismatch: %+v", derCerts)
	}

	// Ed25519 expired certificate.
	edPub, edPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	expTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "expired.example"},
		NotBefore:    now.Add(-10 * 24 * time.Hour),
		NotAfter:     now.Add(-2 * 24 * time.Hour),
	}
	_, edPEM := makeTestCert(t, edPriv, expTmpl, expTmpl, edPub, edPriv)
	edCerts, err := Parse(edPEM, now)
	if err != nil {
		t.Fatal(err)
	}
	if edCerts[0].PublicKeyDetail != "Ed25519 (256 bits)" || edCerts[0].SignatureAlgorithm != "Ed25519" ||
		edCerts[0].ValidityState != ValidityExpired || edCerts[0].ValidityDetail != "Expired 2 days ago" {
		t.Errorf("ed25519 cert = %+v", edCerts[0])
	}
}

func TestParseErrors(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"empty", []byte("   "), "empty"},
		{"private key", []byte("-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"), "private key"},
		{"rsa private key", []byte("-----BEGIN RSA PRIVATE KEY-----\nAAAA\n-----END RSA PRIVATE KEY-----\n"), "private key"},
		{"openssh private key", []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----\n"), "private key"},
		{"csr", []byte("-----BEGIN CERTIFICATE REQUEST-----\nAAAA\n-----END CERTIFICATE REQUEST-----\n"), "CSR"},
		{"broken pem", []byte("-----BEGIN CERTIFICATE-----\nAAAA\n"), "malformed PEM"},
		{"garbage text", []byte("hello world"), "neither PEM"},
		{"truncated der", []byte{0x30, 0x82, 0x01, 0x00, 0x30, 0x02}, "malformed DER"},
	}
	for _, tc := range cases {
		_, err := Parse(tc.in, now)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Parse() err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"))
	f.Add([]byte{0x30, 0x03, 0x02, 0x01, 0x00})
	f.Add([]byte("-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 64<<10 {
			return
		}
		_, _ = Parse(data, time.Unix(1700000000, 0))
	})
}
