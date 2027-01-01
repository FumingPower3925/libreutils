package passwordhasher

import (
	"bytes"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/passhash"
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
		`id="ph-alg"`, `id="ph-password"`, `id="ph-memory"`, `id="ph-time"`, `id="ph-threads"`,
		`id="ph-keylen"`, `id="ph-cost"`, `id="ph-generate"`, `id="ph-hash-out"`, `id="ph-send-verify"`,
		`id="ph-verify-hash"`, `id="ph-verify-password"`, `id="ph-verify-btn"`, `id="ph-verdict"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
}

func TestScriptMatchesEngine(t *testing.T) {
	argon2idHash, _, err := passhash.Hash("pw-1", passhash.HashOptions{
		Algorithm: passhash.AlgArgon2id,
		MemoryKiB: 4096,
		Time:      2,
		Threads:   1,
		KeyLen:    32,
	})
	if err != nil {
		t.Fatal(err)
	}
	argon2iHash, _, err := passhash.Hash("pw-2", passhash.HashOptions{
		Algorithm: passhash.AlgArgon2i,
		MemoryKiB: 8192,
		Time:      3,
		Threads:   2,
		KeyLen:    48,
	})
	if err != nil {
		t.Fatal(err)
	}
	bcrypt2b, _, err := passhash.Hash("pw-3", passhash.HashOptions{
		Algorithm:  passhash.AlgBcrypt2b,
		BcryptCost: 6,
	})
	if err != nil {
		t.Fatal(err)
	}
	bcrypt2a, _, err := passhash.Hash("pw-4", passhash.HashOptions{
		Algorithm:  passhash.AlgBcrypt2a,
		BcryptCost: 5,
	})
	if err != nil {
		t.Fatal(err)
	}

	hashes := []string{
		argon2idHash,
		argon2iHash,
		bcrypt2b,
		bcrypt2a,
		"$2b$18$" + strings.Repeat("a", 53),
		"",
		"$scrypt$abc",
		"$argon2id$v=18$m=4096,t=2,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g",
		"$argon2id$v=19$m=10,t=2,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g",
		"$argon2id$v=19$m=4096,t=2$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g",
		"$2b$10$short",
		"$2b$99$" + strings.Repeat("a", 53),
		"$2b$10$" + strings.Repeat("!", 53),
	}

	var got struct {
		Parsed []struct {
			Value *struct {
				Family     string `json:"family"`
				Version    string `json:"version"`
				MemoryKiB  uint32 `json:"memoryKiB"`
				Time       uint32 `json:"time"`
				Threads    uint8  `json:"threads"`
				SaltLen    int    `json:"saltLen"`
				HashLen    int    `json:"hashLen"`
				BcryptCost int    `json:"bcryptCost"`
				Summary    string `json:"summary"`
			} `json:"value"`
			Error string `json:"error"`
		} `json:"parsed"`
	}

	jstest.Run(t, "testdata/parity.mjs", map[string]any{"hashes": hashes}, &got)

	for i, h := range hashes {
		want, err := passhash.ParseHash(h)
		js := got.Parsed[i]
		if err != nil {
			if js.Error == "" {
				t.Errorf("ParseHash(%q): Go errored (%v), JS accepted", h, err)
			}
			continue
		}
		if js.Value == nil {
			t.Errorf("ParseHash(%q): JS errored (%q), Go succeeded", h, js.Error)
			continue
		}
		if js.Value.Family != want.Family || js.Value.Version != want.Version ||
			js.Value.MemoryKiB != want.MemoryKiB || js.Value.Time != want.Time ||
			js.Value.Threads != want.Threads || js.Value.SaltLen != want.SaltLen ||
			js.Value.HashLen != want.HashLen || js.Value.BcryptCost != want.BcryptCost ||
			js.Value.Summary != want.Summary {
			t.Errorf("ParseHash(%q):\n JS: %+v\n Go: %+v", h, js.Value, want)
		}
	}
}
