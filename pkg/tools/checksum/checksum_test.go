package checksum

import (
	"bytes"
	"errors"
	"io"
	"maps"
	"strings"
	"testing"
	"testing/iotest"
)

// Standard RFC / NIST test vectors for "abc".
var abcVectors = map[string]string{
	AlgoMD5:     "900150983cd24fb0d6963f7d28e17f72",
	AlgoSHA1:    "a9993e364706816aba3e25717850c26c9cd0d89d",
	AlgoSHA256:  "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
	AlgoSHA384:  "cb00753f45a35e8bb5a03d699ac65007272c32ab0eded1631a8b605a43ff5bed8086072ba1e7cc2358baeca134c825a7",
	AlgoSHA512:  "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f",
	AlgoSHA3256: "3a985da74fe225b2045c172d6bd390bd855f086e3e9d525b46bfe24511431532",
	AlgoSHA3512: "b751850b1a57168a5693cd924b6b096e08f621827444f70d884f5d0240d2712e10e116e9192af3c91a7ec57647e3934057340b4cf408d5a56592f8274eec53f0",
}

// Digests of the empty input.
var emptyVectors = map[string]string{
	AlgoMD5:     "d41d8cd98f00b204e9800998ecf8427e",
	AlgoSHA1:    "da39a3ee5e6b4b0d3255bfef95601890afd80709",
	AlgoSHA256:  "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
	AlgoSHA384:  "38b060a751ac96384cd9327eb1b1e36a21fdb71114be07434c0cc7bf63f6e1da274edebfe76f65fbd51ad2f14898b95b",
	AlgoSHA512:  "cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e",
	AlgoSHA3256: "a7ffc6f8bf1ed76651c14756a061d662f580ff4de43b49fa82d80a4b80f8434a",
	AlgoSHA3512: "a69f73cca23a9ac5c8b567dc185a756e97c982164fe25859e0d1dcc1475c80a615b2123af1f5f94c11e3e9402c3ac558f500199d95b6d3e301758586281dcd26",
}

func TestHashVectors(t *testing.T) {
	all := HashAll([]byte("abc"))
	if len(all) != len(abcVectors) {
		t.Fatalf("HashAll returned %d digests, want %d", len(all), len(abcVectors))
	}
	if len(Algorithms()) != len(abcVectors) {
		t.Fatalf("Algorithms lists %d names, want %d", len(Algorithms()), len(abcVectors))
	}

	for algo, want := range abcVectors {
		got, err := Hash(algo, []byte("abc"))
		if err != nil {
			t.Fatalf("Hash(%s): %v", algo, err)
		}
		if got != want {
			t.Errorf("Hash(%s) = %s, want %s", algo, got, want)
		}
		if all[algo] != want {
			t.Errorf("HashAll[%s] = %s, want %s", algo, all[algo], want)
		}

		ok, actual, err := Verify(algo, []byte("abc"), "  "+strings.ToUpper(want)+"  ")
		if err != nil || !ok || actual != want {
			t.Errorf("Verify(%s) = (%v, %s, %v), want match", algo, ok, actual, err)
		}

		bad, _, err := Verify(algo, []byte("abd"), want)
		if err != nil || bad {
			t.Errorf("Verify(%s) should fail on mismatched data", algo)
		}
	}

	if got := HashAll(nil); !maps.Equal(got, emptyVectors) {
		t.Errorf("HashAll(empty) = %v, want %v", got, emptyVectors)
	}

	if _, err := Hash("unknown-hash", []byte("abc")); !errors.Is(err, ErrUnsupportedAlgorithm) {
		t.Fatalf("Hash(unknown) err = %v, want ErrUnsupportedAlgorithm", err)
	}
}

func TestCanonicalAliases(t *testing.T) {
	cases := map[string]string{
		"MD5":        AlgoMD5,
		" sha-1 ":    AlgoSHA1,
		"SHA-256":    AlgoSHA256,
		"sha-384":    AlgoSHA384,
		"Sha-512":    AlgoSHA512,
		"SHA3_256":   AlgoSHA3256,
		"sha3-512":   AlgoSHA3512,
		"sha3_512\n": AlgoSHA3512,
	}
	for in, want := range cases {
		got, err := Canonical(in)
		if err != nil || got != want {
			t.Errorf("Canonical(%q) = (%q, %v), want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "sha", "sha-2", "blake3", "sha256 extra"} {
		if _, err := Canonical(bad); !errors.Is(err, ErrUnsupportedAlgorithm) {
			t.Errorf("Canonical(%q) err = %v, want ErrUnsupportedAlgorithm", bad, err)
		}
	}
}

func TestMultiHasherSinglePass(t *testing.T) {
	m, err := NewMulti(Algorithms()...)
	if err != nil {
		t.Fatalf("NewMulti: %v", err)
	}
	var _ io.Writer = m

	// Feeding the input one byte at a time must match the one-shot digests.
	for _, b := range []byte("abc") {
		if n, err := m.Write([]byte{b}); n != 1 || err != nil {
			t.Fatalf("Write = (%d, %v)", n, err)
		}
	}
	if m.Size() != 3 {
		t.Fatalf("Size = %d, want 3", m.Size())
	}
	if got := m.Sums(); !maps.Equal(got, abcVectors) {
		t.Fatalf("Sums = %v, want %v", got, abcVectors)
	}
	// Sums must not consume or reset the running state.
	if got := m.Sums(); !maps.Equal(got, abcVectors) {
		t.Fatalf("second Sums = %v, want %v", got, abcVectors)
	}
	m.Write([]byte("def"))
	want, _ := Hash(AlgoSHA256, []byte("abcdef"))
	if got := m.Sums()[AlgoSHA256]; got != want {
		t.Fatalf("after more data sha256 = %s, want %s", got, want)
	}
}

func TestNewMultiSelectionAndErrors(t *testing.T) {
	m, err := NewMulti("SHA-256", "sha256", "md5")
	if err != nil {
		t.Fatalf("NewMulti: %v", err)
	}
	if got := m.Algorithms(); len(got) != 2 || got[0] != AlgoSHA256 || got[1] != AlgoMD5 {
		t.Fatalf("Algorithms = %v, want [sha256 md5]", got)
	}
	m.Write([]byte("abc"))
	sums := m.Sums()
	if len(sums) != 2 || sums[AlgoSHA256] != abcVectors[AlgoSHA256] || sums[AlgoMD5] != abcVectors[AlgoMD5] {
		t.Fatalf("Sums = %v", sums)
	}

	if _, err := NewMulti(); !errors.Is(err, ErrNoAlgorithms) {
		t.Fatalf("NewMulti() err = %v, want ErrNoAlgorithms", err)
	}
	if _, err := NewMulti("sha256", "nope"); !errors.Is(err, ErrUnsupportedAlgorithm) {
		t.Fatalf("NewMulti(unknown) err = %v, want ErrUnsupportedAlgorithm", err)
	}
}

func TestHashReaders(t *testing.T) {
	payload := bytes.Repeat([]byte("libreutils streaming checksum "), 5000)
	want := HashAll(payload)

	// A one-byte reader proves chunk boundaries do not affect the result.
	got, err := HashAllReader(iotest.OneByteReader(bytes.NewReader(payload)))
	if err != nil {
		t.Fatalf("HashAllReader: %v", err)
	}
	if !maps.Equal(got, want) {
		t.Fatalf("HashAllReader mismatch: %v != %v", got, want)
	}

	one, err := HashReader("sha-512", bytes.NewReader(payload))
	if err != nil || one != want[AlgoSHA512] {
		t.Fatalf("HashReader = (%s, %v), want %s", one, err, want[AlgoSHA512])
	}

	sel, err := HashMultiReader(bytes.NewReader(payload), AlgoMD5, AlgoSHA3256)
	if err != nil || len(sel) != 2 || sel[AlgoMD5] != want[AlgoMD5] || sel[AlgoSHA3256] != want[AlgoSHA3256] {
		t.Fatalf("HashMultiReader = (%v, %v)", sel, err)
	}

	if _, err := HashReader("nope", bytes.NewReader(payload)); !errors.Is(err, ErrUnsupportedAlgorithm) {
		t.Fatalf("HashReader(unknown) err = %v", err)
	}
	boom := errors.New("disk on fire")
	if _, err := HashAllReader(iotest.ErrReader(boom)); !errors.Is(err, boom) {
		t.Fatalf("HashAllReader read error = %v, want wrapped %v", err, boom)
	}
}

func TestEqual(t *testing.T) {
	d := abcVectors[AlgoSHA256]
	if !Equal(d, strings.ToUpper(d)) || !Equal(" "+d+"\n", d) {
		t.Error("Equal should ignore case and surrounding whitespace")
	}
	if Equal(d, d[:len(d)-1]) || Equal(d, strings.Replace(d, "b", "c", 1)) {
		t.Error("Equal matched different digests")
	}
	if Equal("", "") || Equal("  ", "") {
		t.Error("Equal must not match empty digests")
	}
}
