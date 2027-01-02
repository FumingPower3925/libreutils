# Contributing to LibreUtils

## What you need

- Go 1.27.5 or newer (used for the site generator, tests and `archive-manager`). TinyGo v0.45.0 compiles `crypto-hash`, `image-compressor` and `metadata-scrubber`; if it is not on `PATH`, `cmd/build` downloads the official release for your platform (`linux` and `darwin`, `amd64` and `arm64`), verifies its SHA-256 digest and caches it under your user cache directory.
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
| `mage serve` | Builds the site and serves `dist/` locally, with the headers, clean addresses and 404 page of the real hosting |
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

## Design guarantees

What the site promises, and how each promise is checked rather than trusted:

- **Everything runs on the user's device.** The only requests are the site's own files and, the first time a tool needs it, its WebAssembly module. After the first visit the site works offline as an installable PWA.
- **A strict content security policy.** `default-src 'none'`, with scripts, styles, workers and connections limited to the site's own origin. There are no inline scripts, no `style=` attributes anywhere in the HTML (CI greps the build for them), no `eval`, no CDN, no web fonts, no analytics, no ads and no accounts. The policy is generated into `dist/_headers`.
- **Reproducible builds.** `go run ./cmd/build` names every script, style sheet and WebAssembly module after a hash of its content. CI builds twice and runs `diff -r`: the two outputs must be byte-identical.
- **No npm, anywhere.** Not at build time and not at run time. Node.js is only used to run tests.
- **No cookies.** Three things are stored in `localStorage`: the light or dark theme choice, whether the list of tools is collapsed (`libreutils-sidebar`), and the slugs of the last six tools opened (`libreutils-recent`), which the home page and the `Ctrl+K` search offer again and the home page can clear. A file dropped on the drop bar waits in a one-record IndexedDB store (`lu-drop-handoff`) only until the next page has picked it up, and the store is deleted with it. Neither leaves the device.

## Architecture

The site is generated, not served by an application. `cmd/build` renders every page with [gomponents](https://www.gomponents.com/) at build time, compiles the WebAssembly modules, and writes the result to `dist/`. In the browser each tool is one ES module, and the heavy lifting happens in a worker that loads its module on first use. Tools whose engine is only JavaScript or Web Crypto download no WebAssembly.

```mermaid
flowchart LR
    subgraph BUILD["Build: go run ./cmd/build"]
        direction TB
        REG["internal/registry<br/>one Tool value per tool"] --> SITE["gomponents<br/>static pages"]
        TG["TinyGo v0.45.0<br/>crypto-hash · image-compressor · metadata-scrubber"]
        GO["Go 1.27.5<br/>archive-manager"]
    end
    SITE --> MPA["Static MPA<br/>dist/ + _headers (CSP)"]
    TG --> MPA
    GO --> MPA
    subgraph RUN["Runtime: your browser"]
        direction TB
        ESM["Content-hashed<br/>ES module per tool"] --> WRK["wasm-worker.js<br/>Web Worker"]
        WRK --> W1["crypto-hash.wasm<br/>image-compressor.wasm<br/>metadata-scrubber.wasm"]
        WRK --> W2["archive-manager.wasm"]
    end
    MPA --> ESM
    MPA -. "service worker caches<br/>the whole site" .-> OFF["Offline PWA"]
```

### Dependency isolation

Each compile target may import only what the tool needs. CI enforces these allowlists with `go list -deps` on every pull request, and `cmd/build` fails if a module exceeds its size budget. Sizes below are from `mage build` at the time of writing.

| Target | Compiler | Third-party modules allowed (checked in CI) | Raw / gzip | Budget raw / gzip |
|--------|----------|---------------------------------------------|-----------:|------------------:|
| `metadata-scrubber.wasm` | TinyGo 0.45.0 | none: standard library only | 843.2 KiB / 314.0 KiB | 1 MiB / 400 KiB |
| `crypto-hash.wasm` | TinyGo 0.45.0 | `golang.org/x/crypto`, `lukechampine.com/blake3`, `github.com/cespare/xxhash/v2` (and their `x/sys` and `cpuid` support) | 662.9 KiB / 254.4 KiB | 1 MiB / 400 KiB |
| `image-compressor.wasm` | TinyGo 0.45.0 | `golang.org/x/image` only | 761.6 KiB / 279.1 KiB | 1 MiB / 400 KiB |
| `archive-manager.wasm` | Go 1.27.5 | 16 audited pure-Go codec modules (`ulikunitz/xz`, `klauspost/compress`, `yeka/zip`, `bodgit/sevenzip`, `rardecode`, `pierrec/lz4`, `brotli`, `dsnet/compress` and their support modules), exact list in [`ci.yml`](.github/workflows/ci.yml) | 11.47 MiB / 3.12 MiB | 14 MiB / 4 MiB |
| Site build, pages, registry and every other engine | Go 1.27.5 | `maragu.dev/gomponents` only | n/a | n/a |

TinyGo keeps the three small modules under 400 KiB compressed. The Archive Manager stays on standard Go and accepts a larger one-time download. Each compiler has its own content-hashed `wasm_exec.js` runtime. The engines in `pkg/tools/` are plain Go with no `syscall/js`, so the same code runs in unit tests, under fuzzing, and as WebAssembly.

### Repository layout

```text
libreutils/
├── cmd/
│   ├── build/                 # The build: compiles modules, generates and writes the site
│   └── wasm/                  # One small main package per WebAssembly module
│       ├── archive-manager/
│       ├── crypto-hash/
│       ├── image-compressor/
│       └── metadata-scrubber/
├── internal/
│   ├── registry/              # What a tool is, and the rules every tool must meet
│   ├── site/                  # Site generator, shared scripts and styles, service worker
│   ├── tools/<slug>/          # One package per tool: catalog entry, page and script
│   ├── ui/                    # HTML components the tool pages share
│   ├── wasmrt/                # Runtime shared by the WebAssembly modules
│   ├── devserver/             # Local server that behaves like the hosting
│   └── jstest/                # Runs browser scripts under Node.js for Go tests
├── pkg/tools/                 # The engines: plain Go, no syscall/js
│   ├── archive/  asciiart/  aspectratio/  audioconv/  bindec/
│   ├── caseconv/  certtool/  checksum/  chmodtool/  codefmt/
│   ├── colortool/  configfmt/  crontool/  csseffects/  cssunit/
│   ├── csvjson/  datasize/  diffcheck/  docconv/  encodingconv/
│   ├── envcmp/  envelope/  favicon/  globtool/  htmljsx/
│   ├── httpheaders/  imagecompress/  imgconv/  jsonfmt/  jsontree/
│   ├── jsontypes/  jwttool/  linetool/  loremgen/  mdtable/
│   ├── metadatascrubber/  mockdata/  netcalc/  numbase/  ogmeta/
│   ├── ooxml/  passhash/  password/  pdfconv/  pdftool/
│   ├── qrcode/  regextool/  sheetconv/  sqlfmt/  sshkey/
│   ├── svgopt/  textencode/  timestamp/  totptool/  unicodeinfo/
│   └── urltool/  uuidulid/  videoconv/  wordcount/
├── e2e/                       # End-to-end tests in headless Chromium, standard library only
├── magefiles/                 # Build, test, lint and check targets (own go.mod)
└── docs/assets/               # README images and demo GIFs; not part of the site build
```

## Self-hosting

The output is a directory of static files, so any static host works: Cloudflare Pages, Nginx or Caddy. A host needs to serve `dist/` with directory indexes, `application/wasm` for `.wasm` files, `404.html` for unknown paths, and the headers in `dist/_headers`. The content security policy in that file is what enforces the guarantees above, so translate it faithfully if your host does not read the Cloudflare Pages format. Serve over HTTPS (or `localhost`) so the service worker can install.

On Cloudflare Pages:

| Setting | Value |
|---------|-------|
| Build command | `go run ./cmd/build -out dist` |
| Build output directory | `dist` |
| Environment variable | `GO_VERSION=1.27.5` |

For another domain, add `-site-url https://your.domain` to the build command so canonical links and the sitemap are right. `cmd/build` also takes `-serve addr`, `-no-build`, `-force` and `-ensure-tinygo`; run `go run ./cmd/build -h` for the full list.

## Rules of the house

- **Engines are plain Go.** What a tool does belongs in `pkg/tools/<name>/`, on the standard library only, with no `syscall/js`. That keeps it testable, fuzzable and usable outside a browser.
- **Few dependencies.** `go.mod` requires `maragu.dev/gomponents` for the pages, audited pure-Go codecs for the archive engine, and `golang.org/x/crypto`, `lukechampine.com/blake3` and `github.com/cespare/xxhash/v2` for the checksum engine. Only `pkg/tools/checksum` may import the last three (`cmd/build` has a test for it), so that no other WebAssembly module grows by them; a new algorithm that the standard library lacks goes there too, with its license added to `internal/site/licenses/` and the legal page. No npm packages and no files from other origins, at build time or at run time.
- **The engine declaration is a promise.** A tool's `Engine` says what does the work. A tool that says JavaScript, Web Crypto or Browser Canvas loads no WebAssembly; the registry tests enforce it.
- **WebAssembly only where it earns its size.** `crypto-hash`, `image-compressor` and `metadata-scrubber` are compiled with TinyGo v0.45.0 (budget: 1 MiB raw, 400 KiB compressed), while `archive-manager` stays on standard Go 1.27.5 (budget: 14 MiB raw, 4 MiB compressed). Use WebAssembly for work the browser cannot do itself, call it through `lu.callWasm` so that it runs in a worker, and keep packages such as `encoding/json`, `regexp` and `net/http` out of it: `cmd/build` has a test that names the import that brought one in, and the build fails if a module exceeds its compiler's budget.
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
3. Add the tool to `All` in `internal/tools/all.go`. The list is in the order of the catalog, from the tools everyone uses every day to the most specialized, so put it where it belongs in that order, and add the same row to the table in `README.md`.
4. If the tool needs Go in the browser, add `cmd/wasm/<module>/main.go`, which maps action names to handlers with `internal/wasmrt`, assign its compiler in `cmd/build/wasm.go`, and list the module and the actions the script calls in the tool's `Modules`. An existing module can take a new action instead.
5. Add tests next to the tool that hold `tool.js` to the Go engine (see `internal/jstest`), and a scenario in `e2e/` that uses the tool the way a person would.

The pages, the catalog, the sitemap, the service worker and the build pick the tool up from the list. `go test ./...` checks that the entry is complete: unique slug, valid category, a page, a script, and for every WebAssembly action a handler that exists.

## Pull requests

- Run `mage check` (or `go tool -modfile=magefiles/go.mod mage check`) and `mage lint` first.
- Commit messages follow the form `type: summary`, such as `fix: reject truncated PNG chunks`.
- Changes to what a tool writes, such as the `LUE1` format, need a test that reads files written by the released version.

## License

AGPL-3.0. Contributions are accepted under the same license.
