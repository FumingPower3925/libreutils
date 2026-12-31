# Contributing to LibreUtils

## Prerequisites

- Go 1.27 or newer

## Quick Start

```bash
git clone https://github.com/FumingPower3925/libreutils.git
cd libreutils
make test
make vet
make serve
```

## Architecture Guidelines

- **Pure Go Engines First**: Put all reusable tool logic in `pkg/tools/<tool>/` using the Go standard library only, with zero `syscall/js` imports so the same packages can power CLI and desktop frontends.
- **Minimal Dependencies**: Keep `go.mod` limited to `maragu.dev/gomponents` plus Go stdlib. Do not introduce npm packages or external CDN runtime dependencies.
- **Lazy WASM Workers**: Only compile WASM modules for heavy binary processing, and always invoke them via `/assets/wasm-worker.js` so the main UI thread never stalls.
- **Accessible Static HTML**: Render semantic HTML5 pages with `gomponents`, proper ARIA labels/landmarks, keyboard-accessible dropzones, and dark/light theme support.
- **Clean Code**: Keep tests fast and deterministic (`go test -race -count=1 ./...`), avoid emojis in code/UI, and run `go vet ./...` plus `GOOS=js GOARCH=wasm go vet ./cmd/wasm/...` before opening a pull request.

## Adding a New Tool

1. Implement the pure-Go engine and unit tests in `pkg/tools/<name>/`.
2. If the tool needs heavy binary parsing in the browser, add a lazy WASM entrypoint under `cmd/wasm/<name>/main.go` and register it in `cmd/build/main.go`.
3. Register the tool in `cmd/sitegen/catalog.go`, add its gomponents workspace in `cmd/sitegen/pages.go`, and wire client interactivity in `cmd/sitegen/assets/app.js`.
4. Add unit tests for the new engine and verify `cmd/sitegen` HTML/accessibility tests pass.

## License

AGPL-3.0 — all contributions must remain compatible with AGPL-3.0.
