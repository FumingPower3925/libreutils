package checksumgenerator

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/checksum/algorithms"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func renderPage(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestPageOffersEveryAlgorithmInItsGroup(t *testing.T) {
	html := renderPage(t)
	for _, info := range algorithms.Catalog() {
		for _, attribute := range []string{
			`data-algo="` + info.ID + `"`,
			`data-label="` + info.Label + `"`,
			fmt.Sprintf(`data-hexlen="%d"`, info.HexLen),
			`data-group="` + info.Group + `"`,
			`data-tier="` + tier(info) + `"`,
			`id="cs-algo-` + info.ID + `"`,
		} {
			if !strings.Contains(html, attribute) {
				t.Errorf("the page does not offer %s: %s is missing", info.ID, attribute)
			}
		}
	}
	for _, group := range algorithms.Groups() {
		for _, want := range []string{`id="cs-group-` + group.ID + `"`, `data-group-toggle="` + group.ID + `"`, ">" + group.Label + "<"} {
			if !strings.Contains(html, want) {
				t.Errorf("group %s: %s is missing", group.ID, want)
			}
		}
	}
	if got := strings.Count(html, " checked"); got != len(algorithms.Defaults()) {
		t.Errorf("%d algorithms are ticked, want %d", got, len(algorithms.Defaults()))
	}
	for _, id := range []string{"cs-preset-default", "cs-preset-all", "cs-preset-none", "cs-upper", "cs-copy-all", "cs-expected", "cs-text", "cs-drop"} {
		if !strings.Contains(html, `id="`+id+`"`) {
			t.Errorf("the page has no #%s", id)
		}
	}
}

// The tool must stay inside the content security policy, and must not claim
// a limit that no longer exists.
func TestPageWritesNoStylesAndNoSizeLimit(t *testing.T) {
	html := renderPage(t)
	for _, forbidden := range []string{"style=", "<style", "<script", "http://", "https://"} {
		if strings.Contains(html, forbidden) {
			t.Errorf("the page contains %q", forbidden)
		}
	}
	if strings.Contains(html, "up to") || strings.Contains(strings.ToLower(Tool.Description), "up to") {
		t.Error("the page or its description states a size limit")
	}
	if !strings.Contains(html, "Any size") {
		t.Error("the page no longer says that files of any size are accepted")
	}
	if !slices.Contains(Tool.Modules[0].Actions, "hashText") || !slices.Contains(Tool.Modules[0].Actions, "hashInit") {
		t.Error("the tool does not declare hashInit and hashText")
	}
	if strings.Contains(string(script), "arrayBuffer()") {
		t.Error("the script reads whole files on the page's thread")
	}
}

type session struct {
	Runs []struct {
		Input      string   `json:"input"`
		Algorithms []string `json:"algorithms"`
	} `json:"runs"`
	Events []string `json:"events"`
	Steps  []struct {
		Digests []string          `json:"digests"`
		Values  map[string]string `json:"values"`
		Skipped []string          `json:"skipped"`
	} `json:"steps"`
}

func (s session) runs() string {
	var out []string
	for _, run := range s.Runs {
		out = append(out, run.Input+":"+strings.Join(run.Algorithms, ","))
	}
	return strings.Join(out, " ")
}

type parsed struct {
	Digest    string  `json:"digest"`
	Name      *string `json:"name"`
	Algorithm *string `json:"algorithm"`
}

func TestScript(t *testing.T) {
	catalog := algorithms.Catalog()
	var names [][2]string
	var lengths []int
	var candidateCatalog []map[string]any
	for _, info := range catalog {
		names = append(names, [2]string{info.ID, info.Label})
		if !slices.Contains(lengths, info.HexLen) {
			lengths = append(lengths, info.HexLen)
		}
		candidateCatalog = append(candidateCatalog, map[string]any{"id": info.ID, "hexLen": info.HexLen})
	}
	sha256 := strings.Repeat("ab", 32)
	md5 := strings.Repeat("0f", 16)
	parseCases := [][2]string{
		{sha256, ""},
		{"  " + strings.ToUpper(sha256) + "\n", ""},
		{sha256[:16] + " " + sha256[16:32] + "\n" + sha256[32:48] + " " + sha256[48:], ""},
		{strings.ToUpper(sha256[:32]) + ":" + strings.ToUpper(sha256[32:]), ""},
		{sha256 + "  disk image.iso", ""},
		{sha256 + " *disk image.iso\n", ""},
		{"\\" + sha256 + "  odd\\nname", ""},
		{md5 + "  deadbeef", ""},
		{md5 + "  a", ""},
		{"SHA256 (disk image.iso) = " + sha256, ""},
		{"SHA-512/256(x.bin)= " + strings.ToUpper(sha256), ""},
		{"BLAKE2b-512 (x) = " + strings.Repeat("0", 128), ""},
		{"# generated\n" + md5 + "  one\n" + sha256 + "  two\n", ""},
		{md5 + "  one\n" + sha256 + "  two\n", "two"},
		{"nonsense", ""},
		{"   ", ""},
		{"abc", ""},
		{sha256 + "00", ""},
	}
	copyRows := []map[string]string{{"digest": "aa"}, {"digest": "BB"}}

	var response struct {
		PieceSize   int        `json:"pieceSize"`
		Parsed      []*parsed  `json:"parsed"`
		Candidates  [][]string `json:"candidates"`
		CopyAll     string     `json:"copyAll"`
		CopyNothing string     `json:"copyNothing"`
		HandedOver  []struct {
			Module  string `json:"module"`
			Action  string `json:"action"`
			Args    []any  `json:"args"`
			Options struct {
				Signal     bool `json:"signal"`
				OnProgress bool `json:"onProgress"`
				Timeout    int  `json:"timeout"`
				Stream     *struct {
					Blob      bool   `json:"blob"`
					Update    string `json:"update"`
					Final     string `json:"final"`
					Abort     string `json:"abort"`
					PieceSize int    `json:"pieceSize"`
				} `json:"stream"`
			} `json:"options"`
		} `json:"handedOver"`
		Sessions map[string]session `json:"sessions"`
	}
	jstest.Run(t, "testdata/parity.mjs", map[string]any{
		"algorithms": names,
		"lengths":    lengths,
		"catalog":    candidateCatalog,
		"parse":      parseCases,
		"candidates": [][2]any{{64, nil}, {8, nil}, {16, nil}, {32, nil}, {40, nil}, {56, nil}, {96, nil}, {128, nil}, {64, "blake3"}, {64, "md5"}, {7, nil}},
		"copyRows":   copyRows,
		"copyName":   "disk image.iso",
	}, &response)

	// --- A file goes to the module's worker as a File, to be read there.
	if response.PieceSize != 1<<20 {
		t.Errorf("pieces of %d bytes, want 1 MiB", response.PieceSize)
	}
	if len(response.HandedOver) != 2 {
		t.Fatalf("%d calls to the module, want 2", len(response.HandedOver))
	}
	file, text := response.HandedOver[0], response.HandedOver[1]
	if file.Module != "crypto-hash" || file.Action != "hashInit" || !slices.Equal(file.Args, []any{"sha256", "blake3"}) {
		t.Errorf("a file starts with %s %s %v", file.Module, file.Action, file.Args)
	}
	if s := file.Options.Stream; s == nil || !s.Blob || s.Update != "hashUpdate" || s.Final != "hashFinal" || s.Abort != "hashAbort" || s.PieceSize != 1<<20 {
		t.Errorf("a file is not streamed from the worker: %+v", file.Options.Stream)
	}
	if !file.Options.Signal || !file.Options.OnProgress || file.Options.Timeout == 0 {
		t.Errorf("a file run cannot be cancelled, followed or timed out: %+v", file.Options)
	}
	if text.Action != "hashText" || text.Options.Stream != nil {
		t.Errorf("text is hashed with %s, streamed: %v", text.Action, text.Options.Stream != nil)
	}
	// "héllo" goes as its UTF-8 bytes first, then the algorithms.
	if got := fmt.Sprint(text.Args); got != "[[104 195 169 108 108 111] md5 crc32]" {
		t.Errorf("text arguments %s, want the UTF-8 bytes of héllo, then md5 and crc32", got)
	}

	// --- Reading what was pasted.
	type want struct {
		digest, name, algorithm string
		nothing                 bool
	}
	wants := []want{
		{digest: sha256},
		{digest: sha256},
		{digest: sha256},
		{digest: strings.ToLower(sha256)},
		{digest: sha256, name: "disk image.iso"},
		{digest: sha256, name: "disk image.iso"},
		{digest: sha256, name: `odd\nname`},
		{digest: md5, name: "deadbeef"},
		{digest: md5, name: "a"},
		{digest: sha256, name: "disk image.iso", algorithm: "sha256"},
		{digest: sha256, name: "x.bin", algorithm: "sha512-256"},
		{digest: strings.Repeat("0", 128), name: "x", algorithm: "blake2b-512"},
		{digest: md5, name: "one"},
		{digest: sha256, name: "two"},
		{nothing: true},
		{nothing: true},
		{digest: "abc"},
		{digest: sha256 + "00"},
	}
	if len(response.Parsed) != len(wants) {
		t.Fatalf("%d parse results for %d cases", len(response.Parsed), len(wants))
	}
	for i, w := range wants {
		got := response.Parsed[i]
		if w.nothing {
			if got != nil {
				t.Errorf("case %d (%q): got %+v, want nothing", i, parseCases[i][0], got)
			}
			continue
		}
		if got == nil {
			t.Errorf("case %d (%q): got nothing", i, parseCases[i][0])
			continue
		}
		name, algorithm := "", ""
		if got.Name != nil {
			name = *got.Name
		}
		if got.Algorithm != nil {
			algorithm = *got.Algorithm
		}
		if got.Digest != w.digest || name != w.name || algorithm != w.algorithm {
			t.Errorf("case %d (%q): got digest %q, name %q, algorithm %q; want %q, %q, %q", i, parseCases[i][0], got.Digest, name, algorithm, w.digest, w.name, w.algorithm)
		}
	}

	// --- A digest's length says which algorithms it could be.
	wantCandidates := map[int][]string{
		0:  {algorithms.AlgoBLAKE3, algorithms.AlgoBLAKE2b256, algorithms.AlgoBLAKE2s256, algorithms.AlgoSHA256, algorithms.AlgoSHA512256, algorithms.AlgoSHA3256},
		1:  {algorithms.AlgoCRC32, algorithms.AlgoAdler32, algorithms.AlgoFNV1a32},
		2:  {algorithms.AlgoCRC64ISO, algorithms.AlgoCRC64ECMA, algorithms.AlgoFNV1a64, algorithms.AlgoXXHash64},
		3:  {algorithms.AlgoMD5, algorithms.AlgoFNV1a128},
		4:  {algorithms.AlgoSHA1, algorithms.AlgoRIPEMD160},
		5:  {algorithms.AlgoSHA224, algorithms.AlgoSHA512224, algorithms.AlgoSHA3224},
		6:  {algorithms.AlgoSHA384, algorithms.AlgoSHA3384},
		7:  {algorithms.AlgoBLAKE2b512, algorithms.AlgoSHA512, algorithms.AlgoSHA3512},
		8:  {algorithms.AlgoBLAKE3},
		9:  {},
		10: {},
	}
	for i, want := range wantCandidates {
		got := slices.Clone(response.Candidates[i])
		slices.Sort(got)
		want = slices.Clone(want)
		slices.Sort(want)
		if got == nil {
			got = []string{}
		}
		if !slices.Equal(got, want) {
			t.Errorf("candidates %d = %v, want %v", i, got, want)
		}
	}

	// --- Copy all writes what sha256sum -c reads.
	if response.CopyAll != "aa  disk image.iso\nBB  disk image.iso\n" || response.CopyNothing != "" {
		t.Errorf("Copy all wrote %q, and %q for nothing", response.CopyAll, response.CopyNothing)
	}

	// --- Only what is missing is computed.
	inc := response.Sessions["incremental"]
	if got, want := inc.runs(), "a:sha256,md5 a:blake3,xxhash64"; got != want {
		t.Errorf("incremental runs: %q, want %q", got, want)
	}
	if len(inc.Steps) != 5 {
		t.Fatalf("incremental: %d steps", len(inc.Steps))
	}
	for i, want := range [][]string{
		{"md5", "sha256"},
		{"blake3", "md5", "sha256", "xxhash64"},
		{"blake3", "md5", "sha256", "xxhash64"}, // unticking forgets nothing
		{"blake3", "md5", "sha256", "xxhash64"},
		{"blake3", "md5", "sha256", "xxhash64"},
	} {
		if !slices.Equal(inc.Steps[i].Digests, want) {
			t.Errorf("incremental step %d holds %v, want %v", i, inc.Steps[i].Digests, want)
		}
	}

	if next := response.Sessions["newInput"]; next.runs() != "a:sha256 b:sha256,md5" || len(next.Steps[0].Digests) != 0 {
		t.Errorf("a new input: runs %q, digests kept %v", next.runs(), next.Steps[0].Digests)
	}

	// Ticking during a run waits for it: never two at once, and the second
	// run holds only what the first did not.
	during := response.Sessions["whileRunning"]
	if got, want := during.runs(), "big:sha256 big:sha3-256,blake3"; got != want {
		t.Errorf("ticking during a run: runs %q, want %q", got, want)
	}
	if last := during.Steps[len(during.Steps)-1]; !slices.Equal(last.Digests, []string{"blake3", "sha256", "sha3-256"}) {
		t.Errorf("ticking during a run ends with %v", last.Digests)
	}

	// The result of a run for an input that is gone is thrown away.
	replaced := response.Sessions["replaced"]
	if got, want := replaced.runs(), "old:sha256 new:sha256"; got != want {
		t.Errorf("replacing the input: runs %q, want %q", got, want)
	}
	if v := replaced.Steps[0].Values["sha256"]; v != "sha256:new" {
		t.Errorf("replacing the input kept %q", v)
	}

	// A cancelled run is reported and not retried, until asked for again.
	cancelled := response.Sessions["cancelled"]
	if !slices.Contains(cancelled.Events, "error:cancelled") || len(cancelled.Runs) != 2 {
		t.Errorf("cancelling: events %v, runs %q", cancelled.Events, cancelled.runs())
	}
	if s := cancelled.Steps[0]; len(s.Digests) != 0 || !slices.Equal(s.Skipped, []string{"md5", "sha256"}) {
		t.Errorf("after cancelling: digests %v, skipped %v", s.Digests, s.Skipped)
	}
	if s := cancelled.Steps[1]; !slices.Equal(s.Digests, []string{"sha256"}) || len(s.Skipped) != 0 {
		t.Errorf("after retrying: digests %v, skipped %v", s.Digests, s.Skipped)
	}

	if first := response.Sessions["wantFirst"]; first.runs() != "late:sha256,md5" || !slices.Equal(first.Steps[0].Digests, []string{"md5", "sha256"}) {
		t.Errorf("wanting before there is an input: runs %q, digests %v", first.runs(), first.Steps[0].Digests)
	}

	// A failure is reported once and not retried in a loop.
	failed := response.Sessions["failed"]
	if len(failed.Runs) != 1 || !slices.Contains(failed.Events, "error:the module failed") {
		t.Errorf("a failing run: runs %q, events %v", failed.runs(), failed.Events)
	}
}
