# LibreUtils

**Privacy-first web tools that run entirely in your browser.**

No uploads · No tracking · No ads · No npm dependencies · Open source (AGPL-3.0)

Published at <https://libreutils.org>.

---

## Tools

Every tool does its work on your device. The **Engine** column says what does that work, matching the table on the About page.

| Tool | Address | Engine | What it does |
|------|---------|--------|--------------|
| Text Encoder / Decoder | `/tools/text-encoder/` | JavaScript | Base64, Base64URL, URL percent-encoding, HTML entities, Unicode escapes, hexadecimal and binary text |
| Diff Checker | `/tools/diff-checker/` | JavaScript | Side-by-side and unified Myers line diff with intra-line word/character highlights, file drop/picker, whitespace and case toggles, collapsible unchanged context, and standard unified `.patch` export |
| Password Generator | `/tools/password-generator/` | Web Crypto | Random passwords, and passphrases drawn from the 7,776-word EFF Large Wordlist, with the exact entropy of what was generated |
| Encryption / Decryption | `/tools/encryption-decryption/` | Web Crypto + Go WebAssembly | Authenticated encryption (AES-256/192/128-GCM, ChaCha20-Poly1305, XChaCha20-Poly1305) with Argon2id, PBKDF2-SHA256/SHA512, scrypt, raw symmetric keys, or keyfiles, optional AAD, `LUE2` + `Raw + IV` output, and auto-detected `LUE1` / legacy v1 decryption |
| Checksum Generator | `/tools/checksum-generator/` | Go WebAssembly | 25 checksums in one pass, of text and of files of any size (read in 1 MiB pieces inside the worker): BLAKE3, BLAKE2b/2s, SHA-2 (SHA-224 to SHA-512/256), SHA-3, MD5, SHA-1, RIPEMD-160, CRC32, CRC64, Adler-32, FNV-1a and xxHash64. Ticking more algorithms computes only the missing ones, and a pasted checksum (bare, or a `sha256sum` / BSD line) is verified, finding its algorithm by length |
| Metadata Scrubber | `/tools/metadata-scrubber/` | Go WebAssembly | Inspects and removes location, camera, author and dates from JPEG, PNG, WebP, GIF, SVG, TIFF, HEIC, AVIF, MP4/MOV/M4A, MKV/WebM, MP3, WAV, FLAC, OGG/Opus, PDF, Office (DOCX/XLSX/PPTX) and OpenDocument (ODT/ODS/ODP) without re-encoding, streaming large media containers in chunks |
| Image Compressor | `/tools/image-compressor/` | Browser Canvas + Go WebAssembly | Compresses, resizes and converts JPEG, PNG (lossy palette-quantized or lossless), WebP, animated & static GIF, AVIF, BMP, TIFF, ICO and SVG with batch ZIP export |
| Archive Manager | `/tools/archive-manager/` | Go WebAssembly | Streams, searches, previews (in a hovering modal), unlocks password-protected (ZIP AES-256/ZipCrypto, 7z, RAR) and extracts ZIP, 7z, RAR, TAR, TAR.GZ, TAR.ZST, TAR.XZ, TAR.BZ2, TAR.LZ4, GZ, ZST, XZ, BZ2, LZ4 and BR without fixed size or file-count caps, and packs ZIP (with optional AES-256 encryption), TAR, TAR.GZ, TAR.ZST, TAR.XZ, TAR.BZ2, GZ, ZST, XZ and BZ2 with configurable compression levels |

What the engines mean:

- **JavaScript** and **Web Crypto** tools are small scripts on top of what the browser already has. They download no WebAssembly.
- **Go WebAssembly** tools run Go code from `pkg/tools` in a Web Worker. The module is fetched the first time the tool is used, and the page stays responsive while it works.
- **Encryption / Decryption** runs AEAD ciphers (AES-GCM, ChaCha20-Poly1305, XChaCha20-Poly1305), memory-hard KDFs (Argon2id, scrypt), PBKDF2, HKDF-SHA256, and legacy v1 decryption in the TinyGo `crypto-hash` WebAssembly worker, alongside Web Crypto random key generation and fast-path `LUE1` decryption.
- **Image Compressor** uses fast browser-native canvas codecs for JPEG, WebP, AVIF and SVG, and lazy-loads its pure-Go TinyGo WebAssembly module when optimizing animated/static GIFs, quantizing lossy PNGs, or handling TIFF, BMP and ICO.

Some Go packages are reference implementations rather than what the browser runs: `pkg/tools/diffcheck`, `pkg/tools/textencode` and `pkg/tools/password` define the behaviour, and tests hold the browser scripts to them.

## How it is built

- **Minimal, isolated Go dependencies.** [`maragu.dev/gomponents`](https://www.gomponents.com/) renders the HTML at build time. [`golang.org/x/image`](https://pkg.go.dev/golang.org/x/image) (BMP, TIFF and WebP decoding) is scoped strictly to `pkg/tools/imagecompress` and `image-compressor.wasm`. Audited pure-Go archive codec modules (`ulikunitz/xz`, `yeka/zip`, `klauspost/compress`, `bodgit/sevenzip`, `nwaples/rardecode/v2`, `dsnet/compress`, `pierrec/lz4/v4`, `andybalholm/brotli`) are scoped strictly to `pkg/tools/archive` and `archive-manager.wasm`. Audited hash and cryptography modules ([`golang.org/x/crypto`](https://pkg.go.dev/golang.org/x/crypto) for BLAKE2, RIPEMD-160, Argon2id, scrypt, ChaCha20-Poly1305, and XChaCha20-Poly1305, [`lukechampine.com/blake3`](https://github.com/lukechampine/blake3), and [`github.com/cespare/xxhash`](https://github.com/cespare/xxhash)) are scoped strictly to `pkg/tools/checksum`, `pkg/tools/envelope/v2`, and `crypto-hash.wasm` (`golang.org/x/crypto/pbkdf2` is also used by `yeka/zip` inside `archive-manager.wasm`). Tests and the CI check `go list -deps` per target keep every other tool and module, including `metadata-scrubber` and `pkg/tools/envelope`, stdlib-only. There is no npm package anywhere, at build time or at run time.
- **Mixed TinyGo + Go WebAssembly.** `crypto-hash`, `image-compressor` and `metadata-scrubber` are compiled with TinyGo v0.45.0 (`-target=wasm -no-debug -stack-size=256KB`) for small downloads (< 400 KiB gzipped), while `archive-manager` is compiled with standard Go 1.27.5. Each module is paired with its matching content-hashed `wasm_exec.js` runtime script. Note that `runtime/debug.SetMemoryLimit` in `internal/wasmrt` enforces the 1 GiB soft GC limit under standard Go (`archive-manager`), whereas in TinyGo v0.45.0 it is a no-op stub (TinyGo modules rely on explicit per-action input size limits and the 256 KiB stack cap instead).
- **Static pages.** `go run ./cmd/build` writes the whole site to `dist/`: one HTML page per tool, scripts as ES modules, four WebAssembly modules, icons, the service worker and the hosting files.
- **One list of tools.** Each tool lives in `internal/tools/<slug>/` and describes itself with one `registry.Tool` value. The pages, the catalog, the sitemap, the service worker and the tests all read that list.
- **Engines without the browser.** `pkg/tools/` is plain Go with no `syscall/js`, so the same code runs in tests, under fuzzing and in WebAssembly. Every package under `pkg/tools/` except `archive`, `checksum`, `envelope/v2` and `imagecompress` imports only the Go standard library.
- **A strict content security policy.** No inline scripts or styles and no third-party origins. The policy and the other security headers are generated into `dist/_headers`.
- **Works offline.** A service worker keeps a copy of the whole site. A new version never replaces the one in use: it waits until you choose to reload.
- **Reproducible.** Every script, style sheet and WebAssembly module is named after a hash of its content, and building twice gives the same bytes.

## Quick start

You need Go 1.27.5 or newer. TinyGo v0.45.0 is used if found on `PATH`; otherwise `cmd/build` automatically downloads the official v0.45.0 release archive for your platform (`linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`), verifies its SHA-256 digest and caches it under your user cache directory (`libreutils/tinygo-0.45.0`). Node.js and a Chromium or Chrome are only used by some tests, which are skipped without them.

Build and test tasks live in `magefiles/` using [Mage](https://magefile.org/). Run them with `mage <target>`, or with zero install via `go tool -modfile=magefiles/go.mod mage <target>`:

```bash
mage build     # go run ./cmd/build -out dist (default target)
mage serve     # build, then serve dist/ at http://127.0.0.1:8080
```

The local server behaves like the hosting: it applies `dist/_headers`, serves clean addresses and answers unknown ones with the 404 page.

```bash
mage test       # unit tests, with the race detector
mage testWasm   # the same engines compiled to WebAssembly, run by Node.js
mage testTinyGo # runtime tests compiled with TinyGo v0.45.0 (-target=wasm)
mage e2e        # build dist/ and test the site in a headless Chromium or Chrome
mage lint       # golangci-lint across host, WebAssembly, e2e and magefiles
mage check      # formatting, fix, vet, unit tests, WebAssembly tests, TinyGo tests and module checks
```

Without a global `mage` binary, invoke any target through Go's tool runner:

```bash
go tool -modfile=magefiles/go.mod mage -l
go tool -modfile=magefiles/go.mod mage check
```

`cmd/build` accepts:

| Flag | Meaning |
|------|---------|
| `-out dist` | Directory the site is written to. It is replaced as a whole; a directory that holds anything but an earlier build is refused. |
| `-serve 127.0.0.1:8080` | Serve the site at this address after building. |
| `-no-build` | With `-serve`: serve the directory as it is. |
| `-site-url https://libreutils.org` | Public address of the site, for canonical links and the sitemap. |
| `-force` | Replace the output directory even if this tool did not make it. |
| `-ensure-tinygo` | Ensure TinyGo v0.45.0 is available (downloading and SHA-256-verifying it if needed), print its binary path, and exit. |

## Deploying

The output is a directory of static files. On Cloudflare Pages:

| Setting | Value |
|---------|-------|
| Build command | `go run ./cmd/build -out dist` |
| Build output directory | `dist` |
| Environment variable | `GO_VERSION=1.27.5` |

`dist/_headers` carries the content security policy and the caching rules in the format Cloudflare Pages reads. Any other static host works if it is given the same headers. For a site at another address, add `-site-url https://your.domain` to the build command.

## Project structure

```text
libreutils/
├── cmd/
│   ├── build/               # The build: compiles the modules, generates and writes the site
│   └── wasm/                # One small main package per WebAssembly module
│       ├── archive-manager/
│       ├── crypto-hash/
│       ├── image-compressor/
│       └── metadata-scrubber/
├── internal/
│   ├── registry/            # What a tool is, and the rules every tool must meet
│   ├── tools/               # One package per tool: catalog entry, page and script
│   ├── site/                # The site generator and the shared scripts and styles
│   ├── ui/                  # HTML components the tool pages share
│   ├── wasmrt/              # The runtime the WebAssembly modules share
│   ├── devserver/           # A local server that behaves like the hosting
│   └── jstest/              # Runs browser scripts under Node.js for Go tests
├── pkg/tools/               # The engines: plain Go, no syscall/js
│   ├── archive/             # Streaming ZIP, 7z, RAR, TAR, gzip, bzip2, xz, zstd, lz4 and brotli, with safety checks
│   ├── checksum/            # 25 checksum algorithms, streaming; imports audited hash modules
│   ├── diffcheck/           # Myers line diff, intra-line word/character spans and unified .patch formatting
│   ├── envelope/            # Stdlib LUE1 + legacy v1 encryption, and v2/ LUE2 multi-AEAD + Raw+IV engine
│   ├── imagecompress/       # Animated GIF, quantized PNG, JPEG, BMP, TIFF, ICO and resizing
│   ├── metadatascrubber/    # Metadata removal for images, video, audio and PDF
│   ├── password/            # Passwords, passphrases and their entropy
│   └── textencode/          # Text encodings
├── e2e/                     # End-to-end tests in a headless browser, standard library only
├── magefiles/               # Build, test, lint and check targets (isolated go.mod)
├── .golangci.yml            # Linter configuration
├── go.mod                   # gomponents, image codecs (pkg/tools/imagecompress), archive codecs (pkg/tools/archive) and crypto/hash modules (pkg/tools/checksum, pkg/tools/envelope/v2)
└── LICENSE                  # AGPL-3.0
```

## Privacy

- **Everything stays on your device.** Files and text are never sent anywhere; the content security policy does not allow a page to contact any other origin.
- **No analytics, no trackers, no third-party resources.**
- **No cookies.** The only thing stored is your choice of light or dark theme, in `localStorage`.
- **Open source**, so that all of this can be checked.

## Contributing

See [CONTRIBUTING.md](./CONTRIBUTING.md).

## License

GNU Affero General Public License v3.0 (AGPL-3.0). See [LICENSE](./LICENSE).
