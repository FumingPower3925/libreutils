<div align="center">

<img src="docs/assets/logo.svg" alt="LibreUtils logo" width="52">

# LibreUtils

**Small, exact tools for files, text and secrets. They run in your browser, so nothing is ever uploaded.**

[![CI](https://img.shields.io/github/actions/workflow/status/FumingPower3925/libreutils/ci.yml?branch=main&label=CI&logo=githubactions&logoColor=white)](https://github.com/FumingPower3925/libreutils/actions/workflows/ci.yml)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue)](LICENSE)
[![Live App: libreutils.org](https://img.shields.io/badge/Live_App-libreutils.org-c84326)](https://libreutils.org)

[**Open the live app**](https://libreutils.org) · [Features](#features) · [Tools](#tools) · [MCP Server](#mcp-server) · [Run it](#run-it) · [Roadmap](#roadmap) · [License](#license)

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/home-dark.png">
  <img src="docs/assets/home-light.png" alt="LibreUtils in its split-pane terminal layout: the list of fifty-seven tools on the left, and on the right a drop bar that opens the right tool for any file, a search bar, a category filter and the numbered catalog" width="100%">
</picture>

<sub>No upload · No account · No cookies · Works offline · Open source</sub>

</div>

## Features

<table>
  <tr>
    <td width="42%" valign="middle">
      <h3>Instant static pages, zero clutter</h3>
      <p>Pure-Go <a href="https://www.gomponents.com/">gomponents</a> renders every page as static HTML, so the split-pane terminal look (Tokyo Night in dark, Tokyo Night Day in light) appears with no flash: all 57 tools are listed on the left of every page, <kbd>b</kbd> collapses that list, <kbd>/</kbd> or <kbd>Ctrl</kbd>+<kbd>K</kbd> (<kbd>⌘</kbd>+<kbd>K</kbd>) opens a fuzzy finder, and a file dropped on the drop bar opens the tool that fits it. <b>0 bytes</b> of what you type or open ever leave your device.</p>
    </td>
    <td width="58%" valign="middle">
      <img src="docs/assets/demos/catalog-search-theme.gif" alt="Searching the catalog with the slash key, switching category pills and toggling between the light and dark themes" width="100%">
    </td>
  </tr>
  <tr>
    <td width="58%" valign="middle">
      <img src="docs/assets/demos/files-privacy.gif" alt="Opening a 512-entry archive in Archive Manager and previewing an image in a modal, then cleaning a photo in Metadata Scrubber and filtering the removed GPS and author tags" width="100%">
    </td>
    <td width="42%" valign="middle">
      <h3>Heavy file tools, 100% offline</h3>
      <p><b>Archive Manager</b> opens 15 formats, unlocks AES-256 ZIP, 7z and RAR passwords, streams huge files and previews entries in a hovering modal. <b>Metadata Scrubber</b> cleans 25 formats and decodes every removed value exactly.</p>
    </td>
  </tr>
  <tr>
    <td width="42%" valign="middle">
      <h3>Crypto and developer workbenches with real engines</h3>
      <p><b>Diff Checker</b> shows side-by-side or unified diffs with word highlights, and <b>Encryption</b> pairs 5 AEAD ciphers with Argon2id, scrypt or PBKDF2. <b>Checksum Generator</b> covers 25 algorithms, all on real engines compiled to TinyGo WebAssembly workers.</p>
    </td>
    <td width="58%" valign="middle">
      <img src="docs/assets/demos/dev-and-crypto.gif" alt="Comparing two configuration files in Diff Checker side by side and unified, then encrypting a message with XChaCha20-Poly1305, Argon2id and ASCII Armor" width="100%">
    </td>
  </tr>
</table>

## Tools

Fifty-seven tools, all running on your device. They run from the everyday file and media utilities (PDF, documents, images, audio, video, spreadsheets and archives) to the more specialized tools for developers and administrators, and the table follows that order. The runtime column says what does the work.

| Tool | What it does | Runtime |
|------|--------------|---------|
| [**PDF Merge, Split & Rotate**](https://libreutils.org/tools/pdf-tools/) | Merge PDFs, extract page ranges, split into files and rotate pages, all locally. | JavaScript |
| [**PDF Converter & Compressor**](https://libreutils.org/tools/pdf-converter/) | Build PDFs from images, render PDF pages to PNG, JPEG or WebP, and compress PDFs with metadata stripping. | Browser Canvas |
| [**Document Converter**](https://libreutils.org/tools/document-converter/) | Convert Word documents, PDFs, Markdown, HTML and plain text to one another, with a structure preview and notes on what was lost. | JavaScript |
| [**Image Compressor**](https://libreutils.org/tools/image-compressor/) | Shrink, resize and convert images, animated GIFs included. | Browser Canvas + TinyGo WASM |
| [**Batch Image Format Converter**](https://libreutils.org/tools/image-converter/) | Convert batches of images between PNG, JPEG, WebP, AVIF, BMP and multi-size ICO, with resize, matte fill, EXIF stripping and a ZIP download. | Browser Canvas |
| [**Audio Converter**](https://libreutils.org/tools/audio-converter/) | Convert audio between MP3, Ogg Opus, WAV, FLAC, WebM and M4A, with resampling, trimming and normalising. | JavaScript |
| [**Video Converter and Compressor**](https://libreutils.org/tools/video-converter/) | Convert and compress MP4, WebM, MOV and MKV videos, export animated GIFs, strip audio or extract WAV and Ogg Opus audio. | JavaScript |
| [**Spreadsheet Converter**](https://libreutils.org/tools/spreadsheet-converter/) | Convert XLSX and ODS spreadsheets to and from CSV, TSV, JSON and Markdown tables, with a sheet preview. | JavaScript |
| [**Archive Manager**](https://libreutils.org/tools/archive-manager/) | Open, search, preview and extract 15 archive formats, or create password-protected ones. | Go WASM |
| [**QR Code Generator & Reader**](https://libreutils.org/tools/qr-code/) | Generate QR codes for URLs, Wi-Fi, vCards and email as SVG or PNG, and decode QR images offline. | Browser Canvas |
| [**JSON Formatter, Validator and Path Query**](https://libreutils.org/tools/json-formatter/) | Format and validate JSON, browse it as a tree and query it with JSONPath. | JavaScript |
| [**Diff Checker**](https://libreutils.org/tools/diff-checker/) | Compare two texts side by side or unified, and export a `.patch`. | JavaScript |
| [**Metadata Scrubber**](https://libreutils.org/tools/metadata-scrubber/) | Strip location, camera and author data from photos, media and documents. | TinyGo WASM |
| [**Password Generator**](https://libreutils.org/tools/password-generator/) | Random passwords and passphrases, with their exact entropy. | Web Crypto |
| [**TOTP / 2FA Authenticator**](https://libreutils.org/tools/totp-authenticator/) | Generate RFC 6238 TOTP and RFC 4226 HOTP codes with a live countdown, and parse or build otpauth:// URIs. | Web Crypto |
| [**Text Encoder / Decoder**](https://libreutils.org/tools/text-encoder/) | Base64, URL, HTML entities, Unicode, hex and binary, plus JSON, Go, regex and shell escaping, File ↔ Base64 / Data URI conversion and a searchable HTML entity reference. | JavaScript |
| [**Regex Tester and Explainer**](https://libreutils.org/tools/regex-tester/) | Test and replace with live match and group highlights, and read any pattern in plain English. | JavaScript |
| [**URL Parser and Builder**](https://libreutils.org/tools/url-parser/) | Split a URL into its parts, edit any of them live and manage query parameters in a table. | JavaScript |
| [**Unix Timestamp and Time Zone Converter**](https://libreutils.org/tools/timestamp-converter/) | Convert Unix timestamps and dates in any time zone, with a live clock and a world clock. | JavaScript |
| [**UUID / ULID Generator**](https://libreutils.org/tools/uuid-ulid/) | Generate UUID v4, v5 and v7 and ULIDs in bulk, then inspect and convert any UUID or ULID. | Web Crypto |
| [**JWT Inspector & Signer**](https://libreutils.org/tools/jwt-inspector/) | Decode, verify and sign JSON Web Tokens, and read exp, nbf and iat in plain time. | Web Crypto |
| [**Checksum Generator**](https://libreutils.org/tools/checksum-generator/) | 25 hashes of text or files of any size, and a one-paste verifier. | TinyGo WASM |
| [**Encryption / Decryption**](https://libreutils.org/tools/encryption-decryption/) | Encrypt text and files with a password, key or keyfile. | Web Crypto + TinyGo WASM |
| [**Word and Character Counter**](https://libreutils.org/tools/word-counter/) | Words, characters, UTF-8 bytes, graphemes, sentences and reading time, a Flesch readability estimate, top keywords and bars for SMS, meta and post length limits. | JavaScript |
| [**CSV and JSON Converter**](https://libreutils.org/tools/csv-json/) | Convert CSV, TSV, semicolon and pipe data to JSON and back, with delimiter detection, type inference and a table preview. | JavaScript |
| [**Config Format Converter**](https://libreutils.org/tools/config-converter/) | Convert between JSON, JSONC, JSON Lines, YAML, TOML and TOON, with format detection and errors that name the line and column. | JavaScript |
| [**SQL Formatter & Minifier**](https://libreutils.org/tools/sql-formatter/) | Format or minify Standard SQL, PostgreSQL, MySQL and SQLite with keyword casing and indent options. | JavaScript |
| [**JavaScript, CSS & HTML Formatter**](https://libreutils.org/tools/code-formatter/) | Beautify or minify HTML, CSS and JavaScript with lexer-safe handling of strings, templates and regexes. | JavaScript |
| [**Color Studio**](https://libreutils.org/tools/color-studio/) | Convert HEX, RGB, HSL, HSV, CMYK and OKLCH, check WCAG contrast and extract palettes from images. | Browser Canvas |
| [**SVG Optimizer & Recolor**](https://libreutils.org/tools/svg-optimizer/) | Clean SVG markup, trim path precision, remap colors or switch to currentColor, and preview safely. | JavaScript |
| [**Markdown Table Generator**](https://libreutils.org/tools/markdown-table/) | Build Markdown tables from a grid, CSV, TSV or JSON, set column alignment and prettify the pipes. | JavaScript |
| [**Slug and Case Converter**](https://libreutils.org/tools/case-converter/) | Turn text into a URL slug, camelCase, snake_case, kebab-case, Title Case and every other case at once, line by line, with acronyms handled and accents transliterated. | JavaScript |
| [**Line-Based Text Toolkit**](https://libreutils.org/tools/line-toolkit/) | Sort, deduplicate, count, filter with regex, trim, wrap, number, split and join lines with live before and after stats. | JavaScript |
| [**JSON to Go, TypeScript and JSON Schema**](https://libreutils.org/tools/json-to-types/) | Paste a JSON sample and get Go structs, TypeScript types or a JSON Schema, with optional and nullable fields worked out from every item. | JavaScript |
| [**Cron Expression and Crontab Validator**](https://libreutils.org/tools/cron-parser/) | Explain a cron expression in plain English, build it field by field and list the next 10 runs in UTC and local time. | JavaScript |
| [**.env File Comparator**](https://libreutils.org/tools/env-compare/) | Compare two .env files for missing, extra and changed keys, with masked values and a template export. | JavaScript |
| [**Favicon Generator**](https://libreutils.org/tools/favicon-generator/) | Make favicon.ico, PNG and Apple and Android icons, a web manifest and the HTML link tags from an image or monogram. | Browser Canvas |
| [**Open Graph Previewer**](https://libreutils.org/tools/og-preview/) | Parse, edit and validate Open Graph and Twitter Card tags and preview the social card without network calls. | JavaScript |
| [**CSS Box Shadow & Gradient**](https://libreutils.org/tools/css-effects/) | Build layered box shadows and linear, radial or conic gradients with live previews and copy-ready CSS. | Browser Canvas |
| [**CSS Unit Converter and Fluid clamp() Calculator**](https://libreutils.org/tools/css-units/) | Convert px, rem, em, %, pt, pc, cm, mm, in, vw, vh, vmin and vmax in both directions for your own root size, viewport and DPI, and build a fluid `clamp()` font size rule. | JavaScript |
| [**Aspect Ratio Calculator**](https://libreutils.org/tools/aspect-ratio/) | Simplify a width and height to an exact ratio such as 16:9, see megapixels and orientation, resize proportionally and copy the CSS `aspect-ratio` rule. | JavaScript |
| [**HTML to JSX Converter**](https://libreutils.org/tools/html-jsx/) | Convert between HTML and React JSX: attributes, style objects, SVG props, void elements and comments. | JavaScript |
| [**JSON Mock Data Generator**](https://libreutils.org/tools/mock-data/) | Build a schema of fields and get 1 to 500 rows of realistic fake data as JSON, JSON Lines or CSV, repeatable from a seed. | JavaScript |
| [**HTTP Header Inspector and Security Audit**](https://libreutils.org/tools/http-headers/) | Explain every header of a pasted response or request, directive by directive for CSP, HSTS, Cache-Control, cookies and CORS, and grade the security headers out of 100. | JavaScript |
| [**SSL/TLS Certificate Decoder**](https://libreutils.org/tools/cert-decoder/) | Decode X.509 PEM and DER certificates or chains: subject, issuer, SANs, validity countdown and fingerprints. | Web Crypto |
| [**SSH Key Generator & Fingerprint**](https://libreutils.org/tools/ssh-keygen/) | Generate Ed25519, ECDSA and RSA SSH keypairs, or inspect a public key for its fingerprints and randomart. | Web Crypto |
| [**Password Hasher**](https://libreutils.org/tools/password-hasher/) | Generate and verify Argon2id, Argon2i and Bcrypt hashes in standard PHC and crypt formats. | TinyGo WASM |
| [**IP and Subnet CIDR Calculator**](https://libreutils.org/tools/subnet-calculator/) | Calculate IPv4 and IPv6 blocks, split them into subnets and check whether one contains another. | JavaScript |
| [**Chmod Permissions Calculator**](https://libreutils.org/tools/chmod-calculator/) | Tick permissions or type an octal or symbolic mode, read it back in every form, and copy the chmod commands. | JavaScript |
| [**Data Size and Byte Converter**](https://libreutils.org/tools/byte-converter/) | Convert between SI, IEC and bit units, see the 1000 vs 1024 gap and estimate transfer times. | JavaScript |
| [**Number Base Converter and Bit Visualizer**](https://libreutils.org/tools/base-converter/) | Convert between bases 2 to 36 without size limits, and flip bits in an 8, 16, 32 or 64-bit register. | JavaScript |
| [**Glob Pattern & .gitignore Tester**](https://libreutils.org/tools/glob-tester/) | Test glob patterns and ordered .gitignore rules against file paths, with the matching rule shown. | JavaScript |
| [**Unicode Character Inspector**](https://libreutils.org/tools/unicode-inspector/) | Inspect code points, UTF-8 and UTF-16 bytes, scripts, hidden BiDi and homoglyph characters and normalization forms. | JavaScript |
| [**Encoding Detector and Converter**](https://libreutils.org/tools/encoding-converter/) | Detect BOMs, UTF-8 validity, Windows-1252, ISO-8859 and UTF-16/32, inspect byte offsets and convert text files. | JavaScript |
| [**Protobuf & MessagePack Decoder**](https://libreutils.org/tools/binary-decoder/) | Decode schemaless Protobuf payloads into a field tree and JSON, and decode or encode MessagePack from hex, Base64 or files. | JavaScript |
| [**Lorem Ipsum & Placeholder Data Generator**](https://libreutils.org/tools/lorem-ipsum/) | Generate lorem ipsum paragraphs and sentences or placeholder names, emails and other sample data, with a seed for repeatable output. | JavaScript |
| [**ASCII Art & Box Drawing Generator**](https://libreutils.org/tools/ascii-art/) | Turn text into FIGlet-style banners and draw boxes and tables with Unicode or ASCII borders, ready to paste into code comments. | JavaScript |

## MCP Server

`cmd/libreutils-mcp` is a pure-Go, zero-dependency offline [Model Context Protocol (MCP)](https://modelcontextprotocol.io/) `stdio` server exposing all 57 LibreUtils tools locally with no network calls and file I/O strictly confined to `--root` via `os.OpenRoot`.

### Install

```bash
go install github.com/FumingPower3925/libreutils/cmd/libreutils-mcp@latest
```

### MCP Client Configuration

Add `libreutils` to your MCP client configuration (all 57 tools are registered directly by default):

```json
{
  "mcpServers": {
    "libreutils": {
      "command": "libreutils-mcp",
      "args": ["--root", "/path/to/workspace"]
    }
  }
}
```

### Flags

- `--root DIR` — confine all `input_path` and `output_path` file I/O to `DIR` (defaults to the current working directory; symlinks and `..` cannot escape).
- `--categories=text,file,image,encryption,privacy,compression` — expose only tools from the listed registry categories directly.
- `--mode=full|compact` — `full` (default) exposes all 57 tools directly; `compact` exposes 3 discovery/execution meta-tools (`list_tools`, `describe_tool`, `run_tool`) for tight context budgets, with optional `--pin=json-formatter,checksum-generator` to keep everyday tools directly registered.
- `--max-input-mb` (default `256`), `--inline-max-kb` (default `64`), `--timeout` (default `60s`), `--version`.

### Native vs. Browser-Only Codecs

All 45 text/data/crypto tools and 6 file tools (`pdf-tools`, `document-converter`, `spreadsheet-converter`, `archive-manager`, `qr-code`, `metadata-scrubber`) run completely natively in pure Go. Five media/document tools (`audio-converter`, `image-compressor`, `image-converter`, `pdf-converter`, `favicon-generator`) expose their native Go operations and return a structured `unsupported_in_native` error for browser-only codecs (WebP/AVIF output, MP3/Ogg/M4A decode, Opus/AAC encode, PDF-to-image rasterization, SVG/monogram Canvas rendering). `video-converter` is inspect-only natively (`MP4`, `MOV`, `WebM`, `MKV`, `GIF`) and returns `unsupported_in_native` for transcoding.

### Browser WebMCP

LibreUtils also progressively enhances its static web pages with browser-native WebMCP whenever the browser exposes `document.modelContext`, `window.toolManager`, or `navigator.modelContext` (and is a silent no-op on other browsers, with zero CSP relaxations):

- Every page registers `search_tools` (keyword/category lookup against `tools-index.json`) and `open_tool` (strict slug-validated navigation to `/tools/<slug>/`).
- All 45 pure text/data tool pages automatically register their page-level operations directly from the shared `registry.Tool.Ops` schemas after initialization, aborting registrations on `pagehide` and restoring them on bfcache `pageshow`.

## Run it

You need [Go](https://go.dev/dl/) 1.27.5 or newer. Nothing else is installed: Go runs the pinned [Mage](https://magefile.org/) for you.

```bash
git clone https://github.com/FumingPower3925/libreutils.git && cd libreutils
go tool -modfile=magefiles/go.mod mage serve   # build, then browse http://127.0.0.1:8080
```

The result is a folder of static files (`go run ./cmd/build -out dist`), so any static host can serve it. Architecture, WebAssembly size budgets, dependency isolation, every Mage target and self-hosting notes are in [CONTRIBUTING.md](CONTRIBUTING.md).

## Roadmap

Work is tracked as [GitHub milestones](https://github.com/FumingPower3925/libreutils/milestones):

- **v0.4.0**: Core Developer Suite
- **v0.5.0**: Privacy, Crypto and Systems
- **v0.6.0**: Data, Visual and Scaling UX

## License

[GNU Affero General Public License v3.0](https://www.gnu.org/licenses/agpl-3.0.en.html), see [LICENSE](LICENSE). Report vulnerabilities through the [Security tab](https://github.com/FumingPower3925/libreutils/security), and read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request.
