package password

import (
	"strings"
	"testing"
)

func TestGeneratePassword(t *testing.T) {
	opts := PasswordOptions{
		Length:           24,
		Uppercase:        true,
		Lowercase:        true,
		Digits:           true,
		Symbols:          true,
		ExcludeAmbiguous: true,
	}
	pw1, err := GeneratePassword(opts)
	if err != nil {
		t.Fatalf("GeneratePassword: %v", err)
	}
	pw2, err := GeneratePassword(opts)
	if err != nil {
		t.Fatalf("GeneratePassword #2: %v", err)
	}
	if len(pw1) != 24 {
		t.Fatalf("len = %d, want 24", len(pw1))
	}
	if pw1 == pw2 {
		t.Fatal("two CSPRNG 24-char passwords collided")
	}
	for _, r := range ambiguousChars {
		if strings.ContainsRune(pw1, r) {
			t.Errorf("password %q contains ambiguous char %q", pw1, r)
		}
	}
	ent := EstimateEntropy(pw1)
	if ent.Bits < 100 || ent.Strength != "Very Strong" {
		t.Fatalf("unexpected entropy report: %+v", ent)
	}
}

func TestGeneratePassphrase(t *testing.T) {
	if _, err := GeneratePassphrase(PassphraseOptions{Words: 3}); err == nil {
		t.Fatal("expected error for 3-word passphrase below minimum 5")
	}
	if _, err := GeneratePassphrase(PassphraseOptions{Words: 4}); err == nil {
		t.Fatal("expected error for 4-word passphrase below minimum 5")
	}

	phrase, err := GeneratePassphrase(PassphraseOptions{
		Words:         6,
		Separator:     "-",
		Capitalize:    true,
		IncludeNumber: true,
	})
	if err != nil {
		t.Fatalf("GeneratePassphrase: %v", err)
	}
	parts := strings.Split(phrase, "-")
	if len(parts) != 6 {
		t.Fatalf("passphrase %q parts = %d, want 6", phrase, len(parts))
	}
	for _, p := range parts {
		if p[0] < 'A' || p[0] > 'Z' {
			t.Errorf("word %q not capitalized", p)
		}
	}
	if !strings.ContainsAny(phrase, "0123456789") {
		t.Errorf("passphrase %q missing number", phrase)
	}
}
