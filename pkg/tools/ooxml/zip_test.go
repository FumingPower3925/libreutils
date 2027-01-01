package ooxml

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

var testLimits = Limits{MaxArchive: 64 << 20, MaxEntries: 10000, MaxEntry: 16 << 20, MaxTotal: 64 << 20, MaxRatio: 200}

// A package of thousands of entries is written with one compressor, not one for
// each entry: a flate writer holds several hundred KiB, which added up to
// gigabytes in WebAssembly.
func TestWriteManyEntriesAllocatesLittle(t *testing.T) {
	files := make([]File, 5000)
	for i := range files {
		files[i] = File{Name: fmt.Sprintf("f%d.txt", i), Data: []byte(strings.Repeat("entry ", 20) + fmt.Sprint(i))}
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	data, err := Write(files, false)
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if used := after.TotalAlloc - before.TotalAlloc; used > 128<<20 {
		t.Errorf("writing 5000 entries allocated %d MiB, want under 128", used>>20)
	}
	pkg, err := Open(data, testLimits)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkg.Names()) != len(files) {
		t.Fatalf("read %d entries, wrote %d", len(pkg.Names()), len(files))
	}
	for _, i := range []int{0, 1, 2499, 4999} {
		got, ok, err := pkg.Read(files[i].Name)
		if err != nil || !ok || !bytes.Equal(got, files[i].Data) {
			t.Errorf("entry %d read back as %q (%v, %v)", i, got, ok, err)
		}
	}
}

// Compressing every entry with the same writer gives the bytes each would get
// from a writer of its own, so the same files always give the same package.
func TestWriteIsDeterministicAcrossEntries(t *testing.T) {
	a := File{Name: "a.txt", Data: []byte(strings.Repeat("alpha beta gamma ", 500))}
	b := File{Name: "b.txt", Data: []byte(strings.Repeat("delta ", 900))}
	together, err := Write([]File{a, b, a}, false)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Write([]File{a, b, a}, false)
	if err != nil || !bytes.Equal(together, again) {
		t.Fatalf("two writes differ (%v)", err)
	}
	// The entry after another one is compressed as it is alone.
	aloneA, _ := Write([]File{a}, false)
	aloneB, _ := Write([]File{b}, false)
	for _, alone := range [][]byte{aloneA, aloneB} {
		body := alone[30+5 : bytes.Index(alone, []byte{'P', 'K', 1, 2})]
		if !bytes.Contains(together, body) {
			t.Error("an entry compressed after another differs from the same entry compressed alone")
		}
	}
}
