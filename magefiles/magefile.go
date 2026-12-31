//go:build mage

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/magefile/mage/mg"
)

// Default is the target run when mage is invoked without arguments.
var Default = Build

var wasmPackages = []string{
	"./pkg/tools/...",
	"./internal/wasmrt/...",
	"./cmd/wasm/...",
}

var wasmEnv = map[string]string{
	"GOOS":   "js",
	"GOARCH": "wasm",
}

// Build compiles the WebAssembly modules and writes the static site to dist/.
func Build() error {
	return runRoot("go", "run", "./cmd/build", "-out", "dist")
}

// Serve builds the site and serves dist/ locally at http://127.0.0.1:8080.
func Serve() error {
	return runRoot("go", "run", "./cmd/build", "-out", "dist", "-serve", "127.0.0.1:8080")
}

// Test runs the Go test suite with the race detector and randomized order.
func Test() error {
	return runRoot("go", "test", "-race", "-count=1", "-shuffle=on", "./...")
}

// TestWasm compiles and runs the WebAssembly package tests under Node.js.
func TestWasm() error {
	goroot, err := outputRoot("go", "env", "GOROOT")
	if err != nil {
		return fmt.Errorf("resolving GOROOT: %w", err)
	}
	wasmExec := filepath.Join(goroot, "lib", "wasm", "go_js_wasm_exec")
	args := slices.Concat([]string{"test", "-count=1", "-exec", wasmExec}, wasmPackages)
	return runRootEnv(wasmEnv, "go", args...)
}

// TestTinyGo runs the internal/wasmrt tests compiled with TinyGo 0.45.0.
func TestTinyGo() error {
	bin, err := findTinyGo()
	if err != nil {
		return err
	}
	return runRoot(bin, "test", "-target=wasm", "./internal/wasmrt/")
}

func findTinyGo() (string, error) {
	const wantVersion = "0.45.0"
	if envBin := os.Getenv("TINYGO"); envBin != "" {
		return envBin, nil
	}
	hasVersion := func(bin string) bool {
		out, err := exec.CommandContext(context.Background(), bin, "version").Output()
		if err != nil {
			return false
		}
		fields := strings.Fields(string(out))
		return len(fields) >= 3 && fields[0] == "tinygo" && fields[1] == "version" && fields[2] == wantVersion
	}
	if pathBin, err := exec.LookPath("tinygo"); err == nil && hasVersion(pathBin) {
		return pathBin, nil
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		cached := filepath.Join(cacheDir, "libreutils", "tinygo-"+wantVersion, "bin", "tinygo")
		if hasVersion(cached) {
			return cached, nil
		}
	}
	return "", fmt.Errorf("tinygo %s not found on PATH or in user cache (run mage build first or set TINYGO)", wantVersion)
}

// Fuzz runs every fuzz target for FUZZTIME (default 15s).
func Fuzz() error {
	fuzzTime := os.Getenv("FUZZTIME")
	if fuzzTime == "" {
		fuzzTime = "15s"
	}
	targets := []struct {
		fn  string
		pkg string
	}{
		{"FuzzScrub", "./pkg/tools/metadatascrubber"},
		{"FuzzArchive", "./pkg/tools/archive"},
		{"FuzzDecrypt", "./pkg/tools/envelope"},
		{"FuzzLegacyPayload", "./pkg/tools/envelope"},
		{"FuzzRoundTrip", "./pkg/tools/textencode"},
	}
	for _, t := range targets {
		err := runRoot(
			"go", "test",
			"-run=^$",
			"-fuzz=^"+t.fn+"$",
			"-fuzztime="+fuzzTime,
			t.pkg,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// Vet runs go vet for native, WebAssembly, end-to-end and magefile packages.
func Vet() error {
	if err := runRoot("go", "vet", "./..."); err != nil {
		return err
	}
	if err := runRootEnv(wasmEnv, "go", slices.Concat([]string{"vet"}, wasmPackages)...); err != nil {
		return err
	}
	if err := runRoot("go", "vet", "-tags=e2e", "./e2e"); err != nil {
		return err
	}
	return runRoot("go", "-C", "magefiles", "vet", "-tags=mage", "./...")
}

// Fix runs go fix -diff across native, WebAssembly, end-to-end and magefile packages.
func Fix() error {
	if err := runRoot("go", "fix", "-diff", "./..."); err != nil {
		return err
	}
	if err := runRootEnv(wasmEnv, "go", slices.Concat([]string{"fix", "-diff"}, wasmPackages)...); err != nil {
		return err
	}
	if err := runRoot("go", "fix", "-diff", "-tags=e2e", "./e2e"); err != nil {
		return err
	}
	return runRoot("go", "-C", "magefiles", "fix", "-diff", "-tags=mage", "./...")
}

// Fmt verifies that all Go files in the repository are formatted with gofmt.
func Fmt() error {
	unformatted, err := outputRoot("gofmt", "-l", ".")
	if err != nil {
		return err
	}
	if unformatted != "" {
		return fmt.Errorf("files not formatted with gofmt (run gofmt -w .):\n%s", unformatted)
	}
	return nil
}

// Lint runs golangci-lint across native, WebAssembly, end-to-end and magefile packages.
func Lint() error {
	bin := os.Getenv("GOLANGCI_LINT")
	if bin == "" {
		var err error
		bin, err = exec.LookPath("golangci-lint")
		if err != nil {
			return fmt.Errorf("golangci-lint not found on PATH: %w", err)
		}
	}
	if err := runRoot(bin, "run", "./..."); err != nil {
		return err
	}
	if err := runRootEnv(wasmEnv, bin, slices.Concat([]string{"run"}, wasmPackages)...); err != nil {
		return err
	}
	if err := runRoot(bin, "run", "--build-tags=e2e", "./e2e/..."); err != nil {
		return err
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return runDirEnv(filepath.Join(root, "magefiles"), nil, bin, "run", "--build-tags=mage", "./...")
}

// Check runs formatting, fix, vet, unit tests, WebAssembly tests, TinyGo tests and module checks.
func Check() error {
	mg.SerialDeps(Fmt, Fix, Vet, Test, TestWasm, TestTinyGo)
	if err := runRoot("go", "mod", "verify"); err != nil {
		return err
	}
	if err := runRoot("go", "mod", "tidy", "-diff"); err != nil {
		return err
	}
	if err := runRoot("go", "-C", "magefiles", "mod", "verify"); err != nil {
		return err
	}
	return runRoot("go", "-C", "magefiles", "mod", "tidy", "-diff")
}

// E2E builds dist/ and runs the headless browser end-to-end test suite.
func E2E() error {
	mg.SerialDeps(Build)
	root, err := repoRoot()
	if err != nil {
		return err
	}
	var env map[string]string
	if os.Getenv("LU_E2E_DIST") == "" {
		env = map[string]string{
			"LU_E2E_DIST": filepath.Join(root, "dist"),
		}
	}
	return runRootEnv(env, "go", "test", "-count=1", "-tags=e2e", "-v", "./e2e")
}

// Clean removes the generated dist/ directory.
func Clean() error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(root, "dist"))
}

func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("getting working directory: %w", err)
	}
	for {
		if isRepoRoot(dir) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("could not find repository root")
		}
		dir = parent
	}
}

func isRepoRoot(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, "cmd", "build"))
	return err == nil && info.IsDir()
}

func runRoot(name string, args ...string) error {
	return runRootEnv(nil, name, args...)
}

func runRootEnv(extra map[string]string, name string, args ...string) error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return runDirEnv(root, extra, name, args...)
}

func runDirEnv(dir string, extra map[string]string, name string, args ...string) error {
	if mg.Verbose() {
		fmt.Fprintf(os.Stderr, "exec (%s): %s %s\n", dir, name, strings.Join(args, " "))
	}
	cmd := exec.CommandContext(context.Background(), name, args...)
	cmd.Dir = dir
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if len(extra) > 0 {
		env := os.Environ()
		for k, v := range extra {
			env = append(env, k+"="+v)
		}
		cmd.Env = env
	}
	return cmd.Run()
}

func outputRoot(name string, args ...string) (string, error) {
	root, err := repoRoot()
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(context.Background(), name, args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && len(exitErr.Stderr) > 0 {
			return "", fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, bytes.TrimSpace(exitErr.Stderr))
		}
		return "", fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}
