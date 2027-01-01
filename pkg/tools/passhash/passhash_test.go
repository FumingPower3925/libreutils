package passhash

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestArgon2HashAndVerify(t *testing.T) {
	for _, alg := range []string{AlgArgon2id, AlgArgon2i} {
		t.Run(alg, func(t *testing.T) {
			hash, info, err := Hash("correct-horse-battery-staple", HashOptions{
				Algorithm: alg,
				MemoryKiB: 4096,
				Time:      2,
				Threads:   1,
				KeyLen:    32,
				SaltLen:   16,
			})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(hash, "$"+alg+"$v=19$m=4096,t=2,p=1$") {
				t.Errorf("unexpected hash format: %q", hash)
			}
			if info.Family != alg || info.MemoryKiB != 4096 || info.Time != 2 || info.Threads != 1 || info.SaltLen != 16 || info.HashLen != 32 {
				t.Errorf("unexpected info: %+v", info)
			}

			ok, verifiedInfo, err := Verify("correct-horse-battery-staple", hash)
			if err != nil || !ok || verifiedInfo.Family != alg {
				t.Errorf("Verify match failed: ok=%v info=%+v err=%v", ok, verifiedInfo, err)
			}

			ok, _, err = Verify("wrong-password", hash)
			if err != nil || ok {
				t.Errorf("Verify wrong password: ok=%v err=%v", ok, err)
			}
		})
	}
}

func TestBcryptHashAndVerify(t *testing.T) {
	for _, tc := range []struct {
		alg    string
		prefix string
	}{
		{AlgBcrypt2b, "$2b$06$"},
		{AlgBcrypt2a, "$2a$06$"},
	} {
		t.Run(tc.alg, func(t *testing.T) {
			hash, info, err := Hash("s3cr3t-passphrase!", HashOptions{
				Algorithm:  tc.alg,
				BcryptCost: 6,
			})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(hash, tc.prefix) || len(hash) != 60 {
				t.Errorf("hash = %q (len %d)", hash, len(hash))
			}
			if info.Family != "bcrypt" || info.BcryptCost != 6 {
				t.Errorf("info = %+v", info)
			}

			ok, _, err := Verify("s3cr3t-passphrase!", hash)
			if err != nil || !ok {
				t.Errorf("Verify match: ok=%v err=%v", ok, err)
			}
			ok, _, err = Verify("wrong", hash)
			if err != nil || ok {
				t.Errorf("Verify mismatch: ok=%v err=%v", ok, err)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	if _, _, err := Hash("", HashOptions{Algorithm: AlgArgon2id}); err == nil {
		t.Error("empty password accepted")
	}
	if _, _, err := Hash(strings.Repeat("a", 73), HashOptions{Algorithm: AlgBcrypt2b, BcryptCost: 4}); err == nil {
		t.Error(">72 byte bcrypt password accepted")
	}
	if _, _, err := Hash("pw", HashOptions{Algorithm: AlgBcrypt2b, BcryptCost: 15}); err == nil {
		t.Error("bcrypt cost 15 accepted")
	}
	if _, _, err := Hash("pw", HashOptions{Algorithm: AlgArgon2id, MemoryKiB: 16}); err == nil {
		t.Error("tiny argon2 memory accepted")
	}
	if _, _, err := Hash("pw", HashOptions{Algorithm: "md5"}); err == nil {
		t.Error("unknown algorithm accepted")
	}

	for _, bad := range []string{
		"",
		"$scrypt$abc",
		"$argon2id$v=18$m=4096,t=2,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g",
		"$argon2id$v=19$m=10,t=2,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g",
		"$argon2id$v=19$m=4096,t=2$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g",
		"$2b$10$short",
		"$2b$99$" + strings.Repeat("a", 53),
		"$2b$10$" + strings.Repeat("!", 53),
	} {
		if _, err := ParseHash(bad); err == nil {
			t.Errorf("ParseHash(%q) succeeded, want error", bad)
		}
	}

	// Bcrypt cost > 14 parses for inspection, but Verify refuses to run interactively.
	highCost := "$2b$18$" + strings.Repeat("a", 53)
	if info, err := ParseHash(highCost); err != nil || info.BcryptCost != 18 {
		t.Errorf("ParseHash(cost 18) = %+v, %v", info, err)
	}
	if _, _, err := Verify("pw", highCost); err == nil {
		t.Error("Verify accepted cost 18 bcrypt hash")
	}
}

func TestArgon2PHCSizeCaps(t *testing.T) {
	digest := "aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g"
	ok := "$argon2id$v=19$m=4096,t=2,p=1$c2FsdHNhbHRzYWx0$" + digest
	if _, err := ParseHash(ok); err != nil {
		t.Fatalf("ordinary hash: %v", err)
	}
	longSalt := strings.Repeat("A", 4*((MaxParsedSaltBytes/3)+2)) // decodes to more than the cap
	if _, err := ParseHash("$argon2id$v=19$m=4096,t=2,p=1$" + longSalt + "$" + digest); err == nil {
		t.Error("a salt over the cap was accepted")
	}
	if _, err := ParseHash("$argon2id$v=19$m=4096,t=2,p=1$c2FsdHNhbHRzYWx0$" + strings.Repeat("A", MaxEncodedHashBytes)); err == nil {
		t.Error("a hash over 4 KiB was accepted")
	}
	// Just under the salt cap still parses.
	salt := base64.RawStdEncoding.EncodeToString(make([]byte, MaxParsedSaltBytes))
	if _, err := ParseHash("$argon2id$v=19$m=4096,t=2,p=1$" + salt + "$" + digest); err != nil {
		t.Errorf("a %d byte salt is allowed: %v", MaxParsedSaltBytes, err)
	}
}
