package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type wasmTarget struct {
	name string
	pkg  string
}

var wasmTargets = []wasmTarget{
	{name: "metadata-scrubber", pkg: "./cmd/wasm/metadata-scrubber"},
	{name: "archive-manager", pkg: "./cmd/wasm/archive-manager"},
	{name: "crypto-hash", pkg: "./cmd/wasm/crypto-hash"},
}

func main() {
	outDir := flag.String("out", "dist", "output directory")
	serveAddr := flag.String("serve", "", "optional HTTP listen address to serve built dist/ (e.g. :8080)")
	flag.Parse()

	if err := runBuild(*outDir); err != nil {
		fmt.Fprintf(os.Stderr, "build failed: %v\n", err)
		os.Exit(1)
	}

	if *serveAddr != "" {
		fmt.Printf("\nServing %s on http://%s\n", *outDir, *serveAddr)
		mux := http.NewServeMux()
		fileServer := http.FileServer(http.Dir(*outDir))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, ".wasm") {
				w.Header().Set("Content-Type", "application/wasm")
			}
			fileServer.ServeHTTP(w, r)
		})
		if err := http.ListenAndServe(*serveAddr, mux); err != nil {
			fmt.Fprintf(os.Stderr, "server error: %v\n", err)
			os.Exit(1)
		}
	}
}

func runBuild(outDir string) error {
	if err := os.RemoveAll(outDir); err != nil {
		return fmt.Errorf("clean %s: %w", outDir, err)
	}
	if err := os.MkdirAll(filepath.Join(outDir, "wasm"), 0o755); err != nil {
		return err
	}

	// 1. Run static site generator.
	fmt.Println("[build] Generating static HTML and assets via cmd/sitegen...")
	cmd := exec.Command("go", "run", "./cmd/sitegen", "-out", outDir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sitegen failed: %w", err)
	}

	// 2. Copy Go wasm_exec.js runtime glue.
	if err := copyWasmExec(outDir); err != nil {
		return err
	}

	// 3. Compile lazy per-tool Go WASM bundles.
	for _, t := range wasmTargets {
		outWasm := filepath.Join(outDir, "wasm", t.name+".wasm")
		fmt.Printf("[build] Compiling %s -> %s...\n", t.pkg, outWasm)
		bcmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", outWasm, t.pkg)
		bcmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
		bcmd.Stdout = os.Stdout
		bcmd.Stderr = os.Stderr
		if err := bcmd.Run(); err != nil {
			return fmt.Errorf("compile %s: %w", t.name, err)
		}
	}

	// 4. Stamp deterministic build hash (including WASM & wasm_exec.js) into sw.js.
	if err := stampServiceWorkerHash(outDir); err != nil {
		return err
	}

	// 5. Report exact raw and gzipped sizes for every artifact.
	return printSizeReport(outDir)
}

func stampServiceWorkerHash(outDir string) error {
	var paths []string
	err := filepath.WalkDir(outDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(outDir, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if relSlash == "sw.js" {
			return nil
		}
		paths = append(paths, relSlash)
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(paths)

	h := sha256.New()
	for _, rel := range paths {
		data, err := os.ReadFile(filepath.Join(outDir, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		h.Write([]byte(rel))
		h.Write([]byte{0})
		h.Write(data)
	}
	buildHash := hex.EncodeToString(h.Sum(nil))[:12]

	swPath := filepath.Join(outDir, "sw.js")
	swBytes, err := os.ReadFile(swPath)
	if err != nil {
		return err
	}
	lines := strings.Split(string(swBytes), "\n")
	if len(lines) > 0 && strings.HasPrefix(lines[0], "const CACHE_VERSION = ") {
		lines[0] = fmt.Sprintf("const CACHE_VERSION = '%s';", buildHash)
	}
	return os.WriteFile(swPath, []byte(strings.Join(lines, "\n")), 0o644)
}

func copyWasmExec(outDir string) error {
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return fmt.Errorf("go env GOROOT: %w", err)
	}
	goroot := strings.TrimSpace(string(out))

	candidates := []string{
		filepath.Join(goroot, "lib", "wasm", "wasm_exec.js"),
		filepath.Join(goroot, "misc", "wasm", "wasm_exec.js"),
	}
	var src string
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			src = c
			break
		}
	}
	if src == "" {
		return fmt.Errorf("wasm_exec.js not found under GOROOT %q", goroot)
	}

	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	dst := filepath.Join(outDir, "assets", "wasm_exec.js")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

type fileStat struct {
	rel  string
	raw  int
	gzip int
}

func printSizeReport(outDir string) error {
	var stats []fileStat
	err := filepath.WalkDir(outDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		gzSize, err := gzippedLen(data)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(outDir, path)
		if err != nil {
			return err
		}
		stats = append(stats, fileStat{
			rel:  filepath.ToSlash(rel),
			raw:  len(data),
			gzip: gzSize,
		})
		return nil
	})
	if err != nil {
		return err
	}

	sort.Slice(stats, func(i, j int) bool { return stats[i].rel < stats[j].rel })

	fmt.Println("\nBuild Size Report (raw / gzip):")
	fmt.Printf("%-44s %12s %12s\n", "File", "Raw", "Gzip")
	fmt.Println(strings.Repeat("-", 70))

	var totalRaw, totalGzip int
	for _, s := range stats {
		totalRaw += s.raw
		totalGzip += s.gzip
		fmt.Printf("%-44s %12s %12s\n", s.rel, humanBytes(s.raw), humanBytes(s.gzip))
	}
	fmt.Println(strings.Repeat("-", 70))
	fmt.Printf("%-44s %12s %12s\n", "TOTAL", humanBytes(totalRaw), humanBytes(totalGzip))
	return nil
}

func gzippedLen(data []byte) (int, error) {
	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return 0, err
	}
	if _, err := gw.Write(data); err != nil {
		gw.Close()
		return 0, err
	}
	if err := gw.Close(); err != nil {
		return 0, err
	}
	return buf.Len(), nil
}

func humanBytes(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.2f KB", float64(n)/1024.0)
	default:
		return fmt.Sprintf("%.2f MB", float64(n)/(1024.0*1024.0))
	}
}
