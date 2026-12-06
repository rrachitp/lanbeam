# lanbeam

[![CI](https://github.com/rrachitp/lanbeam/actions/workflows/ci.yml/badge.svg)](https://github.com/rrachitp/lanbeam/actions/workflows/ci.yml)
![Go 1.26](https://img.shields.io/badge/Go-1.26-00ADD8)
![Wails 2](https://img.shields.io/badge/UI-Wails%202-DF0000)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

Encrypted file and text sharing between computers on the same network. No cloud, no account, no size limit.
lanbeam finds other devices automatically. You pair each one once by comparing a 6-digit code, and after that
you can drag files onto it. Everything is encrypted end to end, every file is checked with SHA-256, and a transfer
that gets interrupted resumes where it stopped.

| | Light | Dark |
|---|---|---|
| Nearby devices | ![Nearby, light](docs/screenshots/nearby-light.png) | ![Nearby, dark](docs/screenshots/nearby-dark.png) |
| Transfers | ![Transfers, light](docs/screenshots/transfers-light.png) | ![Transfers, dark](docs/screenshots/transfers-dark.png) |
| Pairing | ![Pairing, light](docs/screenshots/pairing-light.png) | ![Pairing, dark](docs/screenshots/pairing-dark.png) |
| Settings | ![Settings, light](docs/screenshots/settings-light.png) | ![Settings, dark](docs/screenshots/settings-dark.png) |

The screenshots are rendered from the app's real frontend with its built-in demo data
(`python tools/screenshots.py docs/screenshots`).

## Features

| Area | What you get |
|---|---|
| Discovery | Devices appear by themselves through mDNS (`_lanbeam._tcp`) plus a UDP broadcast beacon for networks that filter multicast; add a device by IP address when both are blocked |
| Pairing | One-time pairing: both screens show the same 6-digit code and both users confirm it. The code comes from a commit-then-reveal exchange tied to the encrypted session, so a man in the middle can't make the codes match |
| Encryption | Noise XX handshake (X25519, ChaCha20-Poly1305, BLAKE2s) with a long-term key per device; only paired devices can send you anything |
| Transfers | Files and whole folders, drag and drop onto a device, live speed and time left, cancel from either side, accept or decline each offer (or allow a device to skip the question) |
| Resume and integrity | Partial downloads are kept; resending the same files continues from where it stopped. SHA-256 of every file is checked before it is saved, and existing files are never overwritten |
| Clipboard | Send a text snippet or link to a paired device. Received text is only copied to your clipboard if you turn that on |
| Safe saving | Names from the other device are cleaned (no `..`, Windows reserved names, invisible or bidirectional characters, over-long names); files are written to a hidden partial folder first and only moved into place when complete |
| Appearance | Material You dynamic colour from Google's colour library: light, dark or system; 12 accents, a custom colour or your Windows accent; six palette styles; the title bar follows the theme |
| Accessibility | Contrast levels (follows Windows high contrast), reduced or no motion, text size 87.5–150%, bold focus ring, colour-blind-safe status colours, status always shown with an icon and a word, full keyboard use |
| CLI | `lanbeam-cli` pairs, sends, receives and lists devices from a terminal, sharing pairings with the app |

## Quick start (Windows)

Requires [Go](https://go.dev/dl/) (`winget install GoLang.Go`) and [Node.js](https://nodejs.org/) (`winget install OpenJS.NodeJS.LTS`).
The WebView2 runtime the window uses is already part of Windows 10 and 11.

```bat
setup.bat        :: installs the Wails build tool and builds build\bin\lanbeam.exe and lanbeam-cli.exe
run.bat          :: start lanbeam
build_exe.bat    :: optional: portable dist\lanbeam\ folder
```

The first time lanbeam runs, Windows asks whether to allow it through the firewall: allow it on **private**
networks. Then open lanbeam on the second computer, click **Pair** on its card, check that both screens show the
same code, and click **They match** on both.

Shortcuts: `Ctrl+1`–`Ctrl+5` switch pages, `Ctrl+T` toggles light/dark, `Ctrl+Enter` sends text.

## CLI

```bat
lanbeam-cli id                               :: this device's name and fingerprint
lanbeam-cli peers --seconds 5                :: devices found on the network
lanbeam-cli pair "Workshop desktop"          :: or a fingerprint prefix, or 192.168.1.24
lanbeam-cli send K3F2 photos\ report.pdf     :: files and folders to a paired device
lanbeam-cli text K3F2 "https://example.com"
lanbeam-cli receive --dir D:\Incoming        :: wait for files; add --yes to accept from paired devices
```

## Performance

Measured on a 2-vCPU cloud VM, with both ends on the same machine over loopback, so the CPU is the limit:

| Test | Result |
|---|---|
| `go test -bench Transfer ./internal/transfer` (256 MB file: encrypt, SHA-256 on both sides, write, fsync) | 250 MB/s |
| `lanbeam-cli send` of a 1 GB random file to `lanbeam-cli receive`, including pairing lookup and process start | 4.95 s (207 MB/s), SHA-256 of the saved file matches |

Both are faster than gigabit Ethernet (about 118 MB/s), so on a real network the network is the limit.

## Architecture

```mermaid
flowchart LR
    subgraph Frontend [Frontend · TypeScript, no framework]
        UI[Pages: Nearby, Transfers,<br/>Clipboard, Devices, Settings]
        TH[Theme: prefs → resolver →<br/>MCU tokens → CSS variables]
    end
    UI <-->|bound methods + state events| APP[app.go<br/>Wails bindings]
    APP --> N[node<br/>engine and state]
    CLI[lanbeam-cli] --> N
    N --> D[discovery<br/>mDNS + UDP beacon]
    N --> T[trust · settings · history<br/>atomic JSON files]
    N -->|TCP| S[secure<br/>Noise XX session]
    S --> P[pairing<br/>commit/reveal code]
    S --> X[transfer<br/>chunks, resume, SHA-256,<br/>safe paths]
    N --> ID[identity<br/>X25519 device key]
```

## Project structure

```
lanbeam/
├── main.go · app.go           # Wails app and the methods the UI calls
├── cmd/lanbeam-cli/           # terminal client
├── internal/
│   ├── identity/              # device key and fingerprints
│   ├── secure/                # Noise XX over TCP, framing
│   ├── pairing/               # 6-digit code exchange
│   ├── proto/                 # message types
│   ├── transfer/              # sending, receiving, resume, path safety
│   ├── discovery/             # mDNS and broadcast beacon
│   ├── node/                  # the engine: connections, offers, transfers, history
│   ├── trust/ · settings/     # paired devices and preferences
│   ├── osinfo/ · osopen/      # Windows theme signals, show in Explorer
│   └── atomicfile/ · testutil/
├── frontend/
│   ├── index.html             # strict CSP, no-flash theme loader
│   └── src/                   # api.ts, mock.ts (demo data), theme/, ui/, pages/
├── tools/screenshots.py       # renders docs/screenshots with Chrome
├── build/                     # app icon
├── setup.bat · run.bat · build_exe.bat
└── FUTURE_ADDONS.md · SECURITY.md · THIRD_PARTY_NOTICES.md · LICENSE
```

## Design notes

- **Noise instead of TLS.** Devices on a home network have no certificates, and self-signed TLS would come
  down to "trust on first use" anyway. Noise XX gives mutual authentication with plain public keys and a small
  audited library (`flynn/noise`), and its handshake hash is what the pairing code is bound to.
- **Pairing codes resist a man in the middle.** If each side simply showed a hash of the session, an attacker
  could try millions of keys until the two codes matched. So the side that starts commits to a random nonce
  first, the other side answers with its own nonce, and only then is the first nonce revealed. By the time the
  attacker learns enough to aim for a code, its choices are locked in, which leaves a one-in-a-million guess.
- **Discovery is only a hint.** Announcements aren't trusted. A device's ID is the hash of its public key, and
  every connection checks that the key it got matches the device it meant to reach.
- **Resume without hashing up front.** The sender doesn't hash a 20 GB file before starting. A partial download
  is identified by the sender's key plus the file's path, size and modification time. The receiver re-hashes what
  it already has, both sides hash the rest as it streams, and the hashes are compared at the end.
- **Wails over Electron.** The app is a single executable of under 10 MB that uses Windows' built-in WebView2, and the
  same Go engine powers the CLI and the tests. The frontend uses no framework because the UI is a handful of
  pages; it rebuilds lists from state snapshots and keeps keyboard focus across updates.
- **Real Material You colour.** The theme uses Google's `@material/material-color-utilities`. A test generates
  4,320 text/background pairs (16 seeds × light/dark × 3 contrast levels × 3 colour-vision modes × 15 role pairs)
  and checks that every one reaches 4.5:1 contrast.

## Development

```bash
cd frontend && npm ci && npm run lint && npm test && npm run build && cd ..
go test -race ./...                      # on Linux add -tags webkit2_41 (needs libwebkit2gtk-4.1-dev)
golangci-lint run ./...                  # golangci-lint v2, config in .golangci.yml
go test -run x -bench Transfer ./internal/transfer
wails dev                                # live-reloading app (go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1)
python tools/screenshots.py docs/screenshots
```

Opening `frontend/` with `npm run dev` in a normal browser runs the UI against demo data, which is handy for design
work. There are 41 Go tests and 13 frontend tests. CI runs lint, `govulncheck`, `npm audit` and the tests on
Windows and Ubuntu, and builds the app on both. Pushing a `v*` tag builds a Windows zip into a draft release.

Ideas for what to build next are in [FUTURE_ADDONS.md](FUTURE_ADDONS.md).

## Licence

MIT © rrachitp. Third-party components are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
