package checksumgenerator

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/checksum"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPageOffersEveryAlgorithm(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, algorithm := range checksum.Algorithms() {
		label, ok := algorithmLabels[algorithm]
		if !ok {
			t.Errorf("algorithm %q has no label", algorithm)
		}
		if !strings.Contains(html, `data-algo="`+algorithm+`"`) || !strings.Contains(html, `data-label="`+label+`"`) {
			t.Errorf("the page does not offer %s", algorithm)
		}
	}
	if len(algorithmLabels) != len(checksum.Algorithms()) {
		t.Errorf("%d labels for %d algorithms", len(algorithmLabels), len(checksum.Algorithms()))
	}
	for _, algorithm := range defaultAlgorithms {
		if !slices.Contains(checksum.Algorithms(), algorithm) {
			t.Errorf("default algorithm %q is not one the engine knows", algorithm)
		}
	}
	if got := strings.Count(html, " checked"); got != len(defaultAlgorithms) {
		t.Errorf("%d algorithms are ticked, want %d", got, len(defaultAlgorithms))
	}
}

// pattern mirrors the test data the harness generates.
func pattern(size int) []byte {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i*31 + 7)
	}
	return data
}

type jsCall struct {
	Module      string   `json:"module"`
	Action      string   `json:"action"`
	Algorithms  []string `json:"algorithms"`
	Handle      int      `json:"handle"`
	Bytes       int      `json:"bytes"`
	Transferred bool     `json:"transferred"`
}

type jsRun struct {
	Calls    []jsCall `json:"calls"`
	Progress [][2]int `json:"progress"`
	Result   *struct {
		Digests map[string]string `json:"digests"`
		Size    int               `json:"size"`
	} `json:"result"`
	Error string `json:"error"`
}

func actions(calls []jsCall) string {
	var names []string
	for _, call := range calls {
		names = append(names, call.Action)
	}
	return strings.Join(names, " ")
}

// The script must feed a file to the module piece by piece, in order,
// handing each piece over instead of copying it, and must release the
// module's state when a run is cancelled or fails.
func TestScriptStreamsInPieces(t *testing.T) {
	type run struct {
		Size         int  `json:"size"`
		ChunkSize    *int `json:"chunkSize"`
		AbortAfter   int  `json:"abortAfter,omitempty"`
		FailAtUpdate int  `json:"failAtUpdate,omitempty"`
	}
	chunk := func(n int) *int { return &n }
	runs := []run{
		{Size: 0, ChunkSize: chunk(1000)},
		{Size: 1, ChunkSize: chunk(1000)},
		{Size: 999, ChunkSize: chunk(1000)},
		{Size: 1000, ChunkSize: chunk(1000)},
		{Size: 1001, ChunkSize: chunk(1000)},
		{Size: 10_000, ChunkSize: chunk(1000)},
		{Size: 10_500, ChunkSize: chunk(4096)},
		{Size: 70_000},
		{Size: 10_000, ChunkSize: chunk(1000), AbortAfter: 3},
		{Size: 10_000, ChunkSize: chunk(1000), FailAtUpdate: 5},
	}
	var response struct {
		ChunkSize int       `json:"chunkSize"`
		Runs      []jsRun   `json:"runs"`
		Matches   []*string `json:"matches"`
	}
	digests := map[string]string{"md5": "d41d8cd98f00b204e9800998ecf8427e", "sha1": "da39a3ee5e6b4b0d3255bfef95601890afd80709"}
	matches := [][2]any{
		{"d41d8cd98f00b204e9800998ecf8427e", digests},
		{"  D41D8CD98F00B204E9800998ECF8427E\n", digests},
		{"da39a3ee5e6b4b0d3255bfef95601890afd80709", digests},
		{"da39a3ee5e6b4b0d3255bfef95601890afd8070", digests},
		{"", digests},
		{"   ", digests},
		{"d41d8cd98f00b204e9800998ecf8427e", map[string]string{}},
	}
	jstest.Run(t, "testdata/parity.mjs", map[string]any{"runs": runs, "matches": matches}, &response)

	if response.ChunkSize != 8<<20 {
		t.Errorf("the script reads %d bytes at a time, want 8 MiB", response.ChunkSize)
	}
	if len(response.Runs) != len(runs) {
		t.Fatalf("got %d runs, want %d", len(response.Runs), len(runs))
	}
	for i, tc := range runs {
		got := response.Runs[i]
		size := response.ChunkSize
		if tc.ChunkSize != nil {
			size = *tc.ChunkSize
		}
		pieces := (tc.Size + size - 1) / size

		if first := got.Calls[0]; first.Action != "hashInit" || !slices.Equal(first.Algorithms, []string{"sha256"}) {
			t.Errorf("run %d: the first call is %+v", i, first)
		}
		for _, call := range got.Calls {
			if call.Module != "crypto-hash" {
				t.Errorf("run %d: %s went to module %q", i, call.Action, call.Module)
			}
			if call.Action != "hashInit" && call.Handle != 41 {
				t.Errorf("run %d: %s used handle %d, not the one hashInit returned", i, call.Action, call.Handle)
			}
			if call.Action == "hashUpdate" && call.Bytes > 0 && !call.Transferred {
				t.Errorf("run %d: a piece was copied to the worker instead of handed over", i)
			}
		}

		switch {
		case tc.AbortAfter > 0:
			want := "hashInit" + strings.Repeat(" hashUpdate", tc.AbortAfter) + " hashAbort"
			if got.Error != "aborted" || actions(got.Calls) != want {
				t.Errorf("run %d: cancelled run ended with %q after calls %q, want %q", i, got.Error, actions(got.Calls), want)
			}
		case tc.FailAtUpdate > 0:
			want := "hashInit" + strings.Repeat(" hashUpdate", tc.FailAtUpdate) + " hashAbort"
			if got.Error != "the module failed" || actions(got.Calls) != want {
				t.Errorf("run %d: failed run ended with %q after calls %q, want %q", i, got.Error, actions(got.Calls), want)
			}
		default:
			want := "hashInit" + strings.Repeat(" hashUpdate", pieces) + " hashFinal"
			if actions(got.Calls) != want {
				t.Errorf("run %d: calls %q, want %q", i, actions(got.Calls), want)
			}
			if got.Result == nil || got.Result.Size != tc.Size {
				t.Errorf("run %d: result %+v, error %q", i, got.Result, got.Error)
				continue
			}
			// The pieces, put together again, are the file.
			if sum, _ := checksum.Hash("sha256", pattern(tc.Size)); got.Result.Digests["sha256"] != sum {
				t.Errorf("run %d: the pieces do not add up to the file", i)
			}
			for n, call := range got.Calls[1 : len(got.Calls)-1] {
				if want := min(size, tc.Size-n*size); call.Bytes != want {
					t.Errorf("run %d: piece %d has %d bytes, want %d", i, n, call.Bytes, want)
				}
			}
			if len(got.Progress) != pieces || (pieces > 0 && got.Progress[pieces-1] != [2]int{tc.Size, tc.Size}) {
				t.Errorf("run %d: progress %v", i, got.Progress)
			}
		}
	}

	wantMatches := []string{"md5", "md5", "sha1", "", "", "", ""}
	for i, want := range wantMatches {
		got := ""
		if response.Matches[i] != nil {
			got = *response.Matches[i]
		}
		if got != want {
			t.Errorf("match %d = %q, want %q", i, got, want)
		}
	}
	// The script compares the way the engine does.
	if !checksum.Equal("  D41D8CD98F00B204E9800998ECF8427E\n", digests["md5"]) {
		t.Error("the engine no longer ignores case and white space")
	}
}
