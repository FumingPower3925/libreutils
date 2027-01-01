package totptool

import (
	"slices"
	"strings"
	"testing"
)

// RFC 4226 Appendix D test vectors for HOTP-SHA1-6 with secret "12345678901234567890".
func TestHOTPRFC4226(t *testing.T) {
	secret := []byte("12345678901234567890")
	want := []string{
		"755224", "287082", "359152", "969429", "338314",
		"254676", "287922", "162583", "399871", "520489",
	}
	for counter, expected := range want {
		got, err := HOTP(secret, uint64(counter), 6, AlgSHA1)
		if err != nil {
			t.Fatalf("counter %d: %v", counter, err)
		}
		if got != expected {
			t.Errorf("HOTP(counter=%d) = %q, want %q", counter, got, expected)
		}
	}
}

// RFC 6238 Appendix B test vectors for TOTP with SHA1, SHA256, and SHA512 (8 digits, 30s period).
func TestTOTPRFC6238(t *testing.T) {
	seedSHA1 := []byte("12345678901234567890")
	seedSHA256 := []byte("12345678901234567890123456789012")
	seedSHA512 := []byte("1234567890123456789012345678901234567890123456789012345678901234")

	vectors := []struct {
		unix int64
		alg  string
		seed []byte
		want string
	}{
		{59, AlgSHA1, seedSHA1, "94287082"},
		{59, AlgSHA256, seedSHA256, "46119246"},
		{59, AlgSHA512, seedSHA512, "90693936"},
		{1111111109, AlgSHA1, seedSHA1, "07081804"},
		{1111111109, AlgSHA256, seedSHA256, "68084774"},
		{1111111109, AlgSHA512, seedSHA512, "25091201"},
		{1111111111, AlgSHA1, seedSHA1, "14050471"},
		{1111111111, AlgSHA256, seedSHA256, "67062674"},
		{1111111111, AlgSHA512, seedSHA512, "99943326"},
		{1234567890, AlgSHA1, seedSHA1, "89005924"},
		{1234567890, AlgSHA256, seedSHA256, "91819424"},
		{1234567890, AlgSHA512, seedSHA512, "93441116"},
		{2000000000, AlgSHA1, seedSHA1, "69279037"},
		{2000000000, AlgSHA256, seedSHA256, "90698825"},
		{2000000000, AlgSHA512, seedSHA512, "38618901"},
		{20000000000, AlgSHA1, seedSHA1, "65353130"},
		{20000000000, AlgSHA256, seedSHA256, "77737706"},
		{20000000000, AlgSHA512, seedSHA512, "47863826"},
	}

	for _, tc := range vectors {
		got, _, rem, err := TOTP(tc.seed, tc.unix, 30, 8, tc.alg)
		if err != nil {
			t.Fatalf("TOTP(%d, %s): %v", tc.unix, tc.alg, err)
		}
		if got != tc.want {
			t.Errorf("TOTP(%d, %s) = %q, want %q", tc.unix, tc.alg, got, tc.want)
		}
		if wantRem := 30 - (tc.unix % 30); rem != wantRem {
			t.Errorf("TOTP(%d) remaining = %d, want %d", tc.unix, rem, wantRem)
		}
	}
}

func TestTOTPWindow(t *testing.T) {
	secret := []byte("12345678901234567890")
	// At unix=0, counter=0 -> no previous code.
	win0, err := TOTPWindow(secret, 0, 30, 6, AlgSHA1)
	if err != nil {
		t.Fatal(err)
	}
	if win0.HasPrevious || win0.Previous != "" || win0.Current != "755224" || win0.Next != "287082" || win0.Remaining != 30 {
		t.Errorf("TOTPWindow(0) = %+v", win0)
	}

	// At unix=59, counter=1 -> prev=0, curr=1, next=2, remaining=1.
	win1, err := TOTPWindow(secret, 59, 30, 6, AlgSHA1)
	if err != nil {
		t.Fatal(err)
	}
	if !win1.HasPrevious || win1.Previous != "755224" || win1.Current != "287082" || win1.Next != "359152" || win1.Remaining != 1 {
		t.Errorf("TOTPWindow(59) = %+v", win1)
	}
}

func TestDecodeSecret(t *testing.T) {
	raw, canonical, err := DecodeSecret("jbsw-y3dp ehpk 3pxp\n")
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "Hello!\xde\xad\xbe\xef" || canonical != "JBSWY3DPEHPK3PXP" {
		t.Errorf("DecodeSecret = %q, %q", raw, canonical)
	}
	raw2, canonical2, err := DecodeSecret("MZXW6===")
	if err != nil {
		t.Fatal(err)
	}
	if string(raw2) != "foo" || canonical2 != "MZXW6" {
		t.Errorf("DecodeSecret padded = %q, %q", raw2, canonical2)
	}

	for _, bad := range []string{"", "   ---  ", "====", "JBSW=3DP", "JBSW1890", "A", "ABC", "MZXW6=="} {
		if _, _, err := DecodeSecret(bad); err == nil {
			t.Errorf("DecodeSecret(%q) succeeded, want error", bad)
		}
	}
}

func TestParseAndBuildURI(t *testing.T) {
	uri := "otpauth://totp/LibreUtils:alice%40example.com?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&issuer=LibreUtils&algorithm=SHA1&digits=6&period=30"
	parsed, err := ParseURI(uri)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Type != TypeTOTP || parsed.Issuer != "LibreUtils" || parsed.Account != "alice@example.com" ||
		parsed.Secret != "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" || parsed.SecretBytes != 20 ||
		parsed.Algorithm != AlgSHA1 || parsed.Digits != 6 || parsed.Period != 30 || len(parsed.Warnings) != 0 {
		t.Errorf("ParseURI = %+v", parsed)
	}
	rebuilt, err := BuildURI(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if rebuilt != uri {
		t.Errorf("BuildURI = %q, want %q", rebuilt, uri)
	}

	// HOTP URI with warnings (short secret, mismatched issuer, SHA256, 8 digits, unknown param).
	hotpURI := "otpauth://hotp/Acme:bob@example.com?secret=JBSWY3DPEHPK3PXP&issuer=Other&algorithm=sha-256&digits=8&counter=42&period=30&foo=bar"
	hp, err := ParseURI(hotpURI)
	if err != nil {
		t.Fatal(err)
	}
	if hp.Type != TypeHOTP || hp.Counter != 42 || hp.Issuer != "Other" || hp.Account != "bob@example.com" || hp.Algorithm != AlgSHA256 || hp.Digits != 8 {
		t.Errorf("ParseURI HOTP = %+v", hp)
	}
	if len(hp.Warnings) < 5 {
		t.Errorf("expected multiple warnings, got %v", hp.Warnings)
	}
	if !slices.ContainsFunc(hp.Warnings, func(w string) bool { return strings.Contains(w, "foo") }) {
		t.Errorf("expected unknown param warning, got %v", hp.Warnings)
	}

	// Invalid URIs.
	for _, bad := range []string{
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
	} {
		if _, err := ParseURI(bad); err == nil {
			t.Errorf("ParseURI(%q) succeeded, want error", bad)
		}
	}
}

func TestFormatCode(t *testing.T) {
	if got := FormatCode("123456"); got != "123 456" {
		t.Errorf("FormatCode(6) = %q", got)
	}
	if got := FormatCode("12345678"); got != "1234 5678" {
		t.Errorf("FormatCode(8) = %q", got)
	}
}

func TestErrorCases(t *testing.T) {
	if _, err := HOTP(nil, 0, 6, AlgSHA1); err == nil {
		t.Error("HOTP empty secret")
	}
	if _, err := HOTP([]byte("abc"), 0, 7, AlgSHA1); err == nil {
		t.Error("HOTP 7 digits")
	}
	if _, err := HOTP([]byte("abc"), 0, 6, "MD5"); err == nil {
		t.Error("HOTP MD5")
	}
	if _, _, _, err := TOTP([]byte("abc"), 100, 0, 6, AlgSHA1); err == nil {
		t.Error("TOTP period 0")
	}
	if _, _, _, err := TOTP([]byte("abc"), -1, 30, 6, AlgSHA1); err == nil {
		t.Error("TOTP negative unixSec")
	}
}
