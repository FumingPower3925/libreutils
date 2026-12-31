package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

// modulePath is the import path of this module. The WebAssembly modules are
// the commands below cmd/wasm.
const modulePath = "github.com/FumingPower3925/libreutils"

// toolchain is the Go distribution that compiles the modules.
type toolchain struct {
	command  string // the go command
	version  string // for example "go1.27.5"
	source   string // the directory that holds go.mod
	wasmExec string // the script that starts a module in a browser
}

// findToolchain asks the go command where things are. The script that starts
// a module must come from the same distribution that compiles it, so it is
// looked up through the same command.
func findToolchain(ctx context.Context) (toolchain, error) {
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
		command:  command,
		version:  env.GOVERSION,
		source:   filepath.Dir(env.GOMOD),
		wasmExec: filepath.Join(env.GOROOT, "lib", "wasm", "wasm_exec.js"),
	}, nil
}

// compileModules compiles the named modules, all at once, and returns their
// bytes by name.
func compileModules(ctx context.Context, tc toolchain, names []string) (map[string][]byte, error) {
	dir, err := os.MkdirTemp("", "libreutils-wasm-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	binaries := make([][]byte, len(names))
	errs := make([]error, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Go(func() {
			binaries[i], errs[i] = compileModule(ctx, tc, name, filepath.Join(dir, name+".wasm"))
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	modules := make(map[string][]byte, len(names))
	for i, name := range names {
		modules[name] = binaries[i]
	}
	return modules, nil
}

// compileModule compiles one module to the file out and returns its bytes.
//
// The flags make the result depend on the sources and the Go version only:
// no paths of this machine (-trimpath), no state of the repository
// (-buildvcs=false). Leaving out the symbol table and the debugging
// information (-s -w) makes the module about a third smaller.
func compileModule(ctx context.Context, tc toolchain, name, out string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, tc.command, "build",
		"-trimpath", "-buildvcs=false", "-ldflags=-s -w",
		"-o", out, modulePath+"/cmd/wasm/"+name)
	cmd.Dir = tc.source
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("compiling %s: %w\n%s", name, err, bytes.TrimSpace(output))
	}
	return os.ReadFile(out)
}
