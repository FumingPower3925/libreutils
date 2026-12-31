<div align="center">

<img src="docs/assets/logo.svg" alt="LibreUtils logo" width="52">

# LibreUtils

**Privacy-first, client-side utility suite — built with pure Go, static HTML, and lazy WebAssembly Web Workers.**

[![CI](https://img.shields.io/github/actions/workflow/status/FumingPower3925/libreutils/ci.yml?branch=main&label=CI&logo=githubactions&logoColor=white)](https://github.com/FumingPower3925/libreutils/actions/workflows/ci.yml)
[![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![TinyGo 0.45](https://img.shields.io/badge/TinyGo-0.45-2f6f4f)](https://tinygo.org/)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue)](LICENSE)
[![Live App: libreutils.org](https://img.shields.io/badge/Live_App-libreutils.org-c84326)](https://libreutils.org)

[Live Suite](https://libreutils.org) · [Tools](#tools) · [Architecture](#architecture) · [Privacy & Isolation](#privacy-and-isolation) · [Quick Start](#quick-start) · [Adding a Tool](#adding-a-tool) · [Roadmap](#roadmap) · [License](#license)

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/home-dark.png">
  <img src="docs/assets/home-light.png" alt="The LibreUtils catalog: nine numbered tools, a search bar and a category filter" width="100%">
</picture>

</div>

LibreUtils is a set of small, exact tools for files, text and secrets: scrub a photo before you share it, verify a download, pack an archive, make a passphrase. Every tool does its work inside the browser tab. There is no upload, no account and no tracking, and the whole site is a directory of static files that Go generates and anyone can host.

<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/workbench-dark.png">
  <img src="docs/assets/workbench-light.png" alt="The Archive Manager workbench with a ZIP archive open: sizes, packed sizes and Preview and Download actions for each entry" width="100%">
</picture>

<sub>The Archive Manager with a ZIP open. The archive is read in the page by a WebAssembly worker and is never sent anywhere.</sub>

</div>

## Privacy and isolation

Why LibreUtils exists, in claims you can check yourself rather than take on trust:

- **Everything runs on your device.** Open your browser's DevTools, switch to the Network tab and use any tool: nothing you enter is uploaded. The only requests are the site's own files and, the first time a tool needs it, its WebAssembly module. After the first visit the site works offline as an installable PWA.
- **A strict content security policy.** `default-src 'none'`, with scripts, styles, workers and connections limited to the site's own origin. There are no inline scripts, no `style=` attributes anywhere in the HTML (CI greps the build for them), no `eval`, no CDN, no web fonts, no analytics, no ads and no accounts. The policy is generated into `dist/_headers`.
- **Reproducible builds.** `go run ./cmd/build` names every script, style sheet and WebAssembly module after a hash of its content. CI builds twice and runs `diff -r`: the two outputs must be byte-identical.
- **Isolated dependencies, per compile target.** A WebAssembly module only ships the code its tool needs. CI runs `go list -deps` for every target and fails the build if a module outside that target's allowlist is compiled in (see [Dependency isolation](#dependency-isolation)).
- **No npm, anywhere.** Not at build time and not at run time. Node.js is only used to run tests.
- **No cookies.** The one thing stored is your light or dark theme choice, in `localStorage`.

## Tools

Fourteen tools at [libreutils.org](https://libreutils.org). The runtime column says what does the work; every tool runs on the user's device.

| Tool | What it does | Runtime |
|------|--------------|---------|
| [**Archive Manager**](https://libreutils.org/tools/archive-manager/) | Opens 15 formats (ZIP, 7z, RAR, TAR, TAR.GZ/ZST/XZ/BZ2/LZ4, GZ, ZST, XZ, BZ2, LZ4, BR) and creates 10 (ZIP, TAR, TAR.GZ/ZST/XZ/BZ2, GZ, ZST, XZ, BZ2) at configurable compression levels. Searches and previews entries in a modal, unlocks password-protected ZIP (AES-256 and ZipCrypto), 7z and RAR, and packs ZIP with optional AES-256 encryption. Streams with `File.slice()`, so there is no fixed size or file-count cap, and refuses entries that would escape the archive. | Go WASM |
| [**Checksum Generator**](https://libreutils.org/tools/checksum-generator/) | 25 algorithms in one pass over text or files of any size, read in 1 MiB pieces: BLAKE3, BLAKE2b/2s, SHA-2, SHA-3, MD5, SHA-1, RIPEMD-160, CRC32, CRC64, Adler-32, FNV-1a and xxHash64. Paste a checksum (bare, `sha256sum` or BSD style) and the algorithm is found from its length and verified. | TinyGo WASM |
| [**Diff Checker**](https://libreutils.org/tools/diff-checker/) | Compares two texts or files side by side or unified, using a Myers line diff with word and character highlights inside changed lines. Whitespace and case toggles, collapsible unchanged context, and export as a standard unified `.patch`. | JavaScript |
| [**Encryption / Decryption**](https://libreutils.org/tools/encryption-decryption/) | Five AEAD ciphers (AES-256/192/128-GCM, ChaCha20-Poly1305, XChaCha20-Poly1305), keyed by password through Argon2id, scrypt or PBKDF2, by a raw key, or by a keyfile. Optional AAD, the authenticated `LUE2` envelope, ASCII Armor, Base64, Base64URL, Hex and `Raw + IV` output. Decryption detects `LUE2`, `LUE1` and legacy v1 files. | Web Crypto + TinyGo WASM |
| [**Image Compressor**](https://libreutils.org/tools/image-compressor/) | Compresses, resizes and converts JPEG, PNG, WebP, animated and static GIF, AVIF, BMP, TIFF, ICO and SVG. Lossy palette-quantized or lossless PNG, a before and after preview, batch processing and a single ZIP download. | Browser Canvas + TinyGo WASM |
| [**JSON Formatter, Validator and Path Query**](https://libreutils.org/tools/json-formatter/) | Formats (2 or 4 spaces, tab), minifies and validates JSON, reporting the exact line and column of a syntax error with a caret under it. Sorts keys, browses the document as a collapsible tree with a one-click path copy, and runs JSONPath queries (`..` descent, slices, `[?(@.price < 10)]` filters). Numbers, string escapes and key order are kept exactly as written. A browser script, held to the pure-Go reference engine `pkg/tools/jsonfmt` by tests. | JavaScript |
| [**JWT Inspector & Signer**](https://libreutils.org/tools/jwt-inspector/) | Decodes a JWT into colour-coded header, payload and signature, and explains the registered claims (`iss`, `sub`, `aud`, `exp`, `nbf`, `iat`, `jti`) in local time and UTC with a live valid or expired status. Verifies HS256/384/512, RS256/384/512, PS256/384/512, ES256/384/512 and EdDSA signatures against a secret, a PEM public key or a JWK, and never accepts `alg: none`. Signs new tokens with a random secret or a generated test key pair. | Web Crypto |
| [**Metadata Scrubber**](https://libreutils.org/tools/metadata-scrubber/) | Inspects and removes location, camera, author and date metadata from 25 photo, video, audio, PDF, Office and OpenDocument formats, with an inspector for every removed value. Files are rewritten without re-encoding, and large media streams in chunks. | TinyGo WASM |
| [**Password Generator**](https://libreutils.org/tools/password-generator/) | Random passwords and passphrases from the 7,776-word EFF Large Wordlist, drawn with the browser's CSPRNG, with the exact entropy of what was generated. | Web Crypto |
| [**Regex Tester and Explainer**](https://libreutils.org/tools/regex-tester/) | Live regular expression testing with alternating match and capture group highlights, flag toggles (`g`, `i`, `m`, `s`, `u`), replacement previews (`$1`, `$<name>`, `$&`), and a plain-English AST explainer held to `pkg/tools/regextool` by tests. | JavaScript |
| [**Text Encoder / Decoder**](https://libreutils.org/tools/text-encoder/) | Base64, Base64URL (padded or raw), URL percent-encoding, HTML entities (named, hex and decimal), Unicode escapes, hexadecimal, binary and JSON/Go/Regex/Shell string escaping, with side-by-side encoding comparison, File ↔ Base64/Data URI conversion with magic-byte detection and a searchable HTML entity reference. | JavaScript |
| [**Unix Timestamp and Time Zone Converter**](https://libreutils.org/tools/timestamp-converter/) | Converts Unix timestamps to dates and back, with the unit (seconds, milliseconds, microseconds or nanoseconds) detected from the number or chosen by hand. Reads ISO 8601, RFC 3339, SQL and RFC 2822 dates and writes every format, the relative time, day of the year and ISO week. A live clock, quick offsets (`+1d`, start of month), and a world clock that compares a moment across any IANA zone, with daylight-saving gaps and repeats resolved the same way everywhere. Zone rules come from the browser's own `Intl` data, so no time zone database ships with the page. A browser script, held to the pure-Go reference engine `pkg/tools/timestamp` by tests. | JavaScript |
| [**URL Parser and Builder**](https://libreutils.org/tools/url-parser/) | Splits a URL into scheme, user, password, host, port, path, query and fragment, and edits any of them with the URL bar following live in both directions. A query parameter table keeps repeated names and the original encoding of every row you do not touch, sorts, copies and imports JSON, and writes spaces as `%20` or `+`. Flags embedded credentials and broken or mixed percent-encoding, and has an `encodeURIComponent`, `encodeURI` and form-encoding strip. A browser script, held to the pure-Go reference engine `pkg/tools/urltool` by tests. | JavaScript |
| [**UUID / ULID Generator**](https://libreutils.org/tools/uuid-ulid/) | Monotonic RFC 9562 UUID v7, random UUID v4, deterministic SHA-1 UUID v5 (DNS, URL, OID, X.500 or custom namespace) and Crockford Base32 ULIDs in single or bulk batches (newline, JSON, CSV). Inspects UUID v1–v8, Nil/Max and ULIDs with timestamp extraction, lossless 128-bit UUID ↔ ULID conversion and a 16-byte layout view. | Web Crypto |

Tools whose runtime is only JavaScript or Web Crypto download no WebAssembly. WebAssembly modules are fetched the first time a tool needs them and run in a Web Worker, so the page stays responsive.

## Architecture

The site is generated, not served by an application. `cmd/build` renders every page with [gomponents](https://www.gomponents.com/) at build time, compiles the WebAssembly modules, and writes the result to `dist/`. In the browser each tool is one ES module, and the heavy lifting happens in a worker that loads its module on first use.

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

Each compile target may import only what the tool needs. CI enforces these allowlists with `go list -deps` on every pull request, and `cmd/build` fails if a module exceeds its size budget. Sizes below are from `mage build` at the current `main`.

| Target | Compiler | Third-party modules allowed (checked in CI) | Raw / gzip | Budget raw / gzip |
|--------|----------|---------------------------------------------|-----------:|------------------:|
| `metadata-scrubber.wasm` | TinyGo 0.45.0 | none: standard library only | 843.2 KiB / 314.0 KiB | 1 MiB / 400 KiB |
| `crypto-hash.wasm` | TinyGo 0.45.0 | `golang.org/x/crypto`, `lukechampine.com/blake3`, `github.com/cespare/xxhash/v2` (and their `x/sys` and `cpuid` support) | 662.9 KiB / 254.4 KiB | 1 MiB / 400 KiB |
| `image-compressor.wasm` | TinyGo 0.45.0 | `golang.org/x/image` only | 761.6 KiB / 279.1 KiB | 1 MiB / 400 KiB |
| `archive-manager.wasm` | Go 1.27.5 | 16 audited pure-Go codec modules (`ulikunitz/xz`, `klauspost/compress`, `yeka/zip`, `bodgit/sevenzip`, `rardecode`, `pierrec/lz4`, `brotli`, `dsnet/compress` and their support modules), exact list in [`ci.yml`](.github/workflows/ci.yml) | 11.47 MiB / 3.12 MiB | 14 MiB / 4 MiB |
| Site build, pages, registry and every other engine | Go 1.27.5 | `maragu.dev/gomponents` only | n/a | n/a |

TinyGo keeps the three small modules under 400 KiB compressed. The Archive Manager stays on standard Go and accepts a larger one-time download (budget 14 MiB raw, 4 MiB compressed). Each compiler has its own content-hashed `wasm_exec.js` runtime. The engines in `pkg/tools/` are plain Go with no `syscall/js`, so the same code runs in unit tests, under fuzzing, and as WebAssembly.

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
│   ├── archive/  checksum/  diffcheck/  envelope/  imagecompress/
│   └── jsonfmt/  jwttool/  metadatascrubber/  password/  regextool/  textencode/  timestamp/
│       urltool/  uuidulid/
├── e2e/                       # End-to-end tests in headless Chromium, standard library only
├── magefiles/                 # Build, test, lint and check targets (own go.mod)
└── docs/assets/               # README images; not part of the site build
```

## Quick start

You need **Go 1.27.5 or newer**. TinyGo is not a prerequisite: if v0.45.0 is not on your `PATH`, `cmd/build` downloads the official release for your platform (`linux` and `darwin`, `amd64` and `arm64`), verifies its SHA-256 digest and caches it under your user cache directory. Node.js and Chromium (or Chrome) are only used by some tests, and those tests are skipped without them.

Tasks live in `magefiles/` and run with [Mage](https://magefile.org/). Nothing needs installing: Go's tool runner uses the version pinned in `magefiles/go.mod`.

```bash
git clone https://github.com/FumingPower3925/libreutils.git
cd libreutils
go tool -modfile=magefiles/go.mod mage serve   # build, then serve dist/ at http://127.0.0.1:8080
```

The local server behaves like the real hosting: it applies `dist/_headers`, serves clean addresses and answers unknown ones with the 404 page. If you have `mage` installed globally, drop the `go tool -modfile=magefiles/go.mod` prefix.

| Command (`go tool -modfile=magefiles/go.mod mage …`) | What it does |
|------------------------------------------------------|--------------|
| `serve` | Builds the site and serves `dist/` locally |
| `build` | Compiles the WebAssembly modules and writes the static site to `dist/` (default target) |
| `check` | Formatting, `go fix`, vet, unit tests, WebAssembly tests, TinyGo tests and module checks |
| `lint` | `golangci-lint` across host, WebAssembly, end-to-end and `magefiles` packages |
| `testTinyGo` | Runtime and checksum tests compiled by TinyGo v0.45.0 and run as WebAssembly |
| `e2e` | Builds `dist/` and tests every page and tool in headless Chromium, including offline use |
| `clean` | Removes `dist/` |

`test`, `testWasm`, `vet`, `fix`, `fmt` and `fuzz` are also available; `mage -l` lists every target. Details are in [CONTRIBUTING.md](CONTRIBUTING.md).

### Self-hosting

The output is a directory of static files, so any static host works: Cloudflare Pages, Nginx or Caddy. A host needs to serve `dist/` with directory indexes, `application/wasm` for `.wasm` files, `404.html` for unknown paths, and the headers in `dist/_headers`. The content security policy in that file is what enforces the guarantees above, so translate it faithfully if your host does not read the Cloudflare Pages format. Serve over HTTPS (or `localhost`) so the service worker can install.

On Cloudflare Pages:

| Setting | Value |
|---------|-------|
| Build command | `go run ./cmd/build -out dist` |
| Build output directory | `dist` |
| Environment variable | `GO_VERSION=1.27.5` |

For another domain, add `-site-url https://your.domain` to the build command so canonical links and the sitemap are right. `cmd/build` also takes `-serve addr`, `-no-build`, `-force` and `-ensure-tinygo`; run `go run ./cmd/build -h` for the full list.

## Adding a tool

Every tool is one `registry.Tool` value, and the pages, catalog, sitemap, service worker and tests all read that list. In short:

1. Write the engine and its tests in `pkg/tools/<name>/`: plain Go, standard library first, with a fuzz target for any parser.
2. Create `internal/tools/<slug>/` with `tool.go` (the `registry.Tool` entry), `page.go` (the workspace, built from `internal/ui`) and `tool.js` (an ES module exporting `init(lu)`).
3. Add the tool to `All` in `internal/tools/all.go`.
4. If it needs Go in the browser, add a `cmd/wasm/<module>/` entry point, or a new action on an existing module.
5. Add a scenario in `e2e/` that uses the tool the way a person would.

The registry tests reject an incomplete entry, and the dependency allowlists above decide whether a new module may be compiled into a target. [CONTRIBUTING.md](CONTRIBUTING.md) has the full rules of the house.

## Roadmap

Work is planned in three waves, tracked as [GitHub milestones](https://github.com/FumingPower3925/libreutils/milestones):

| Milestone | Theme |
|-----------|-------|
| **v0.4.0** | Core Developer Suite |
| **v0.5.0** | Privacy, Crypto and Systems |
| **v0.6.0** | Data, Visual and Scaling UX |

## Security

Everything runs client-side, so the main risks are in parsers and in the build. Parsers check sizes before allocating and have unpack limits, and new ones ship with a fuzz target. Please report a vulnerability through the repository's [Security tab](https://github.com/FumingPower3925/libreutils/security) instead of a public issue. See also the [legal and privacy page](https://libreutils.org/legal/), which lists the third-party code that ships in the site.

## Contributing

Issues and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) first, and run `mage check` and `mage lint` before you open a pull request.

## License

LibreUtils is free software under the [GNU Affero General Public License v3.0](https://www.gnu.org/licenses/agpl-3.0.en.html). See [LICENSE](LICENSE). Contributions are accepted under the same license.
