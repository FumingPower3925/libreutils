package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FumingPower3925/libreutils/internal/site"
)

// modulePath is the import path of this module. The WebAssembly modules are
// the commands below cmd/wasm.
const modulePath = "github.com/FumingPower3925/libreutils"

// compiler identifies which Go compiler builds a WebAssembly module.
type compiler string

const (
	compilerGo     compiler = "go"
	compilerTinyGo compiler = "tinygo"
)

// tinyGoVersion is the pinned TinyGo release used for TinyGo WebAssembly
// modules so builds stay reproducible across dev machines, CI and Cloudflare
// Pages.
const tinyGoVersion = "0.45.0"

const (
	tinyGoReleaseBaseURL  = "https://github.com/tinygo-org/tinygo/releases/download/v" + tinyGoVersion
	tinyGoAssetAPIBaseURL = "https://api.github.com/repos/tinygo-org/tinygo/releases/assets"
)

// tinyGoArchive describes one official TinyGo release archive and its exact
// SHA-256 digest from the GitHub v0.45.0 release.
type tinyGoArchive struct {
	filename string
	assetID  string
	sha256   string
}

var tinyGoReleases = map[string]tinyGoArchive{
	"linux/amd64": {
		filename: "tinygo" + tinyGoVersion + ".linux-amd64.tar.gz",
		assetID:  "819226610",
		sha256:   "a8557e525b8b125b02ca52b6ece5ec3bd9bda8e6d9a04321a3b3a9c5c82bc8a8",
	},
	"linux/arm64": {
		filename: "tinygo" + tinyGoVersion + ".linux-arm64.tar.gz",
		assetID:  "819226606",
		sha256:   "20884c786bd891a6dc7f195d9fd71ddf2a9554039a039d9d5b986667cfb81576",
	},
	"darwin/amd64": {
		filename: "tinygo" + tinyGoVersion + ".darwin-amd64.tar.gz",
		assetID:  "819226608",
		sha256:   "75b73c69374a6a71b2e21dedd5d244bb3a8c2fd680c3df2fa5c2576319501979",
	},
	"darwin/arm64": {
		filename: "tinygo" + tinyGoVersion + ".darwin-arm64.tar.gz",
		assetID:  "819226609",
		sha256:   "3feb25a3f5c0a9f95351724bd587611ff80fba29a6e26100d777ff8fe5c513a7",
	},
}

// moduleCompilers maps each WebAssembly module to the compiler that builds it.
// crypto-hash, image-compressor and metadata-scrubber compile cleanly with
// TinyGo for much smaller downloads; archive-manager stays on standard Go.
var moduleCompilers = map[string]compiler{
	"archive-manager":   compilerGo,
	"crypto-hash":       compilerTinyGo,
	"image-compressor":  compilerTinyGo,
	"metadata-scrubber": compilerTinyGo,
}

// compilerFor returns the compiler assigned to module name.
func compilerFor(name string) (compiler, error) {
	c, ok := moduleCompilers[name]
	if !ok {
		return "", fmt.Errorf("no compiler configured for WebAssembly module %q", name)
	}
	return c, nil
}

// toolchain holds the Go and TinyGo distributions that compile the modules.
type toolchain struct {
	goCommand      string // the go command
	goVersion      string // for example "go1.27.5"
	source         string // the directory that holds go.mod
	goWasmExec     string // $GOROOT/lib/wasm/wasm_exec.js
	tinyGoCommand  string // the tinygo 0.45.0 command
	tinyGoVersion  string // "0.45.0"
	tinyGoWasmExec string // $TINYGOROOT/targets/wasm_exec.js
}

// findGoToolchain asks the go command where things are. The script that starts
// a module must come from the same distribution that compiles it, so it is
// looked up through the same command.
func findGoToolchain(ctx context.Context) (toolchain, error) {
	command, err := exec.LookPath("go")
	if err != nil {
		return toolchain{}, fmt.Errorf("the go command is needed to compile the WebAssembly modules: %w", err)
	}
	out, err := exec.CommandContext(ctx, command, "env", "-json", "GOROOT", "GOMOD", "GOVERSION").Output()
	if err != nil {
		return toolchain{}, fmt.Errorf("go env: %w", err)
	}
	var env struct{ GOROOT, GOMOD, GOVERSION string }
	if err := json.Unmarshal(out, &env); err != nil {
		return toolchain{}, fmt.Errorf("go env: %w", err)
	}
	if env.GOROOT == "" {
		return toolchain{}, errors.New("go env does not say where the Go distribution is (GOROOT)")
	}
	if env.GOMOD == "" || env.GOMOD == os.DevNull {
		return toolchain{}, errors.New("the build must run inside the LibreUtils source tree")
	}
	return toolchain{
		goCommand:  command,
		goVersion:  env.GOVERSION,
		source:     filepath.Dir(env.GOMOD),
		goWasmExec: filepath.Join(env.GOROOT, "lib", "wasm", "wasm_exec.js"),
	}, nil
}

// findToolchain resolves both the Go distribution and, when any module uses
// TinyGo, the pinned TinyGo 0.45.0 distribution.
func findToolchain(ctx context.Context, modules []string, stdout io.Writer) (toolchain, error) {
	tc, err := findGoToolchain(ctx)
	if err != nil {
		return toolchain{}, err
	}
	needsTinyGo := false
	for _, name := range modules {
		c, err := compilerFor(name)
		if err != nil {
			return toolchain{}, err
		}
		if c == compilerTinyGo {
			needsTinyGo = true
		}
	}
	if !needsTinyGo {
		return tc, nil
	}
	cmd, wasmExec, err := findOrDownloadTinyGo(ctx, stdout)
	if err != nil {
		return toolchain{}, err
	}
	tc.tinyGoCommand = cmd
	tc.tinyGoVersion = tinyGoVersion
	tc.tinyGoWasmExec = wasmExec
	return tc, nil
}

// parseTinyGoVersion extracts the semantic version from `tinygo version`
// output, such as "tinygo version 0.45.0 linux/amd64 ...".
func parseTinyGoVersion(output string) string {
	fields := strings.Fields(output)
	if len(fields) >= 3 && fields[0] == "tinygo" && fields[1] == "version" {
		return fields[2]
	}
	return ""
}

// probeTinyGo checks whether binary is TinyGo tinyGoVersion and returns the
// path to its targets/wasm_exec.js script.
func probeTinyGo(ctx context.Context, binary string) (string, bool) {
	verOut, err := exec.CommandContext(ctx, binary, "version").Output()
	if err != nil || parseTinyGoVersion(string(verOut)) != tinyGoVersion {
		return "", false
	}
	rootOut, err := exec.CommandContext(ctx, binary, "env", "TINYGOROOT").Output()
	if err != nil {
		return "", false
	}
	root := strings.TrimSpace(string(rootOut))
	if root == "" {
		return "", false
	}
	wasmExec := filepath.Join(root, "targets", "wasm_exec.js")
	info, err := os.Stat(wasmExec)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return wasmExec, true
}

// tinyGoCacheDir returns the cache directory where TinyGo tinyGoVersion is
// stored when downloaded automatically.
func tinyGoCacheDir() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "libreutils", "tinygo-"+tinyGoVersion)
}

// findOrDownloadTinyGo locates TinyGo 0.45.0 on PATH, then in the user cache
// directory, and otherwise downloads and verifies the official release tarball.
func findOrDownloadTinyGo(ctx context.Context, stdout io.Writer) (binary, wasmExec string, err error) {
	if pathBin, lookErr := exec.LookPath("tinygo"); lookErr == nil {
		if execScript, ok := probeTinyGo(ctx, pathBin); ok {
			return pathBin, execScript, nil
		}
	}

	installDir := tinyGoCacheDir()
	cachedBin := filepath.Join(installDir, "bin", "tinygo")
	if execScript, ok := probeTinyGo(ctx, cachedBin); ok {
		return cachedBin, execScript, nil
	}

	platform := runtime.GOOS + "/" + runtime.GOARCH
	archive, ok := tinyGoReleases[platform]
	if !ok {
		return "", "", fmt.Errorf("TinyGo %s is not on PATH and no official release tarball is configured for %s; install TinyGo %s manually",
			tinyGoVersion, platform, tinyGoVersion)
	}
	if err := downloadTinyGo(ctx, tinyGoReleaseBaseURL, tinyGoAssetAPIBaseURL, archive, installDir, stdout); err != nil {
		return "", "", err
	}
	execScript, ok := probeTinyGo(ctx, cachedBin)
	if !ok {
		return "", "", fmt.Errorf("downloaded TinyGo %s to %s, but %s is not usable", tinyGoVersion, installDir, cachedBin)
	}
	return cachedBin, execScript, nil
}

const (
	maxTarFileSize  = 512 << 20 // 512 MiB per file (bin/tinygo is ~187 MiB)
	maxTarTotalSize = 2 << 30   // 2 GiB total extracted bytes
)

// downloadTinyGo fetches archive from baseURL (falling back on 5xx to the
// official GitHub Releases API asset endpoint when assetAPIBaseURL and
// archive.assetID are set), verifies its SHA-256 digest before extracting, and
// installs it atomically into installDir.
func downloadTinyGo(ctx context.Context, baseURL, assetAPIBaseURL string, archive tinyGoArchive, installDir string, stdout io.Writer) error {
	parent := filepath.Dir(installDir)
	if err := os.MkdirAll(parent, 0o750); err != nil {
		return fmt.Errorf("creating TinyGo cache directory: %w", err)
	}

	fmt.Fprintf(stdout, "Downloading TinyGo %s (%s)...\n", tinyGoVersion, archive.filename)

	resp, usedURL, err := fetchTinyGoArchive(ctx, baseURL, assetAPIBaseURL, archive)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	tarball, err := os.CreateTemp(parent, "tinygo-download-*.tar.gz")
	if err != nil {
		return fmt.Errorf("creating temporary tarball: %w", err)
	}
	tarballPath := tarball.Name()
	defer os.Remove(tarballPath)

	hasher := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tarball, hasher), io.LimitReader(resp.Body, maxTarFileSize)); err != nil {
		_ = tarball.Close()
		return fmt.Errorf("saving %s: %w", usedURL, err)
	}
	if err := tarball.Close(); err != nil {
		return fmt.Errorf("closing temporary tarball: %w", err)
	}

	gotDigest := hex.EncodeToString(hasher.Sum(nil))
	if gotDigest != archive.sha256 {
		return fmt.Errorf("SHA-256 mismatch for %s: got %s, want %s", archive.filename, gotDigest, archive.sha256)
	}

	staging, err := os.MkdirTemp(parent, "tinygo-extract-*")
	if err != nil {
		return fmt.Errorf("creating TinyGo staging directory: %w", err)
	}
	cleaned := false
	defer func() {
		if !cleaned {
			_ = os.RemoveAll(staging)
		}
	}()

	if err := extractTarGz(tarballPath, staging); err != nil {
		return fmt.Errorf("extracting %s: %w", archive.filename, err)
	}

	if err := os.Rename(staging, installDir); err != nil {
		// Another build may have finished installing into installDir first, or
		// an incomplete directory may already exist there.
		if _, ok := probeTinyGo(ctx, filepath.Join(installDir, "bin", "tinygo")); ok {
			return nil
		}
		if rmErr := os.RemoveAll(installDir); rmErr != nil {
			return fmt.Errorf("replacing %s: %w (cleanup: %w)", installDir, err, rmErr)
		}
		if err := os.Rename(staging, installDir); err != nil {
			return fmt.Errorf("installing TinyGo to %s: %w", installDir, err)
		}
	}
	cleaned = true
	return nil
}

func fetchTinyGoArchive(ctx context.Context, baseURL, assetAPIBaseURL string, archive tinyGoArchive) (*http.Response, string, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	primaryURL := strings.TrimRight(baseURL, "/") + "/" + archive.filename
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, primaryURL, http.NoBody)
	if err != nil {
		return nil, "", fmt.Errorf("building TinyGo download request: %w", err)
	}
	resp, err := client.Do(req)
	if err == nil && resp.StatusCode == http.StatusOK {
		return resp, primaryURL, nil
	}
	primaryStatus := 0
	if resp != nil {
		primaryStatus = resp.StatusCode
		_ = resp.Body.Close()
	}

	// Retry via the official GitHub Releases API asset endpoint when the
	// direct release URL fails with a 5xx response.
	if (err != nil || primaryStatus >= 500) && assetAPIBaseURL != "" && archive.assetID != "" {
		apiURL := strings.TrimRight(assetAPIBaseURL, "/") + "/" + archive.assetID
		apiReq, apiReqErr := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, http.NoBody)
		if apiReqErr == nil {
			apiReq.Header.Set("Accept", "application/octet-stream")
			apiResp, apiErr := client.Do(apiReq)
			if apiErr == nil && apiResp.StatusCode == http.StatusOK {
				return apiResp, apiURL, nil
			}
			if apiResp != nil {
				_ = apiResp.Body.Close()
			}
		}
	}
	if err != nil {
		return nil, "", fmt.Errorf("downloading %s: %w", primaryURL, err)
	}
	return nil, "", fmt.Errorf("downloading %s: unexpected HTTP %d", primaryURL, primaryStatus)
}

// extractTarGz unpacks a .tar.gz archive into dst, stripping the leading
// top-level directory component (for example "tinygo/"). Paths are validated
// and written exclusively through os.Root to prevent path traversal.
func extractTarGz(srcPath, dst string) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	root, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer root.Close()

	tr := tar.NewReader(gz)
	var totalBytes int64
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}

		rel, ok, err := stripTopDir(hdr.Name)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := root.MkdirAll(rel, 0o750); err != nil {
				return err
			}
		case tar.TypeReg:
			if dir := path.Dir(rel); dir != "." {
				if err := root.MkdirAll(dir, 0o750); err != nil {
					return err
				}
			}
			mode := fs.FileMode(0o640)
			if hdr.Mode&0o111 != 0 {
				mode = 0o750
			}
			out, err := root.OpenFile(rel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			n, copyErr := io.Copy(out, io.LimitReader(tr, maxTarFileSize+1))
			closeErr := out.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			if n > maxTarFileSize {
				return fmt.Errorf("archive entry %q exceeds size limit", hdr.Name)
			}
			totalBytes += n
			if totalBytes > maxTarTotalSize {
				return errors.New("archive exceeds maximum extracted size")
			}
		case tar.TypeXGlobalHeader, tar.TypeXHeader:
			// Ignore PAX extended metadata headers.
		default:
			return fmt.Errorf("unsupported tar entry type %q for %q", hdr.Typeflag, hdr.Name)
		}
	}
}

// stripTopDir removes the first path segment of a tar entry name and rejects
// absolute or escaping paths. It returns ok=false for the top-level directory
// entry itself.
func stripTopDir(raw string) (rel string, ok bool, err error) {
	if strings.HasPrefix(raw, "/") || strings.Contains(raw, "\\") {
		return "", false, fmt.Errorf("unsafe archive path %q", raw)
	}
	trimmed := strings.TrimPrefix(raw, "./")
	for seg := range strings.SplitSeq(trimmed, "/") {
		if seg == ".." {
			return "", false, fmt.Errorf("unsafe archive path %q", raw)
		}
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == "" {
		return "", false, nil
	}
	_, rest, hasSlash := strings.Cut(cleaned, "/")
	if !hasSlash || rest == "" || rest == "." {
		return "", false, nil
	}
	return rest, true, nil
}

// compileModules compiles the named modules and returns them wrapped with their
// matching runtime name. Standard Go modules compile concurrently; TinyGo
// modules are serialized so cold TinyGo cache population never races.
func compileModules(ctx context.Context, tc toolchain, names []string) (map[string]site.WASMModule, error) {
	dir, err := os.MkdirTemp("", "libreutils-wasm-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	type compiled struct {
		mod site.WASMModule
		err error
	}
	results := make([]compiled, len(names))
	var tinyGoMu sync.Mutex
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Go(func() {
			c, err := compilerFor(name)
			if err != nil {
				results[i].err = err
				return
			}
			outPath := filepath.Join(dir, name+".wasm")
			var data []byte
			switch c {
			case compilerGo:
				data, err = compileGoModule(ctx, tc, name, outPath)
			case compilerTinyGo:
				tinyGoMu.Lock()
				data, err = compileTinyGoModule(ctx, tc, name, outPath)
				tinyGoMu.Unlock()
			default:
				err = fmt.Errorf("unsupported compiler %q for %s", c, name)
			}
			results[i] = compiled{
				mod: site.WASMModule{Data: data, Exec: string(c)},
				err: err,
			}
		})
	}
	wg.Wait()

	var errs []error
	for _, r := range results {
		errs = append(errs, r.err)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	modules := make(map[string]site.WASMModule, len(names))
	for i, name := range names {
		modules[name] = results[i].mod
	}
	return modules, nil
}

// compileGoModule compiles one module with standard Go and returns its bytes.
//
// The flags make the result depend on the sources and the Go version only:
// no paths of this machine (-trimpath), no state of the repository
// (-buildvcs=false). Leaving out the symbol table and the debugging
// information (-s -w) makes the module about a third smaller.
func compileGoModule(ctx context.Context, tc toolchain, name, out string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, tc.goCommand, "build",
		"-trimpath", "-buildvcs=false", "-ldflags=-s -w",
		"-o", out, modulePath+"/cmd/wasm/"+name)
	cmd.Dir = tc.source
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("compiling %s with go: %w\n%s", name, err, bytes.TrimSpace(output))
	}
	return os.ReadFile(out)
}

// compileTinyGoModule compiles one module with TinyGo 0.45.0 and returns its
// bytes.
func compileTinyGoModule(ctx context.Context, tc toolchain, name, out string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, tc.tinyGoCommand, "build",
		"-target=wasm", "-no-debug", "-stack-size=256KB",
		"-trimpath", "-buildvcs=false",
		"-o", out, "./cmd/wasm/"+name)
	cmd.Dir = tc.source
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("compiling %s with tinygo: %w\n%s", name, err, bytes.TrimSpace(output))
	}
	return os.ReadFile(out)
}

// readWASMExecs reads the wasm_exec.js script for every compiler actually used
// by modules.
func readWASMExecs(tc toolchain, modules map[string]site.WASMModule) (map[string][]byte, error) {
	used := map[string]bool{}
	for _, mod := range modules {
		used[mod.Exec] = true
	}
	execs := make(map[string][]byte, len(used))
	for _, rt := range slices.Sorted(maps.Keys(used)) {
		var scriptPath string
		switch compiler(rt) {
		case compilerGo:
			scriptPath = tc.goWasmExec
		case compilerTinyGo:
			scriptPath = tc.tinyGoWasmExec
		default:
			return nil, fmt.Errorf("unknown runtime %q", rt)
		}
		data, err := os.ReadFile(scriptPath)
		if err != nil {
			return nil, fmt.Errorf("reading %s wasm_exec.js (%s): %w", rt, scriptPath, err)
		}
		execs[rt] = data
	}
	return execs, nil
}
