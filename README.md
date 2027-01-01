<div align="center">

<img src="docs/assets/logo.svg" alt="LibreUtils logo" width="52">

# LibreUtils

**Small, exact tools for files, text and secrets. They run in your browser, so nothing is ever uploaded.**

[![CI](https://img.shields.io/github/actions/workflow/status/FumingPower3925/libreutils/ci.yml?branch=main&label=CI&logo=githubactions&logoColor=white)](https://github.com/FumingPower3925/libreutils/actions/workflows/ci.yml)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue)](LICENSE)
[![Live App: libreutils.org](https://img.shields.io/badge/Live_App-libreutils.org-c84326)](https://libreutils.org)

[**Open the live app**](https://libreutils.org) · [Features](#features) · [Tools](#tools) · [Run it](#run-it) · [Roadmap](#roadmap) · [License](#license)

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/home-dark.png">
  <img src="docs/assets/home-light.png" alt="The LibreUtils catalog: fourteen numbered tools, a search bar and a category filter" width="100%">
</picture>

<sub>No upload · No account · No cookies · Works offline · Open source</sub>

</div>

## Features

<table>
  <tr>
    <td width="42%" valign="middle">
      <h3>Instant static pages, zero clutter</h3>
      <p>Pure-Go <a href="https://www.gomponents.com/">gomponents</a> renders every page as static HTML, so search with <kbd>/</kbd>, jump to any tool from any page with <kbd>Ctrl</kbd>+<kbd>K</kbd> (<kbd>⌘</kbd>+<kbd>K</kbd>) and category filters feel instant in light or dark. <b>0 bytes</b> of what you type or open ever leave your device.</p>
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

Nineteen tools, all running on your device. The runtime column says what does the work.

| Tool | What it does | Runtime |
|------|--------------|---------|
| [**Archive Manager**](https://libreutils.org/tools/archive-manager/) | Open, search, preview and extract 15 archive formats, or create password-protected ones. | Go WASM |
| [**Checksum Generator**](https://libreutils.org/tools/checksum-generator/) | 25 hashes of text or files of any size, and a one-paste verifier. | TinyGo WASM |
| [**Chmod Permissions Calculator**](https://libreutils.org/tools/chmod-calculator/) | Tick permissions or type an octal or symbolic mode, read it back in every form, and copy the chmod commands. | JavaScript |
| [**Cron Expression and Crontab Validator**](https://libreutils.org/tools/cron-parser/) | Explain a cron expression in plain English, build it field by field and list the next 10 runs in UTC and local time. | JavaScript |
| [**Data Size and Byte Converter**](https://libreutils.org/tools/byte-converter/) | Convert between SI, IEC and bit units, see the 1000 vs 1024 gap and estimate transfer times. | JavaScript |
| [**Diff Checker**](https://libreutils.org/tools/diff-checker/) | Compare two texts side by side or unified, and export a `.patch`. | JavaScript |
| [**Encryption / Decryption**](https://libreutils.org/tools/encryption-decryption/) | Encrypt text and files with a password, key or keyfile. | Web Crypto + TinyGo WASM |
| [**Image Compressor**](https://libreutils.org/tools/image-compressor/) | Shrink, resize and convert images, animated GIFs included. | Browser Canvas + TinyGo WASM |
| [**IP and Subnet CIDR Calculator**](https://libreutils.org/tools/subnet-calculator/) | Calculate IPv4 and IPv6 blocks, split them into subnets and check whether one contains another. | JavaScript |
| [**JSON Formatter, Validator and Path Query**](https://libreutils.org/tools/json-formatter/) | Format and validate JSON, browse it as a tree and query it with JSONPath. | JavaScript |
| [**JWT Inspector & Signer**](https://libreutils.org/tools/jwt-inspector/) | Decode, verify and sign JSON Web Tokens, and read exp, nbf and iat in plain time. | Web Crypto |
| [**Metadata Scrubber**](https://libreutils.org/tools/metadata-scrubber/) | Strip location, camera and author data from photos, media and documents. | TinyGo WASM |
| [**Number Base Converter and Bit Visualizer**](https://libreutils.org/tools/base-converter/) | Convert between bases 2 to 36 without size limits, and flip bits in an 8, 16, 32 or 64-bit register. | JavaScript |
| [**Password Generator**](https://libreutils.org/tools/password-generator/) | Random passwords and passphrases, with their exact entropy. | Web Crypto |
| [**Regex Tester and Explainer**](https://libreutils.org/tools/regex-tester/) | Test and replace with live match and group highlights, and read any pattern in plain English. | JavaScript |
| [**Text Encoder / Decoder**](https://libreutils.org/tools/text-encoder/) | Base64, URL, HTML entities, Unicode, hex and binary, plus JSON, Go, regex and shell escaping, File ↔ Base64 / Data URI conversion and a searchable HTML entity reference. | JavaScript |
| [**Unix Timestamp and Time Zone Converter**](https://libreutils.org/tools/timestamp-converter/) | Convert Unix timestamps and dates in any time zone, with a live clock and a world clock. | JavaScript |
| [**URL Parser and Builder**](https://libreutils.org/tools/url-parser/) | Split a URL into its parts, edit any of them live and manage query parameters in a table. | JavaScript |
| [**UUID / ULID Generator**](https://libreutils.org/tools/uuid-ulid/) | Generate UUID v4, v5 and v7 and ULIDs in bulk, then inspect and convert any UUID or ULID. | Web Crypto |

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
