# Contributing to LibreUtils

## What you need

- Go 1.27.5 or newer (used for the site generator, tests and `archive-manager`). TinyGo v0.45.0 compiles `crypto-hash` and `metadata-scrubber`; if it is not on `PATH`, `cmd/build` downloads and SHA-256-verifies the official release archive automatically into your user cache directory.
- Node.js, to run the tests of the browser scripts and the WebAssembly builds of the Go tests. Nothing is installed from npm. Without Node.js those tests are skipped.
- Chromium or Chrome, for the end-to-end tests. They find it through `CHROME_BIN` or on the `PATH`, and are skipped without it.

## Getting started

Tasks live in `magefiles/`. Run them with `mage <target>`, or without installing Mage globally via `go tool -modfile=magefiles/go.mod mage <target>`:

```bash
git clone https://github.com/FumingPower3925/libreutils.git
cd libreutils
mage serve   # builds the site and serves it at http://127.0.0.1:8080
mage check   # formatting, fix, vet, unit tests, WebAssembly tests, TinyGo tests and module checks
```

Zero-install form:

```bash
go tool -modfile=magefiles/go.mod mage -l
go tool -modfile=magefiles/go.mod mage check
```

The individual targets:

| Command | What it runs |
|---------|--------------|
| `mage build` | Builds the WebAssembly modules and writes the static site to `dist/` (default target) |
| `mage test` | `go test -race -count=1 -shuffle=on ./...` |
| `mage testWasm` | The engines and the WebAssembly modules, compiled to WebAssembly and run by Node.js |
| `mage testTinyGo` | `internal/wasmrt` tests compiled with TinyGo v0.45.0 (`-target=wasm`) |
| `mage e2e` | Builds `dist/` and tests it in a headless browser: every page, every tool, offline use and updates |
| `mage vet` | `go vet` for the host, WebAssembly, end-to-end tests and `magefiles/` |
| `mage fix` | `go fix -diff`, which fails where the code could use a newer Go idiom |
| `mage fmt` | Checks that every Go file is formatted with `gofmt` |
| `mage lint` | `golangci-lint` across host, WebAssembly, end-to-end tests and `magefiles/` |
| `mage fuzz` | Each fuzz target for 15 seconds (`FUZZTIME=1m mage fuzz` for longer) |
| `mage clean` | Removes `dist/` |

## Rules of the house

- **Engines are plain Go.** What a tool does belongs in `pkg/tools/<name>/`, on the standard library only, with no `syscall/js`. That keeps it testable, fuzzable and usable outside a browser.
- **Few dependencies.** `go.mod` requires `maragu.dev/gomponents` for the pages, audited pure-Go codecs for the archive engine, and `golang.org/x/crypto`, `lukechampine.com/blake3` and `github.com/cespare/xxhash/v2` for the checksum engine. Only `pkg/tools/checksum` may import the last three (`cmd/build` has a test for it), so that no other WebAssembly module grows by them; a new algorithm that the standard library lacks goes there too, with its license added to `internal/site/licenses/` and the legal page. No npm packages and no files from other origins, at build time or at run time.
- **The engine declaration is a promise.** A tool's `Engine` says what does the work. A tool that says JavaScript, Web Crypto or Browser Canvas loads no WebAssembly; the registry tests enforce it.
- **WebAssembly only where it earns its size.** `crypto-hash` and `metadata-scrubber` are compiled with TinyGo v0.45.0 (budget: 1 MiB raw, 400 KiB compressed), while `archive-manager` stays on standard Go 1.27.5 (budget: 5 MiB raw, 1.5 MiB compressed). Use WebAssembly for work the browser cannot do itself, call it through `lu.callWasm` so that it runs in a worker, and keep packages such as `encoding/json`, `regexp` and `net/http` out of it: `cmd/build` has a test that names the import that brought one in, and the build fails if a module exceeds its compiler's budget.
- **Nothing inline.** The content security policy allows no inline script, no inline style and no `eval`. Styles go in `internal/site/assets/styles.css`, behaviour in a script.
- **Never trust a file.** Every parser checks sizes before it allocates and has limits for what it will unpack. New parsers come with a fuzz target.
- **Say what happened.** A tool that could not do all it promises says so, in the status line of its page, instead of reporting success.
- **Accessible pages.** Semantic HTML, labels on every control, status messages in live regions, everything usable from the keyboard, light and dark themes, and no horizontal scrolling on a 320 pixel screen.
- **No emojis** in code or in the interface.

## Adding a tool

1. Write the engine and its tests in `pkg/tools/<name>/`.
2. Create `internal/tools/<slug>/` with three files:
   - `tool.go`: the catalog entry, a `registry.Tool` value with the slug, name, description (50 to 160 characters), category, engine and keywords.
   - `page.go`: the workspace of the tool, built from the components in `internal/ui`.
   - `tool.js`: an ES module that exports `init(lu)`. `lu` offers the shared helpers of `internal/site/assets/core.js`: status messages, dropzones, tabs, downloads and `callWasm`.
3. Add the tool to `All` in `internal/tools/all.go`.
4. If the tool needs Go in the browser, add `cmd/wasm/<module>/main.go`, which maps action names to handlers with `internal/wasmrt`, assign its compiler in `cmd/build/wasm.go`, and list the module and the actions the script calls in the tool's `Modules`. An existing module can take a new action instead.
5. Add tests next to the tool that hold `tool.js` to the Go engine (see `internal/jstest`), and a scenario in `e2e/` that uses the tool the way a person would.

The pages, the catalog, the sitemap, the service worker and the build pick the tool up from the list. `go test ./...` checks that the entry is complete: unique slug, valid category, a page, a script, and for every WebAssembly action a handler that exists.

## Pull requests

- Run `mage check` (or `go tool -modfile=magefiles/go.mod mage check`) and `mage lint` first.
- Commit messages follow the form `type: summary`, such as `fix: reject truncated PNG chunks`.
- Changes to what a tool writes, such as the `LUE1` format, need a test that reads files written by the released version.

## License

AGPL-3.0. Contributions are accepted under the same license.
