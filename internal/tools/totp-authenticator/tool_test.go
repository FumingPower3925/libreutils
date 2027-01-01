package totpauthenticator

import (
	"bytes"
	"encoding/hex"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/totptool"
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
		`id="totp-mode"`, `id="totp-alg"`, `id="totp-secret"`, `id="totp-digits"`,
		`id="totp-period"`, `id="totp-counter"`, `id="totp-code"`, `id="totp-progress"`,
		`id="totp-built-uri"`, `id="totp-uri-input"`, `id="totp-uri-table"`,
		`id="totp-uri-load"`, "RFC 6238", "RFC 4226",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
}

func TestScriptMatchesEngine(t *testing.T) {
	secrets := []string{
		"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ",
		"jbsw-y3dp ehpk 3pxp\n",
		"MZXW6===",
		"",
		"   ---  ",
		"====",
		"JBSW=3DP",
		"JBSW1890",
		"A",
		"ABC",
		"MZXW6==",
	}

	type hotpCase struct {
		Secret  string `json:"secret"`
		Counter uint64 `json:"counter"`
		Digits  int    `json:"digits"`
		Alg     string `json:"alg"`
	}
	hotpCases := []hotpCase{
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 0, 6, "SHA1"},
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 1, 6, "SHA1"},
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 9, 6, "SHA1"},
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 1, 8, "SHA1"},
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQGEZA", 37037036, 8, "SHA256"},
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 0, 7, "SHA1"},
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 0, 6, "MD5"},
	}

	type totpCase struct {
		Secret string `json:"secret"`
		Unix   int64  `json:"unix"`
		Period int64  `json:"period"`
		Digits int    `json:"digits"`
		Alg    string `json:"alg"`
	}
	totpCases := []totpCase{
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 59, 30, 8, "SHA1"},
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 1111111109, 30, 8, "SHA1"},
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 1234567890, 30, 6, "SHA1"},
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 0, 30, 6, "SHA1"},
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 2000000000, 60, 6, "SHA256"},
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 2000000000, 30, 8, "SHA512"},
		{"GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", 100, 0, 6, "SHA1"},
	}

	uris := []string{
		"otpauth://totp/LibreUtils:alice%40example.com?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&issuer=LibreUtils&algorithm=SHA1&digits=6&period=30",
		"otpauth://hotp/Acme:bob@example.com?secret=JBSWY3DPEHPK3PXP&issuer=Other&algorithm=sha-256&digits=8&counter=42&period=30&foo=bar",
		"otpauth://totp/user@example.com?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&period=60",
		"",
		"https://example.com",
		"otpauth://motp/user?secret=JBSWY3DPEHPK3PXP",
		"otpauth://totp/user",
		"otpauth://totp/user?secret=INVALID189",
		"otpauth://totp/user?secret=JBSWY3DPEHPK3PXP&algorithm=MD5",
		"otpauth://totp/user?secret=JBSWY3DPEHPK3PXP&digits=7",
		"otpauth://totp/user?secret=JBSWY3DPEHPK3PXP&period=0",
		"otpauth://hotp/user?secret=JBSWY3DPEHPK3PXP",
		"otpauth://hotp/user?secret=JBSWY3DPEHPK3PXP&counter=-1",
	}

	type buildCase struct {
		Type      string `json:"type"`
		Issuer    string `json:"issuer"`
		Account   string `json:"account"`
		Secret    string `json:"secret"`
		Algorithm string `json:"algorithm"`
		Digits    int    `json:"digits"`
		Period    int64  `json:"period"`
		Counter   uint64 `json:"counter"`
	}
	builds := []buildCase{
		{"totp", "LibreUtils", "alice@example.com", "gezd-gnbv-gy3t-qojq-gezd-gnbv-gy3t-qojq", "SHA1", 6, 30, 0},
		{"hotp", "Acme Corp", "ops+1@example.com", "JBSWY3DPEHPK3PXP", "SHA256", 8, 0, 7},
		{"totp", "", "", "JBSWY3DPEHPK3PXP", "SHA512", 6, 45, 0},
		{"bad", "X", "Y", "JBSWY3DPEHPK3PXP", "SHA1", 6, 30, 0},
	}

	var got struct {
		Algorithms []string `json:"algorithms"`
		Secrets    []struct {
			Value *struct {
				Hex       string `json:"hex"`
				Canonical string `json:"canonical"`
			} `json:"value"`
			Error string `json:"error"`
		} `json:"secrets"`
		HOTP []struct {
			Value string `json:"value"`
			Error string `json:"error"`
		} `json:"hotp"`
		TOTP []struct {
			Value *struct {
				Previous    string `json:"previous"`
				Current     string `json:"current"`
				Next        string `json:"next"`
				Counter     uint64 `json:"counter"`
				Remaining   int64  `json:"remaining"`
				HasPrevious bool   `json:"hasPrevious"`
			} `json:"value"`
			Error string `json:"error"`
		} `json:"totp"`
		URIs []struct {
			Value *struct {
				Type        string   `json:"type"`
				Issuer      string   `json:"issuer"`
				Account     string   `json:"account"`
				Secret      string   `json:"secret"`
				SecretBytes int      `json:"secretBytes"`
				Algorithm   string   `json:"algorithm"`
				Digits      int      `json:"digits"`
				Period      int64    `json:"period"`
				Counter     uint64   `json:"counter"`
				Warnings    []string `json:"warnings"`
			} `json:"value"`
			Error string `json:"error"`
		} `json:"uris"`
		Builds []struct {
			Value string `json:"value"`
			Error string `json:"error"`
		} `json:"builds"`
	}

	jstest.Run(t, "testdata/parity.mjs", map[string]any{
		"secrets": secrets,
		"hotp":    hotpCases,
		"totp":    totpCases,
		"uris":    uris,
		"builds":  builds,
	}, &got)

	if !slices.Equal(got.Algorithms, totptool.Algorithms()) {
		t.Errorf("algorithms: JS %v != Go %v", got.Algorithms, totptool.Algorithms())
	}

	for i, s := range secrets {
		raw, canonical, err := totptool.DecodeSecret(s)
		js := got.Secrets[i]
		if err != nil {
			if js.Error == "" {
				t.Errorf("DecodeSecret(%q): Go errored (%v), JS accepted", s, err)
			}
			continue
		}
		if js.Value == nil || js.Value.Hex != hex.EncodeToString(raw) || js.Value.Canonical != canonical {
			t.Errorf("DecodeSecret(%q): JS=%+v (err=%q), Go=(%x, %q)", s, js.Value, js.Error, raw, canonical)
		}
	}

	for i, tc := range hotpCases {
		sec, _, err := totptool.DecodeSecret(tc.Secret)
		if err != nil {
			t.Fatal(err)
		}
		want, err := totptool.HOTP(sec, tc.Counter, tc.Digits, tc.Alg)
		js := got.HOTP[i]
		if err != nil {
			if js.Error == "" {
				t.Errorf("HOTP(%+v): Go errored (%v), JS returned %q", tc, err, js.Value)
			}
			continue
		}
		if js.Error != "" || js.Value != want {
			t.Errorf("HOTP(%+v): JS=%q (%q), Go=%q", tc, js.Value, js.Error, want)
		}
	}

	for i, tc := range totpCases {
		sec, _, err := totptool.DecodeSecret(tc.Secret)
		if err != nil {
			t.Fatal(err)
		}
		want, err := totptool.TOTPWindow(sec, tc.Unix, tc.Period, tc.Digits, tc.Alg)
		js := got.TOTP[i]
		if err != nil {
			if js.Error == "" {
				t.Errorf("TOTPWindow(%+v): Go errored (%v), JS accepted", tc, err)
			}
			continue
		}
		if js.Value == nil || js.Value.Previous != want.Previous || js.Value.Current != want.Current ||
			js.Value.Next != want.Next || js.Value.Counter != want.Counter ||
			js.Value.Remaining != want.Remaining || js.Value.HasPrevious != want.HasPrevious {
			t.Errorf("TOTPWindow(%+v): JS=%+v (err=%q), Go=%+v", tc, js.Value, js.Error, want)
		}
	}

	for i, u := range uris {
		want, err := totptool.ParseURI(u)
		js := got.URIs[i]
		if err != nil {
			if js.Error == "" {
				t.Errorf("ParseURI(%q): Go errored (%v), JS accepted", u, err)
			}
			continue
		}
		if js.Value == nil {
			t.Errorf("ParseURI(%q): JS errored (%q), Go succeeded", u, js.Error)
			continue
		}
		if js.Value.Type != want.Type || js.Value.Issuer != want.Issuer || js.Value.Account != want.Account ||
			js.Value.Secret != want.Secret || js.Value.SecretBytes != want.SecretBytes ||
			js.Value.Algorithm != want.Algorithm || js.Value.Digits != want.Digits ||
			js.Value.Period != want.Period || js.Value.Counter != want.Counter ||
			!slices.Equal(js.Value.Warnings, want.Warnings) {
			t.Errorf("ParseURI(%q):\n JS: %+v\n Go: %+v", u, js.Value, want)
		}
	}

	for i, b := range builds {
		want, err := totptool.BuildURI(totptool.OTPAuth{
			Type:      b.Type,
			Issuer:    b.Issuer,
			Account:   b.Account,
			Secret:    b.Secret,
			Algorithm: b.Algorithm,
			Digits:    b.Digits,
			Period:    b.Period,
			Counter:   b.Counter,
		})
		js := got.Builds[i]
		if err != nil {
			if js.Error == "" {
				t.Errorf("BuildURI(%+v): Go errored (%v), JS returned %q", b, err, js.Value)
			}
			continue
		}
		if js.Error != "" || js.Value != want {
			t.Errorf("BuildURI(%+v): JS=%q (%q), Go=%q", b, js.Value, js.Error, want)
		}
	}
}
