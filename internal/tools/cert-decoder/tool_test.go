package certdecoder

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/certtool"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPage(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`id="cert-drop"`, `id="cert-input"`, `id="cert-sample"`, `id="cert-clear"`,
		`id="cert-status"`, `id="cert-details-body"`, `id="cert-sans"`, `id="cert-usages"`,
		`id="cert-fp-sha256"`, `id="cert-fp-sha1"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
}

func TestScriptMatchesEngine(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	caKey, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(0x01020304),
		Subject:               pkix.Name{CommonName: "Root CA", Organization: []string{"LibreUtils"}, Country: []string{"US"}},
		NotBefore:             now.Add(-48 * time.Hour),
		NotAfter:              now.Add(400 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})

	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	uri, _ := url.Parse("https://libreutils.org/id")
	leafTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(0x8899AABBCCDD),
		Subject:               pkix.Name{CommonName: "app.example.org", Organization: []string{"Example Corp"}},
		NotBefore:             now.Add(-24 * time.Hour),
		NotAfter:              now.Add(10 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
		DNSNames:              []string{"app.example.org", "*.app.example.org"},
		IPAddresses:           []net.IP{net.ParseIP("192.0.2.42"), net.ParseIP("2001:db8::1")},
		EmailAddresses:        []string{"admin@example.org"},
		URIs:                  []*url.URL{uri},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, caTmpl, &rsaKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	leafPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER})

	edPub, edPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	edTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(9),
		Subject:      pkix.Name{CommonName: "expired-ed.example"},
		NotBefore:    now.Add(-20 * 24 * time.Hour),
		NotAfter:     now.Add(-3 * 24 * time.Hour),
	}
	edDER, err := x509.CreateCertificate(rand.Reader, edTmpl, edTmpl, edPub, edPriv)
	if err != nil {
		t.Fatal(err)
	}
	edPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: edDER})

	chainPEM := append(append([]byte{}, leafPEM...), caPEM...)

	type inputCase struct {
		Name   string
		Data   []byte
		NowSec int64
	}
	cases := []inputCase{
		{"chain PEM", chainPEM, now.Unix()},
		{"raw DER leaf", leafDER, now.Unix()},
		{"expired Ed25519", edPEM, now.Unix()},
		{"empty", []byte("   "), now.Unix()},
		{"private key", []byte("-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"), now.Unix()},
		{"csr", []byte("-----BEGIN CERTIFICATE REQUEST-----\nAAAA\n-----END CERTIFICATE REQUEST-----\n"), now.Unix()},
		{"broken PEM", []byte("-----BEGIN CERTIFICATE-----\nAAAA\n"), now.Unix()},
		{"truncated DER", []byte{0x30, 0x82, 0x01, 0x00, 0x30, 0x02}, now.Unix()},
		{"chain PEM with CRLF line ends", bytes.ReplaceAll(chainPEM, []byte("\n"), []byte("\r\n")), now.Unix()},
		{"text before and between blocks", append(append([]byte("Subject: x\n"), leafPEM...), append([]byte("\nsome note\n"), caPEM...)...), now.Unix()},
		// Thousands of BEGIN lines and no END: this must fail at once, not
		// after a scan to the end of the text for each of them.
		{"many BEGIN lines and no END", bytes.Repeat([]byte("-----BEGIN CERTIFICATE-----\nAAAA\n"), 20_000), now.Unix()},
		{"many BEGIN lines of different labels", []byte(manyLabels(5_000)), now.Unix()},
	}

	reqCases := make([]map[string]any, len(cases))
	for i, c := range cases {
		reqCases[i] = map[string]any{
			"dataBase64": base64.StdEncoding.EncodeToString(c.Data),
			"nowUnix":    c.NowSec,
		}
	}

	type jsCert struct {
		Version            int    `json:"version"`
		SerialNumber       string `json:"serialNumber"`
		Subject            string `json:"subject"`
		Issuer             string `json:"issuer"`
		CommonName         string `json:"commonName"`
		IsSelfSigned       bool   `json:"isSelfSigned"`
		NotBefore          string `json:"notBefore"`
		NotAfter           string `json:"notAfter"`
		ValidityState      string `json:"validityState"`
		ValidityDetail     string `json:"validityDetail"`
		PublicKeyAlgorithm string `json:"publicKeyAlgorithm"`
		PublicKeyBits      int    `json:"publicKeyBits"`
		PublicKeyDetail    string `json:"publicKeyDetail"`
		SignatureAlgorithm string `json:"signatureAlgorithm"`
		SANs               []struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		} `json:"sans"`
		KeyUsage         []string `json:"keyUsage"`
		ExtKeyUsage      []string `json:"extKeyUsage"`
		BasicConstraints struct {
			Present       bool `json:"present"`
			IsCA          bool `json:"isCA"`
			HasMaxPathLen bool `json:"hasMaxPathLen"`
			MaxPathLen    int  `json:"maxPathLen"`
		} `json:"basicConstraints"`
		FingerprintSHA256 string `json:"fingerprintSHA256"`
		FingerprintSHA1   string `json:"fingerprintSHA1"`
	}

	var got struct {
		Results []struct {
			Value []jsCert `json:"value"`
			Error string   `json:"error"`
		} `json:"results"`
	}
	jstest.Run(t, "testdata/parity.mjs", map[string]any{"cases": reqCases}, &got)

	for i, tc := range cases {
		want, err := certtool.Parse(tc.Data, time.Unix(tc.NowSec, 0))
		js := got.Results[i]
		if err != nil {
			if js.Error == "" {
				t.Errorf("%s: Go errored (%v), JS accepted", tc.Name, err)
			}
			continue
		}
		if js.Error != "" {
			t.Errorf("%s: JS errored (%q), Go succeeded", tc.Name, js.Error)
			continue
		}
		if len(js.Value) != len(want) {
			t.Fatalf("%s: JS returned %d certs, Go %d", tc.Name, len(js.Value), len(want))
		}
		for j, w := range want {
			g := js.Value[j]
			if g.Version != w.Version || g.SerialNumber != w.SerialNumber || g.Subject != w.Subject ||
				g.Issuer != w.Issuer || g.CommonName != w.CommonName || g.IsSelfSigned != w.IsSelfSigned ||
				g.NotBefore != w.NotBefore || g.NotAfter != w.NotAfter ||
				g.ValidityState != w.ValidityState || g.ValidityDetail != w.ValidityDetail ||
				g.PublicKeyAlgorithm != w.PublicKeyAlgorithm || g.PublicKeyBits != w.PublicKeyBits ||
				g.PublicKeyDetail != w.PublicKeyDetail || g.SignatureAlgorithm != w.SignatureAlgorithm ||
				g.FingerprintSHA256 != w.FingerprintSHA256 || g.FingerprintSHA1 != w.FingerprintSHA1 {
				t.Errorf("%s[%d] field mismatch:\n JS: %+v\n Go: %+v", tc.Name, j, g, w)
			}
			if !slices.Equal(g.KeyUsage, w.KeyUsage) || !slices.Equal(g.ExtKeyUsage, w.ExtKeyUsage) {
				t.Errorf("%s[%d] usages mismatch: JS=(%v, %v) Go=(%v, %v)", tc.Name, j, g.KeyUsage, g.ExtKeyUsage, w.KeyUsage, w.ExtKeyUsage)
			}
			if g.BasicConstraints.Present != w.BasicConstraints.Present || g.BasicConstraints.IsCA != w.BasicConstraints.IsCA ||
				g.BasicConstraints.HasMaxPathLen != w.BasicConstraints.HasMaxPathLen || g.BasicConstraints.MaxPathLen != w.BasicConstraints.MaxPathLen {
				t.Errorf("%s[%d] BasicConstraints mismatch: JS=%+v Go=%+v", tc.Name, j, g.BasicConstraints, w.BasicConstraints)
			}
			if len(g.SANs) != len(w.SANs) {
				t.Errorf("%s[%d] SAN count: JS=%d Go=%d", tc.Name, j, len(g.SANs), len(w.SANs))
			} else {
				for k := range w.SANs {
					if g.SANs[k].Type != w.SANs[k].Type || g.SANs[k].Value != w.SANs[k].Value {
						t.Errorf("%s[%d] SAN[%d]: JS=%+v Go=%+v", tc.Name, j, k, g.SANs[k], w.SANs[k])
					}
				}
			}
		}
	}
}

// manyLabels is n BEGIN lines, each with a label of its own and none closed.
func manyLabels(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "-----BEGIN CERT %d-----\nAAAA\n", i)
	}
	return b.String()
}
