// Command libreutils-mcp runs the pure-Go, zero-dependency LibreUtils Model
// Context Protocol (MCP) server over newline-delimited JSON-RPC 2.0 stdio.
//
// By default it exposes all 57 LibreUtils tools directly (--mode=full) with
// file I/O strictly confined to --root via os.OpenRoot. Use --categories to
// expose a subset or --mode=compact (with optional --pin) for minimal context
// footprint.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/FumingPower3925/libreutils/internal/mcp"
	"github.com/FumingPower3925/libreutils/internal/mcptools"
	"github.com/FumingPower3925/libreutils/internal/registry"
)

func main() {
	os.Exit(mainCode())
}

func mainCode() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("libreutils-mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		mode        string
		categories  string
		pin         string
		rootDir     string
		maxInputMB  int
		inlineMaxKB int
		timeout     time.Duration
		showVersion bool
	)

	fs.StringVar(&mode, "mode", mcptools.ModeFull, "tool exposure mode: full (all 57 tools) or compact (list_tools, describe_tool, run_tool)")
	fs.StringVar(&categories, "categories", "", "comma-separated registry categories to expose (text,file,image,encryption,privacy,compression)")
	fs.StringVar(&pin, "pin", "", "comma-separated tool slugs to expose directly alongside compact meta-tools")
	fs.StringVar(&rootDir, "root", "", "sandbox root directory for file I/O (defaults to current working directory)")
	fs.IntVar(&maxInputMB, "max-input-mb", mcp.DefaultMaxInputMB, "maximum input file size in MiB")
	fs.IntVar(&inlineMaxKB, "inline-max-kb", mcp.DefaultInlineMaxKB, "maximum inline base64 payload size in KiB")
	fs.DurationVar(&timeout, "timeout", mcp.DefaultTimeout, "per-tool execution timeout")
	fs.BoolVar(&showVersion, "version", false, "print server version and exit")

	fs.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: libreutils-mcp [flags]")
		_, _ = fmt.Fprintln(stderr, "")
		_, _ = fmt.Fprintln(stderr, "Pure-Go offline MCP stdio server exposing all 57 LibreUtils tools.")
		_, _ = fmt.Fprintln(stderr, "")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "libreutils-mcp: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if showVersion {
		_, _ = fmt.Fprintf(stdout, "libreutils-mcp %s\n", mcp.BuildVersion())
		return 0
	}
	if maxInputMB <= 0 {
		_, _ = fmt.Fprintln(stderr, "libreutils-mcp: --max-input-mb must be positive")
		return 2
	}
	if inlineMaxKB <= 0 {
		_, _ = fmt.Fprintln(stderr, "libreutils-mcp: --inline-max-kb must be positive")
		return 2
	}
	if timeout <= 0 {
		_, _ = fmt.Fprintln(stderr, "libreutils-mcp: --timeout must be positive")
		return 2
	}

	cats, err := parseCategories(categories)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "libreutils-mcp: %v\n", err)
		return 2
	}
	pins := splitCSV(pin)

	sb, err := mcp.OpenSandbox(rootDir, maxInputMB, inlineMaxKB)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "libreutils-mcp: %v\n", err)
		return 1
	}
	defer func() { _ = sb.Close() }()

	cfg := mcptools.Config{
		Mode:       mode,
		Categories: cats,
		Pin:        pins,
	}
	registered, err := mcptools.BuildTools(sb, cfg)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "libreutils-mcp: %v\n", err)
		return 2
	}

	srv := mcp.NewServer(mcp.ServerOptions{
		Name:         "libreutils-mcp",
		Version:      mcp.BuildVersion(),
		Instructions: mcptools.BuildInstructions(cfg),
		Timeout:      timeout,
		Logger:       stderr,
	}, registered)

	if err := srv.Serve(ctx, stdin, stdout); err != nil && ctx.Err() == nil {
		_, _ = fmt.Fprintf(stderr, "libreutils-mcp: %v\n", err)
		return 1
	}
	return 0
}

func parseCategories(raw string) ([]registry.Category, error) {
	parts := splitCSV(raw)
	if len(parts) == 0 {
		return nil, nil
	}
	out := make([]registry.Category, 0, len(parts))
	for _, p := range parts {
		c := registry.Category(strings.ToLower(p))
		if !c.Valid() {
			return nil, fmt.Errorf("unknown category %q (valid: text, encryption, file, privacy, image, compression)", p)
		}
		out = append(out, c)
	}
	return out, nil
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	rawParts := strings.Split(raw, ",")
	out := make([]string, 0, len(rawParts))
	for _, p := range rawParts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
