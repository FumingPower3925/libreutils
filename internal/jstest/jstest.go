// Package jstest runs a tool's browser script under Node.js, so that a Go
// test can hold the script to the Go engine it mirrors without starting a
// browser. Node.js is only a test runner here: nothing is installed from npm.
package jstest

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// RequireEnv, when set to a non-empty value, turns a missing Node.js from a
// skipped test into a failed one. The continuous integration sets it.
const RequireEnv = "LU_REQUIRE_NODE"

// Run executes the ES module harness with Node.js. The harness receives
// input, encoded as JSON, on standard input and must print one JSON value,
// which is decoded into output. Paths are relative to the test's directory.
//
// The harness imports the script under test with loadModule from harness.mjs
// conventions: it reads the file and imports it from a data URL, which makes
// Node.js treat it as an ES module whatever the file is called.
func Run(t testing.TB, harness string, input, output any) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv(RequireEnv) != "" {
			t.Fatalf("Node.js is required (%s is set) but was not found: %v", RequireEnv, err)
		}
		t.Skip("Node.js is not installed; the browser script is checked by the end-to-end tests instead")
	}
	path, err := filepath.Abs(harness)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), node, path)
	cmd.Stdin = bytes.NewReader(payload)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("node %s: %v\n%s", harness, err, stderr.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), output); err != nil {
		t.Fatalf("node %s printed something that is not JSON: %v\n%s", harness, err, stdout.String())
	}
}

// Check fails the test if source does not parse as JavaScript, either as an
// ES module or as a classic script. Like Run, it skips without Node.js.
func Check(t testing.TB, name string, source []byte, module bool) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv(RequireEnv) != "" {
			t.Fatalf("Node.js is required (%s is set) but was not found: %v", RequireEnv, err)
		}
		t.Skip("Node.js is not installed; the scripts are checked by the end-to-end tests instead")
	}
	// Node.js decides between the two grammars by the file extension.
	extension := ".cjs"
	if module {
		extension = ".mjs"
	}
	path := filepath.Join(t.TempDir(), "check"+extension)
	if err := os.WriteFile(path, source, 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.CommandContext(t.Context(), node, "--check", path).CombinedOutput(); err != nil {
		t.Errorf("%s does not parse: %v\n%s", name, err, output)
	}
}
