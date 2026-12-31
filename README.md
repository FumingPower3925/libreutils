# LibreUtils

**Privacy-first web tools that run entirely in your browser**

No server uploads · No tracking · No ads · Zero npm runtime dependencies · Open Source (AGPL-3.0)

---

## Architecture

LibreUtils is built in **Go** with:

- **Static HTML5 pre-rendering (`cmd/sitegen`)**: Powered by [`maragu.dev/gomponents`](https://www.gomponents.com/) (our single external dependency, with zero transitive dependencies) producing fast, crawlable, accessible pages under `dist/`.
- **Zero-WASM instant tools**: Lightweight tools (`text-encoder`, `password-generator`, `image-compressor`, and Web Crypto fast paths for AES-256-GCM) execute immediately with tiny vanilla JavaScript and zero WebAssembly downloads.
- **Lazy per-tool Go WASM Web Workers (`cmd/wasm/...`)**: Heavy binary tools (`metadata-scrubber`, `archive-manager`, `crypto-hash`) compile to dedicated `.wasm` modules that load on demand inside a reusable Web Worker (`/assets/wasm-worker.js`) so the UI thread never blocks.
- **Decoupled Pure-Go Tool Engines (`pkg/tools/...`)**: Zero `syscall/js` imports inside `pkg/tools/`, enabling reuse in CLI tools or desktop applications without rewriting core logic.
- **Offline PWA**: Service worker caches static pages and lazy-loaded WASM modules for offline use.

## Available Tools

| Tool | Route | Engine | Capabilities |
|------|-------|--------|--------------|
| Text Encoder / Decoder | `/tools/text-encoder/` | Zero-WASM JS + `pkg/tools/textencode` | Base64, Base64URL, URL percent, HTML entities, Hex, Unicode escapes |
| Password Generator | `/tools/password-generator/` | Zero-WASM CSPRNG + `pkg/tools/password` | CSPRNG passwords, memorable passphrases, entropy meter |
| Encryptor / Decryptor | `/tools/encryption-decryption/` | Web Crypto + `crypto-hash.wasm` + `pkg/tools/crypto` | AES-256-GCM + PBKDF2-SHA256 versioned `LUE1` binary envelope (text & files) |
| Checksum Generator | `/tools/checksum-generator/` | `crypto-hash.wasm` + `pkg/tools/checksum` | MD5, SHA-1, SHA-256, SHA-384, SHA-512, SHA3-256, SHA3-512 + verification |
| Metadata Scrubber | `/tools/metadata-scrubber/` | `metadata-scrubber.wasm` + `pkg/tools/metadatascrubber` | Lossless pure-Go scrubbing for JPEG, PNG, WebP, MP4/M4A/MOV (with `stco`/`co64` offset repair), MP3, WAV, and PDF |
| Image Compressor | `/tools/image-compressor/` | Zero-WASM Canvas + `pkg/tools/imagecompress` | WebP, JPEG, PNG compression and proportional resizing with preview |
| Archive Manager | `/tools/archive-manager/` | `archive-manager.wasm` + `pkg/tools/archive` | Inspect, safely extract (zip-slip & size-cap protected), and create `.zip`, `.tar`, `.tar.gz`, `.gz` |

## Quick Start

### Prerequisites

- Go 1.27+

### Build Static Site & WASM Bundles

```bash
make build
# or:
go run ./cmd/build -out dist
```

### Run Local Development Server

```bash
make serve
# Serves dist/ at http://127.0.0.1:8080
```

### Run Tests & Vet

```bash
make test
make vet
```

## Project Structure

```text
libreutils/
├── pkg/tools/               # Pure-Go decoupled tool engines (zero syscall/js)
│   ├── archive/             # ZIP, TAR, TAR.GZ, GZ inspect/extract/create + zip-slip guard
│   ├── checksum/            # MD5, SHA-1/256/384/512, SHA3-256/512 + verify
│   ├── crypto/              # AES-256-GCM + PBKDF2-SHA256 LUE1 binary envelope
│   ├── imagecompress/       # Pure-Go JPEG/PNG re-encode and resize helper
│   ├── metadatascrubber/    # Pure-Go JPEG/PNG/WebP/MP4/MP3/WAV/PDF metadata scrubber
│   ├── password/            # CSPRNG password & memorable passphrase generator
│   └── textencode/          # Base64, Base64URL, URL, HTML, Hex, Unicode codecs
├── cmd/
│   ├── wasm/                # Lazy per-tool Go WASM Web Worker entrypoints
│   │   ├── archive-manager/
│   │   ├── crypto-hash/
│   │   └── metadata-scrubber/
│   ├── sitegen/             # gomponents static HTML5 site generator + embedded assets
│   └── build/               # Full site + WASM build orchestrator & size reporter
├── Makefile
├── go.mod                   # Single external dependency: maragu.dev/gomponents
└── LICENSE                  # AGPL-3.0
```

## Privacy

- **100% Client-Side**: All data stays on your device.
- **No Analytics or Trackers**: Zero external network calls or CDNs.
- **No Cookies**: Only `localStorage` for theme preference.
- **Open Source**: Auditable under AGPL-3.0.

## License

GNU Affero General Public License v3.0 (AGPL-3.0). See [LICENSE](./LICENSE).
