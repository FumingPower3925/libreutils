// Command build makes the LibreUtils web site.
//
// It compiles the WebAssembly modules the tools use, generates every page and
// asset in memory (see internal/site) and writes the result to a directory
// that can be published as it is:
//
//	go run ./cmd/build -out dist
//	go run ./cmd/build -out dist -serve 127.0.0.1:8080
//
// The output directory is replaced as a whole, and only once the build has
// succeeded: the new site is written next to it and then moved into place, so
// a failed build leaves the previous site as it was. Because replacing means
// deleting, the build is careful about what it replaces; see checkOutput.
//
// The same sources and the same Go version always give the same bytes.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/FumingPower3925/libreutils/internal/devserver"
	"github.com/FumingPower3925/libreutils/internal/registry"
	"github.com/FumingPower3925/libreutils/internal/site"
	"github.com/FumingPower3925/libreutils/internal/tools"
)

// options is what the command line asks for.
type options struct {
	out          string
	serve        string
	noBuild      bool
	siteURL      string
	force        bool
	ensureTinyGo bool
}

// check reports what is wrong with the command line, if anything.
func (o options) check(rest []string) error {
	switch {
	case len(rest) > 0:
		return fmt.Errorf("unexpected argument %q", rest[0])
	case o.ensureTinyGo && (o.serve != "" || o.noBuild):
		return errors.New("-ensure-tinygo cannot be combined with -serve or -no-build")
	case !o.ensureTinyGo && o.out == "":
		return errors.New("-out must name a directory")
	case o.noBuild && o.serve == "":
		return errors.New("-no-build leaves nothing to do without -serve")
	}
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run is the whole command. It returns the exit status: 0 when everything
// worked, 1 when the build or the server failed, 2 when the command line was
// wrong.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var opts options
	flags := flag.NewFlagSet("build", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, "Usage: go run ./cmd/build [flags]\n\nBuilds the LibreUtils web site.\n\n")
		flags.PrintDefaults()
	}
	flags.StringVar(&opts.out, "out", "dist", "`directory` the site is written to; it is replaced as a whole")
	flags.StringVar(&opts.serve, "serve", "", "after building, serve the site at this `address`, for example 127.0.0.1:8080")
	flags.BoolVar(&opts.noBuild, "no-build", false, "with -serve: serve the directory as it is, without building")
	flags.StringVar(&opts.siteURL, "site-url", site.DefaultURL, "public `URL` of the site, for canonical links and the sitemap")
	flags.BoolVar(&opts.force, "force", false, "replace the output directory even if this tool did not make it")
	flags.BoolVar(&opts.ensureTinyGo, "ensure-tinygo", false, "ensure TinyGo "+tinyGoVersion+" is available, print its binary path, and exit")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if err := opts.check(flags.Args()); err != nil {
		fmt.Fprintf(stderr, "build: %v\n", err)
		flags.Usage()
		return 2
	}

	if opts.ensureTinyGo {
		bin, _, err := findOrDownloadTinyGo(ctx, stderr)
		if err != nil {
			if ctx.Err() != nil {
				err = errors.New("interrupted")
			}
			fmt.Fprintf(stderr, "build: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, bin)
		return 0
	}

	if !opts.noBuild {
		if err := build(ctx, opts, stdout); err != nil {
			if ctx.Err() != nil {
				err = errors.New("interrupted")
			}
			fmt.Fprintf(stderr, "build: %v\n", err)
			return 1
		}
	}
	if opts.serve != "" {
		if err := serve(ctx, opts.out, opts.serve, stdout); err != nil {
			fmt.Fprintf(stderr, "build: %v\n", err)
			return 1
		}
	}
	return 0
}

// build makes the site and puts it in the output directory.
func build(ctx context.Context, opts options, stdout io.Writer) error {
	// Find out now whether the directory may be replaced, not after a minute
	// of compiling.
	target, err := checkOutput(opts.out, opts.force)
	if err != nil {
		return err
	}
	modules := registry.Modules(tools.All)
	tc, err := findToolchain(ctx, modules, stdout)
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "Compiling %d WebAssembly modules (%s)\n", len(modules), describeCompilers(tc, modules))
	wasm, err := compileModules(ctx, tc, modules)
	if err != nil {
		return err
	}
	wasmExec, err := readWASMExecs(tc, wasm)
	if err != nil {
		return err
	}

	files, err := site.Generate(site.Options{
		SiteURL:  opts.siteURL,
		Tools:    tools.All,
		WASM:     wasm,
		WASMExec: wasmExec,
	})
	if err != nil {
		return err
	}
	sizes := measure(files)
	// A module that is too large must not replace a site that works.
	budgets, err := moduleBudgets(modules)
	if err != nil {
		return err
	}
	if err := checkBudgets(files, sizes, budgets); err != nil {
		return err
	}
	if err := replaceOutput(opts.out, opts.force, files); err != nil {
		return err
	}
	printReport(stdout, files, sizes)
	fmt.Fprintf(stdout, "\nThe site is in %s\n", target)
	return nil
}

func describeCompilers(tc toolchain, modules []string) string {
	var goMods, tinyGoMods []string
	for _, name := range modules {
		c, _ := compilerFor(name)
		switch c {
		case compilerGo:
			goMods = append(goMods, name)
		case compilerTinyGo:
			tinyGoMods = append(tinyGoMods, name)
		}
	}
	var parts []string
	if len(goMods) > 0 {
		parts = append(parts, fmt.Sprintf("%s: %s", tc.goVersion, strings.Join(goMods, ", ")))
	}
	if len(tinyGoMods) > 0 {
		parts = append(parts, fmt.Sprintf("tinygo %s: %s", tc.tinyGoVersion, strings.Join(tinyGoMods, ", ")))
	}
	return strings.Join(parts, "; ")
}

// serve publishes a directory on this machine until the context ends.
func serve(ctx context.Context, dir, addr string, stdout io.Writer) error {
	handler, err := devserver.New(dir)
	if err != nil {
		return err
	}
	defer handler.Close()
	listener, err := devserver.Listen(addr)
	if err != nil {
		return err
	}
	server := devserver.NewServer(handler)

	fmt.Fprintf(stdout, "Serving %s at http://%s/ until interrupted\n", dir, listener.Addr())
	if !devserver.IsLoopback(listener) {
		fmt.Fprintln(stdout, "Warning: this address can be reached from other machines.")
	}

	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	// Let the requests in progress finish, but not for long.
	grace, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(grace); err != nil {
		server.Close()
	}
	if err := <-done; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
