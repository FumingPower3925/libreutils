//go:build e2e

package e2e

import (
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/pkg/tools/checksum"
)

// digestRows returns the ids of the algorithms shown in the results, in order.
func (p *page) digestRows() []string {
	p.t.Helper()
	var ids []string
	p.run(&ids, `() => Array.from(document.querySelectorAll('#cs-results tr')).map((row) => row.dataset.algo)`)
	return ids
}

// tick sets algorithms on or off, the way a person does: by clicking them.
func (p *page) tick(on bool, ids ...string) {
	p.t.Helper()
	for _, id := range ids {
		selector := "#cs-algo-" + id
		var checked bool
		p.run(&checked, `(selector) => document.querySelector(selector).checked`, selector)
		if checked != on {
			p.click(selector)
		}
	}
}

// waitDigests waits until every given algorithm shows its digest, not a
// placeholder.
func (p *page) waitDigests(ids ...string) {
	p.t.Helper()
	p.waitFor(waitTimeout*3, "the digests of "+strings.Join(ids, ", "), `(ids) => ids.every((id) => {
		const node = document.getElementById('cs-digest-' + id);
		return node && /^[0-9a-fA-F]+$/.test(node.textContent);
	})`, ids)
}

func (p *page) digest(id string) string {
	p.t.Helper()
	return p.text("#cs-digest-" + id)
}

// waitVerdict waits until the verdict on the pasted checksum says something,
// and returns it. It looks for text of the verdict itself, so that the one
// before it, still on screen while the new one is worked out, is not taken.
func (p *page) waitVerdict(contains string) (string, string) {
	p.t.Helper()
	p.waitFor(waitTimeout*3, "the verdict to say "+contains, `(text) => document.querySelector('#cs-verify').textContent.includes(text)`, contains)
	return p.status("#cs-verify")
}

func defaultIDs() []string { return checksum.Defaults() }

func sortedCopy(ids []string) []string {
	out := slices.Clone(ids)
	slices.Sort(out)
	return out
}

func TestChecksumStreamsLargeFiles(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/checksum-generator/")

	// The page opens with the practical defaults ticked.
	if got := sortedCopy(defaultIDs()); !slices.Equal(got, []string{"blake3", "crc32", "md5", "sha1", "sha256", "sha512"}) {
		t.Fatalf("the defaults are %v", got)
	}
	for _, id := range defaultIDs() {
		var checked bool
		p.run(&checked, `(id) => document.getElementById('cs-algo-' + id).checked`, id)
		if !checked {
			t.Errorf("%s is not ticked when the page opens", id)
		}
	}

	// Larger than twenty pieces of 1 MiB, and not a multiple of anything.
	data := noise(20<<20 + 123)
	file := tempFile(t, "disk image.iso", data)
	want := checksum.HashAll(data)
	p.choose("#cs-drop", file)
	if message, kind := p.waitStatus("#cs-status"); message != "Done: 20.00 MB hashed." || kind != "ok" {
		t.Fatalf("status %q (%s)", message, kind)
	}
	if got := p.text("#cs-result-title"); got != "Checksums of disk image.iso" {
		t.Errorf("result title %q", got)
	}
	for _, id := range defaultIDs() {
		if got := p.digest(id); got != want[id] {
			t.Errorf("%s: the browser computed %s, Go computed %s", id, got, want[id])
		}
	}
	if got := p.digestRows(); !slices.Equal(sortedCopy(got), sortedCopy(defaultIDs())) {
		t.Errorf("rows %v, want the defaults %v", got, defaultIDs())
	}
	if p.visible("#cs-progress-row") {
		t.Error("the progress bar is still shown")
	}

	// The page made one call. It handed over the file itself, not its bytes:
	// the worker reads it, in pieces, with no limit on its size.
	calls := p.wasmCalls()
	if len(calls) != 1 {
		t.Fatalf("%d calls to the worker, want 1: %+v", len(calls), calls)
	}
	call := calls[0]
	if call.Module != "crypto-hash" || call.Action != "hashInit" || call.Streamed != len(data) || call.Bytes != 0 {
		t.Errorf("call %+v: want hashInit of crypto-hash that hands over the file (%d bytes) and no bytes of its own", call, len(data))
	}
	if !slices.Equal(sortedCopy(call.Strings), sortedCopy(defaultIDs())) {
		t.Errorf("the worker was asked for %v, want %v", call.Strings, defaultIDs())
	}
}

// The reported bug: ticking more algorithms after a file was hashed did
// nothing. Now only what is missing is computed, from the file already loaded.
func TestChecksumComputesWhatIsTickedLater(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/checksum-generator/")

	data := noise(3<<20 + 5)
	want := checksum.HashAll(data)

	// BLAKE3 is a default; leave it out to start, as a person might.
	p.tick(false, "blake3")
	p.choose("#cs-drop", tempFile(t, "release.tar", data))
	if message, kind := p.waitStatus("#cs-status"); kind != "ok" {
		t.Fatalf("status %q (%s)", message, kind)
	}
	p.wasmCalls()
	if p.visible("#cs-digest-blake3") {
		t.Fatal("BLAKE3 is shown although it is not ticked")
	}
	first := p.digest("sha256")
	if first != want["sha256"] {
		t.Fatalf("sha256 %s, want %s", first, want["sha256"])
	}

	// Tick four more, without choosing the file again.
	later := []string{"blake3", "sha3-256", "xxhash64", "crc64-ecma"}
	p.tick(true, later...)
	p.waitDigests(later...)
	if message, kind := p.waitStatus("#cs-status"); kind != "ok" || !strings.HasPrefix(message, "Done: 3.00 MB") {
		t.Errorf("status %q (%s)", message, kind)
	}
	for _, id := range append(later, "sha256", "md5", "crc32") {
		if got := p.digest(id); got != want[id] {
			t.Errorf("%s: the browser computed %s, Go computed %s", id, got, want[id])
		}
	}
	// What was shown stays the same text; the later run asked for the new
	// algorithms only, and each tick was a call on the file already loaded.
	var seen []string
	for _, call := range p.wasmCalls() {
		if call.Action == "hashInit" {
			if call.Streamed != len(data) {
				t.Errorf("a run handed over %d bytes, want the loaded file of %d", call.Streamed, len(data))
			}
			seen = append(seen, call.Strings...)
		}
	}
	for _, id := range seen {
		if !slices.Contains(later, id) {
			t.Errorf("%s was computed again although it was already shown (asked for %v)", id, seen)
		}
	}
	for _, id := range later {
		if !slices.Contains(seen, id) {
			t.Errorf("%s was never asked for (asked for %v)", id, seen)
		}
	}

	// Unticking hides the row and keeps the digest; ticking again is instant.
	p.tick(false, "sha3-256")
	if slices.Contains(p.digestRows(), "sha3-256") {
		t.Error("SHA3-256 is still shown after it was unticked")
	}
	p.tick(true, "sha3-256")
	if got := p.digest("sha3-256"); got != want["sha3-256"] {
		t.Errorf("sha3-256 after ticking it again: %q", got)
	}
	p.settle()
	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("ticking an algorithm that was computed already called the worker: %+v", calls)
	}

	// The presets work on the same loaded file.
	p.click("#cs-preset-all")
	all := checksum.Algorithms()
	p.waitDigests(all...)
	for _, id := range all {
		if got := p.digest(id); got != want[id] {
			t.Errorf("%s with All: %s, want %s", id, got, want[id])
		}
	}
	if got := p.digestRows(); !slices.Equal(got, all) {
		t.Errorf("All shows %v", got)
	}
	if count := p.text("#cs-selected-count"); count != "25 of 25" {
		t.Errorf("the count says %q", count)
	}
	p.click("#cs-preset-none")
	if message, kind := p.status("#cs-status"); message != "Choose at least one algorithm." || kind != "error" {
		t.Errorf("with None: %q (%s)", message, kind)
	}
	if p.visible("#cs-result-panel") {
		t.Error("results are shown with nothing ticked")
	}
	p.click("#cs-preset-default")
	p.waitDigests(defaultIDs()...)
	if got := p.digest("blake3"); got != want["blake3"] {
		t.Errorf("blake3 after Default: %s", got)
	}
	// A group toggle ticks its members, and only them.
	p.click("#cs-preset-none")
	p.click("#cs-group-toggle-sha3")
	p.waitDigests("sha3-224", "sha3-256", "sha3-384", "sha3-512")
	if got := p.digestRows(); !slices.Equal(got, []string{"sha3-224", "sha3-256", "sha3-384", "sha3-512"}) {
		t.Errorf("the SHA-3 group shows %v", got)
	}
	if got := p.text("#cs-group-toggle-sha3"); got != "None" {
		t.Errorf("the group button says %q", got)
	}

	// Text is hashed the same way, as it is typed, with no file involved.
	text := "The quick brown fox jumps over the lazy dog"
	p.click("#cs-preset-default")
	p.click("#cs-tab-text-tab")
	p.fill("#cs-text", text)
	p.waitFor(waitTimeout, "the digest of the text", `() => document.getElementById('cs-result-title').textContent === 'Checksums of the text' && /^[0-9a-f]{64}$/.test(document.getElementById('cs-digest-sha256')?.textContent ?? '')`)
	textWant := checksum.HashAll([]byte(text))
	for _, id := range defaultIDs() {
		if got := p.digest(id); got != textWant[id] {
			t.Errorf("%s of the text: %s, want %s", id, got, textWant[id])
		}
	}
	p.wasmCalls()
	p.tick(true, "xxhash64", "adler32")
	p.waitDigests("xxhash64", "adler32")
	if got := p.digest("xxhash64"); got != textWant["xxhash64"] {
		t.Errorf("xxhash64 of the text: %s", got)
	}
	for _, call := range p.wasmCalls() {
		if call.Action != "hashText" || call.Streamed != 0 {
			t.Errorf("text went to the worker as %+v", call)
		}
	}
	// Going back to the file shows it, from scratch.
	p.click("#cs-tab-file-tab")
	p.waitFor(waitTimeout, "the file again", `() => document.getElementById('cs-result-title').textContent === 'Checksums of release.tar' && /^[0-9a-f]{64}$/.test(document.getElementById('cs-digest-sha256')?.textContent ?? '')`)
	if got := p.digest("sha256"); got != want["sha256"] {
		t.Errorf("sha256 of the file after the text: %s", got)
	}
}

func TestChecksumVerifyFindsTheAlgorithm(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/checksum-generator/")
	data := noise(1<<20 + 77)
	want := checksum.HashAll(data)
	p.choose("#cs-drop", tempFile(t, "installer.bin", data))
	p.waitStatus("#cs-status")
	p.waitDigests(defaultIDs()...)

	// Case and spaces are forgiven; the matching row says so.
	p.fill("#cs-expected", "  "+strings.ToUpper(want["sha256"])+" \n")
	if message, kind := p.waitVerdict("Match: this is the SHA-256 checksum."); message != "Match: this is the SHA-256 checksum." || kind != "ok" {
		t.Errorf("verifying the right checksum: %q (%s)", message, kind)
	}
	var marked []string
	p.run(&marked, `() => Array.from(document.querySelectorAll('#cs-results tr.is-match')).map((row) => row.dataset.algo)`)
	if !slices.Equal(marked, []string{"sha256"}) {
		t.Errorf("the highlighted rows are %v, want sha256 only", marked)
	}
	var visibleMark bool
	p.run(&visibleMark, `() => !document.querySelector('#cs-results tr[data-algo="sha256"] .match-mark').hidden`)
	if !visibleMark {
		t.Error("the matching row is highlighted by colour alone: it carries no label")
	}

	// A line of sha256sum output, whose algorithm is not ticked: it is found
	// by its length, ticked, computed, and then matched.
	if slices.Contains(p.digestRows(), "sha3-256") {
		t.Fatal("SHA3-256 is already shown")
	}
	p.wasmCalls()
	p.fill("#cs-expected", want["sha3-256"]+"  installer.bin")
	if message, kind := p.waitVerdict("Match: this is the SHA3-256 checksum."); message != "Match: this is the SHA3-256 checksum." || kind != "ok" {
		t.Errorf("verifying a checksum that was not ticked: %q (%s)", message, kind)
	}
	var ticked bool
	p.run(&ticked, `() => document.getElementById('cs-algo-sha3-256').checked`)
	if !ticked || p.digest("sha3-256") != want["sha3-256"] {
		t.Errorf("SHA3-256 ticked: %v, shown %q", ticked, p.digest("sha3-256"))
	}
	asked := []string{}
	for _, call := range p.wasmCalls() {
		asked = append(asked, call.Strings...)
	}
	for _, id := range asked {
		if slices.Contains(defaultIDs(), id) {
			t.Errorf("%s was computed again (asked for %v)", id, asked)
		}
	}

	// BSD style names its algorithm, and so is not mistaken for another
	// of the same length: here BLAKE2b-256 is not even ticked.
	p.fill("#cs-expected", "BLAKE2b-256 (installer.bin) = "+strings.ToUpper(want["blake2b-256"]))
	if message, _ := p.waitVerdict("Match: this is the BLAKE2b-256 checksum."); message != "Match: this is the BLAKE2b-256 checksum." {
		t.Errorf("verifying a BSD line: %q", message)
	}

	// A short checksum is found among the fast ones.
	p.fill("#cs-expected", want["xxhash64"]+"  installer.bin")
	if message, _ := p.waitVerdict("Match: this is the xxHash64 checksum."); message != "Match: this is the xxHash64 checksum." {
		t.Errorf("verifying a 16-character checksum: %q", message)
	}

	// A wrong checksum of a known length is refused, after trying the
	// algorithms of that length; one of an unknown length says so.
	p.fill("#cs-expected", strings.Repeat("0", 64))
	if message, kind := p.waitVerdict("No match"); kind != "warn" || !strings.Contains(message, "BLAKE3") {
		t.Errorf("verifying a wrong checksum: %q (%s)", message, kind)
	}
	p.fill("#cs-expected", strings.Repeat("0", 50))
	p.waitVerdict("none of the supported")
	p.fill("#cs-expected", "this is no checksum")
	p.waitVerdict("This does not look")
	p.fill("#cs-expected", "")
	p.waitFor(waitTimeout, "the verdict to clear", `() => document.querySelector('#cs-verify').textContent === ''`)
}

func TestChecksumCaseAndCopy(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/checksum-generator/")
	// The clipboard of a headless browser is out of reach: record what is written.
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', { value: { writeText: async (text) => { window.__copied.push(text); } }, configurable: true });
	}`)
	p.click("#cs-tab-text-tab")
	p.fill("#cs-text", "abc")
	p.waitDigests(defaultIDs()...)
	want := checksum.HashAll([]byte("abc"))

	p.click("#cs-upper")
	capitals := strings.ToUpper(want["sha256"])
	if got := p.digest("sha256"); got != capitals {
		t.Errorf("uppercase sha256: %s", got)
	}
	p.click("#cs-copy-all")
	p.click("#cs-upper")
	if got := p.digest("sha256"); got != want["sha256"] {
		t.Errorf("lowercase sha256: %s", got)
	}

	// Per-row Copy writes the digest as shown.
	p.click(`#cs-results tr[data-algo="md5"] .btn`)
	p.click("#cs-copy-all")
	var copied []string
	p.run(&copied, `() => window.__copied`)
	if len(copied) != 3 {
		t.Fatalf("%d texts were copied: %q", len(copied), copied)
	}
	var lines []string
	for _, id := range p.digestRows() {
		lines = append(lines, want[id]+"  -")
	}
	if wantAll := strings.Join(lines, "\n") + "\n"; copied[2] != wantAll {
		t.Errorf("Copy all wrote %q, want %q", copied[2], wantAll)
	}
	if !strings.Contains(copied[0], strings.ToUpper(want["sha256"])+"  -\n") {
		t.Errorf("Copy all in capitals wrote %q", copied[0])
	}
	if copied[1] != want["md5"] {
		t.Errorf("the row's Copy wrote %q, want %q", copied[1], want["md5"])
	}

	// A file's name goes after the digest.
	p.click("#cs-tab-file-tab")
	p.choose("#cs-drop", tempFile(t, "a file.txt", []byte("abc")))
	p.waitStatus("#cs-status")
	p.waitDigests(defaultIDs()...)
	p.click("#cs-copy-all")
	p.run(&copied, `() => window.__copied`)
	if last := copied[len(copied)-1]; !strings.Contains(last, want["sha256"]+"  a file.txt\n") {
		t.Errorf("Copy all of a file wrote %q", last)
	}
}

func TestChecksumCanBeCancelled(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/checksum-generator/")
	p.choose("#cs-drop", tempFile(t, "large.bin", make([]byte, 512<<20)))
	p.wait("the progress bar", `() => !document.getElementById('cs-progress-row').hidden`)
	p.click("#cs-cancel")
	if message, kind := p.waitStatus("#cs-status"); !strings.HasPrefix(message, "Cancelled.") || kind == "error" || kind == "ok" {
		t.Fatalf("status %q (%s)", message, kind)
	}
	if p.visible("#cs-result-panel") || p.visible("#cs-progress-row") {
		t.Error("a cancelled run left results or its progress bar on screen")
	}

	// The module is still there for the next run, and the page is not stuck.
	p.click("#cs-tab-text-tab")
	p.fill("#cs-text", "abc")
	p.waitDigests("sha256")
	if got := p.digest("sha256"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("sha256 of abc: %s", got)
	}
}
