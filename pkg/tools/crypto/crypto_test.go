package crypto

import (
	"bytes"
	"errors"
	"testing"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	plain := []byte("Zero-knowledge client-side encryption payload with UTF-8:こんにちは")
	pass := "correct horse battery staple"

	env1, err := EncryptWithIterations(plain, pass, MinIterations)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	env2, err := EncryptWithIterations(plain, pass, MinIterations)
	if err != nil {
		t.Fatalf("Encrypt #2: %v", err)
	}
	if bytes.Equal(env1, env2) {
		t.Fatal("encrypting identical plaintext produced identical envelopes (nonce/salt reuse)")
	}

	got, err := Decrypt(env1, pass)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("Decrypt mismatch: got %q, want %q", got, plain)
	}
}

func TestWrongPasswordAndTamperDetection(t *testing.T) {
	plain := []byte("classified notes")
	env, err := EncryptWithIterations(plain, "right-password", MinIterations)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	if _, err := Decrypt(env, "wrong-password"); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("wrong password err = %v, want ErrAuthFailed", err)
	}

	// Tamper ciphertext byte.
	tamperedCT := append([]byte(nil), env...)
	tamperedCT[len(tamperedCT)-1] ^= 0x01
	if _, err := Decrypt(tamperedCT, "right-password"); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("tampered ciphertext err = %v, want ErrAuthFailed", err)
	}

	// Tamper AAD header (nonce byte).
	tamperedNonce := append([]byte(nil), env...)
	tamperedNonce[30] ^= 0x80
	if _, err := Decrypt(tamperedNonce, "right-password"); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("tampered nonce err = %v, want ErrAuthFailed", err)
	}

	// Tamper magic bytes.
	tamperedMagic := append([]byte(nil), env...)
	tamperedMagic[0] = 'X'
	if _, err := Decrypt(tamperedMagic, "right-password"); !errors.Is(err, ErrInvalidEnvelope) {
		t.Fatalf("tampered magic err = %v, want ErrInvalidEnvelope", err)
	}

	// Empty password & short envelope checks.
	if _, err := Encrypt(plain, ""); !errors.Is(err, ErrEmptyPassword) {
		t.Fatalf("empty password err = %v, want ErrEmptyPassword", err)
	}
	if _, err := Decrypt([]byte("LUE1short"), "pw"); !errors.Is(err, ErrInvalidEnvelope) {
		t.Fatalf("short envelope err = %v, want ErrInvalidEnvelope", err)
	}
}

func TestEncryptDecryptText(t *testing.T) {
	b64, err := EncryptText("secret message", "my-pass")
	if err != nil {
		t.Fatalf("EncryptText: %v", err)
	}
	plain, err := DecryptText(b64, "my-pass")
	if err != nil {
		t.Fatalf("DecryptText: %v", err)
	}
	if plain != "secret message" {
		t.Fatalf("DecryptText = %q, want %q", plain, "secret message")
	}
}
