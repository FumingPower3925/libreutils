package checksum

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"strings"
	"testing"
	"testing/iotest"
)

//go:embed testdata/vectors.json
var vectorsJSON []byte

// vectors holds the known answers of testdata/vectors.json.
type vectors struct {
	Inputs map[string]map[string]string `json:"inputs"`
	BLAKE3 []struct {
		Len  int    `json:"len"`
		Hash string `json:"hash"`
	} `json:"blake3"`
	BLAKE3Abc string `json:"blake3_abc"`
}

func loadVectors(t *testing.T) vectors {
	t.Helper()
	var v vectors
	if err := json.Unmarshal(vectorsJSON, &v); err != nil {
		t.Fatal(err)
	}
	// BLAKE3 has official vectors of its own; add the plain ones next to the rest.
	v.Inputs["empty"][AlgoBLAKE3] = v.BLAKE3[0].Hash
	v.Inputs["abc"][AlgoBLAKE3] = v.BLAKE3Abc
	return v
}

var inputs = map[string][]byte{
	"empty":   {},
	"abc":     []byte("abc"),
	"check":   []byte("123456789"),
	"million": bytes.Repeat([]byte("a"), 1_000_000),
}

// Every algorithm must reproduce the published digests of the empty input,
// "abc", "123456789" and one million "a", whether the input arrives at once,
// byte by byte or in odd-sized pieces.
func TestKnownAnswers(t *testing.T) {
	v := loadVectors(t)
	for name, input := range inputs {
		want := v.Inputs[name]
		for _, algo := range Algorithms() {
			expected, ok := want[algo]
			if !ok {
				if algo == AlgoBLAKE3 && (name == "check" || name == "million") {
					continue // covered by the official BLAKE3 vectors below
				}
				t.Fatalf("no vector for %s of %s", algo, name)
			}
			got, err := Hash(algo, input)
			if err != nil {
				t.Fatalf("Hash(%s): %v", algo, err)
			}
			if got != expected {
				t.Errorf("%s of %s = %s, want %s", algo, name, got, expected)
			}
		}
	}
}

func TestBLAKE3OfficialVectors(t *testing.T) {
	for _, c := range loadVectors(t).BLAKE3 {
		input := make([]byte, c.Len)
		for i := range input {
			input[i] = byte(i % 251)
		}
		got, err := Hash(AlgoBLAKE3, input)
		if err != nil || got != c.Hash {
			t.Errorf("BLAKE3 of %d bytes = %s (%v), want %s", c.Len, got, err, c.Hash)
		}
		// Streamed in pieces that straddle the 1024-byte chunks.
		m, _ := NewMulti(AlgoBLAKE3)
		for rest := input; len(rest) > 0; {
			n := min(len(rest), 777)
			m.Write(rest[:n])
			rest = rest[n:]
		}
		if got := m.Sums()[AlgoBLAKE3]; got != c.Hash {
			t.Errorf("BLAKE3 of %d bytes in pieces = %s, want %s", c.Len, got, c.Hash)
		}
	}
}

// Streaming in fixed-size pieces, as the worker does, gives the same digests
// as hashing in one go, for every algorithm at once.
func TestStreamingMatchesSingleShot(t *testing.T) {
	data := make([]byte, 5<<20+12345)
	for i := range data {
		data[i] = byte(i*31 + 7)
	}
	single := HashAll(data)
	if len(single) != len(Algorithms()) {
		t.Fatalf("HashAll returned %d digests for %d algorithms", len(single), len(Algorithms()))
	}
	for _, piece := range []int{1 << 20, 4096, 1000, 1} {
		if piece == 1 {
			data = data[:100_000]
			single = HashAll(data)
		}
		m, err := NewMulti(Algorithms()...)
		if err != nil {
			t.Fatal(err)
		}
		for rest := data; len(rest) > 0; {
			n := min(len(rest), piece)
			if _, err := m.Write(rest[:n]); err != nil {
				t.Fatal(err)
			}
			rest = rest[n:]
		}
		if m.Size() != int64(len(data)) {
			t.Errorf("piece %d: Size = %d, want %d", piece, m.Size(), len(data))
		}
		if got := m.Sums(); !maps.Equal(got, single) {
			for algo, want := range single {
				if got[algo] != want {
					t.Errorf("piece %d: %s = %s, want %s", piece, algo, got[algo], want)
				}
			}
		}
	}
	viaReader, err := HashAllReader(iotest.HalfReader(bytes.NewReader(data)))
	if err != nil || !maps.Equal(viaReader, single) {
		t.Errorf("HashAllReader differs from single-shot hashing (%v)", err)
	}
}

func TestCatalog(t *testing.T) {
	catalog := Catalog()
	if len(catalog) != 25 {
		t.Fatalf("%d algorithms, want 25", len(catalog))
	}
	known := map[string]bool{}
	for _, g := range Groups() {
		known[g.ID] = true
	}
	seen := map[string]bool{}
	for _, info := range catalog {
		if seen[info.ID] || !known[info.Group] || info.Label == "" {
			t.Errorf("bad catalog entry %+v", info)
		}
		seen[info.ID] = true
		got, err := Hash(info.ID, []byte("abc"))
		if err != nil || len(got) != info.HexLen {
			t.Errorf("%s: digest %q has %d characters, catalog says %d (%v)", info.ID, got, len(got), info.HexLen, err)
		}
		if id, err := Canonical(info.Label); err != nil || id != info.ID {
			t.Errorf("Canonical(%q) = %q (%v), want %q", info.Label, id, err, info.ID)
		}
	}
	for _, id := range Defaults() {
		if !seen[id] {
			t.Errorf("default %q is not in the catalog", id)
		}
	}
	// A broken or non-cryptographic algorithm must never sit in a group that
	// suggests it protects against tampering.
	for _, id := range []string{AlgoMD5, AlgoSHA1, AlgoRIPEMD160} {
		for _, info := range catalog {
			if info.ID == id && info.Group != GroupLegacy {
				t.Errorf("%s is in the group %s, not legacy", id, info.Group)
			}
		}
	}
	for _, id := range []string{AlgoCRC32, AlgoCRC64ISO, AlgoCRC64ECMA, AlgoAdler32, AlgoFNV1a32, AlgoFNV1a64, AlgoFNV1a128, AlgoXXHash64} {
		for _, info := range catalog {
			if info.ID == id && info.Group != GroupFast {
				t.Errorf("%s is in the group %s, not fast", id, info.Group)
			}
		}
	}
}

func TestHashErrorsAndVerify(t *testing.T) {
	abc := loadVectors(t).Inputs["abc"]
	for algo, want := range abc {
		ok, actual, err := Verify(algo, []byte("abc"), "  "+strings.ToUpper(want)+"  ")
		if err != nil || !ok || actual != want {
			t.Errorf("Verify(%s) = (%v, %s, %v), want match", algo, ok, actual, err)
		}
		bad, _, err := Verify(algo, []byte("abd"), want)
		if err != nil || bad {
			t.Errorf("Verify(%s) should fail on mismatched data", algo)
		}
	}
	if _, err := Hash("unknown-hash", []byte("abc")); !errors.Is(err, ErrUnsupportedAlgorithm) {
		t.Fatalf("Hash(unknown) err = %v, want ErrUnsupportedAlgorithm", err)
	}
}

func TestCanonicalAliases(t *testing.T) {
	cases := map[string]string{
		"MD5":         AlgoMD5,
		" sha-1 ":     AlgoSHA1,
		"SHA-256":     AlgoSHA256,
		"sha-384":     AlgoSHA384,
		"Sha-512":     AlgoSHA512,
		"SHA3_256":    AlgoSHA3256,
		"sha3-512":    AlgoSHA3512,
		"sha3_512\n":  AlgoSHA3512,
		"SHA-512/256": AlgoSHA512256,
		"sha512_224":  AlgoSHA512224,
		"SHA-224":     AlgoSHA224,
		"BLAKE3":      AlgoBLAKE3,
		"BLAKE2b-512": AlgoBLAKE2b512,
		"blake2s":     AlgoBLAKE2s256,
		"RIPEMD-160":  AlgoRIPEMD160,
		"crc-32":      AlgoCRC32,
		"CRC64-ECMA":  AlgoCRC64ECMA,
		"Adler-32":    AlgoAdler32,
		"FNV-1a 128":  AlgoFNV1a128,
		"fnv1a_32":    AlgoFNV1a32,
		"xxHash64":    AlgoXXHash64,
		"XXH64":       AlgoXXHash64,
	}
	for in, want := range cases {
		got, err := Canonical(in)
		if err != nil || got != want {
			t.Errorf("Canonical(%q) = (%q, %v), want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "sha", "sha-2", "blake4", "sha256 extra", "fnv", "crc16"} {
		if _, err := Canonical(bad); !errors.Is(err, ErrUnsupportedAlgorithm) {
			t.Errorf("Canonical(%q) err = %v, want ErrUnsupportedAlgorithm", bad, err)
		}
	}
}

func TestMultiHasherSinglePass(t *testing.T) {
	abcVectors := loadVectors(t).Inputs["abc"]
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
	abcVectors := loadVectors(t).Inputs["abc"]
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
	abcVectors := loadVectors(t).Inputs["abc"]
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

// Every algorithm the catalog describes has an implementation, and every
// implementation is described.
func TestEveryCatalogEntryHasAnImplementation(t *testing.T) {
	if len(builders) != len(Catalog()) {
		t.Errorf("%d implementations for %d catalog entries", len(builders), len(Catalog()))
	}
	for _, info := range Catalog() {
		h := newHasher(info.ID)
		if h == nil {
			t.Errorf("%s has no implementation", info.ID)
			continue
		}
		if got := h.Size() * 2; got != info.HexLen {
			t.Errorf("%s: the catalog says %d hexadecimal characters, the hash makes %d", info.ID, info.HexLen, got)
		}
	}
}
