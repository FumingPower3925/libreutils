package sshkey

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
)

func TestGenerateAndInspectAllAlgorithms(t *testing.T) {
	cases := []struct {
		alg     string
		keyType string
		artAlg  string
		bits    int
	}{
		{AlgEd25519, "ssh-ed25519", "ED25519", 256},
		{AlgECDSAP256, "ecdsa-sha2-nistp256", "ECDSA", 256},
		{AlgECDSAP384, "ecdsa-sha2-nistp384", "ECDSA", 384},
		{AlgRSA2048, "ssh-rsa", "RSA", 2048},
	}
	for _, tc := range cases {
		t.Run(tc.alg, func(t *testing.T) {
			pair, err := Generate(tc.alg, "alice@libreutils")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(pair.PublicKey, tc.keyType+" ") || !strings.HasSuffix(pair.PublicKey, " alice@libreutils") {
				t.Errorf("PublicKey = %q", pair.PublicKey)
			}
			if !strings.HasPrefix(pair.PrivateKey, openSSHPrivBegin+"\n") || !strings.HasSuffix(pair.PrivateKey, openSSHPrivEnd+"\n") {
				t.Errorf("PrivateKey missing PEM markers")
			}
			if pair.Info.KeyType != tc.keyType || pair.Info.Algorithm != tc.artAlg || pair.Info.Bits != tc.bits || pair.Info.Comment != "alice@libreutils" {
				t.Errorf("Info = %+v", pair.Info)
			}
			if !strings.HasPrefix(pair.Info.SHA256, "SHA256:") || len(pair.Info.SHA256) != len("SHA256:")+43 {
				t.Errorf("SHA256 = %q", pair.Info.SHA256)
			}
			if !strings.HasPrefix(pair.Info.MD5, "MD5:") || len(pair.Info.MD5) != len("MD5:")+47 {
				t.Errorf("MD5 = %q", pair.Info.MD5)
			}
			if !strings.Contains(pair.Info.Randomart, "+----[SHA256]-----+") {
				t.Errorf("Randomart missing footer:\n%s", pair.Info.Randomart)
			}

			// Private key round-trips cleanly and matches public key fingerprint.
			privInfo, err := ParsePrivateKey(pair.PrivateKey)
			if err != nil {
				t.Fatalf("ParsePrivateKey: %v", err)
			}
			if privInfo.SHA256 != pair.Info.SHA256 || privInfo.MD5 != pair.Info.MD5 || privInfo.Comment != "alice@libreutils" {
				t.Errorf("ParsePrivateKey mismatch: %+v vs %+v", privInfo, pair.Info)
			}
		})
	}
}

func TestInspectECDSAP521(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubBlob, _, err := encodeECDSAPair("ecdsa-sha2-nistp521", "nistp521", priv)
	if err != nil {
		t.Fatal(err)
	}
	line := "ecdsa-sha2-nistp521 " + base64.StdEncoding.EncodeToString(pubBlob) + " p521@host"
	info, err := InspectPublicKey(line)
	if err != nil {
		t.Fatal(err)
	}
	if info.KeyType != "ecdsa-sha2-nistp521" || info.Bits != 521 || info.Comment != "p521@host" {
		t.Errorf("Inspect P-521 = %+v", info)
	}
}

func TestInspectErrors(t *testing.T) {
	for _, bad := range []string{
		"",
		"   ",
		"ssh-ed25519",
		"ssh-ed25519 !!!notbase64!!!",
		"ssh-dss AAAAB3NzaC1kc3M=",
		"-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----",
		"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAA", // truncated
	} {
		if _, err := InspectPublicKey(bad); err == nil {
			t.Errorf("InspectPublicKey(%q) succeeded, want error", bad)
		}
	}
	if _, err := Generate("unknown", ""); err == nil {
		t.Error("Generate(unknown) succeeded")
	}
}

func TestWireReaderRejectsHugeLengths(t *testing.T) {
	// A length of 0xFFFFFFFF is negative as a 32-bit int, which must not sneak
	// past the bounds check on a 32-bit build (the WebAssembly target).
	for _, n := range []uint32{0xFFFFFFFF, 0x80000000, 5, 1 << 20} {
		r := &wireReader{b: []byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n), 'a', 'b'}}
		if _, err := r.readString(); err == nil {
			t.Errorf("a field of %d bytes in a 2 byte buffer was accepted", n)
		}
	}
	r := &wireReader{b: []byte{0, 0, 0, 2, 'a', 'b'}}
	if got, err := r.readString(); err != nil || string(got) != "ab" {
		t.Errorf("readString = %q, %v; want ab", got, err)
	}
}
