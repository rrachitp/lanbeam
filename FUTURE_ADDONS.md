# Future add-ons

A backlog of improvements, written so a contributor (human or AI) can pick one up without extra context.
Each item says why it matters, where the code goes, a suggested approach, and how to tell it's done.

## How to work on this repo

1. Read `README.md` (architecture, design notes), then `internal/node/node.go`, `internal/node/send.go`,
   `internal/transfer/receive.go` and `frontend/src/api.ts`.
2. Layering: `internal/*` never imports Wails. `app.go` is a thin layer that turns UI calls into `node.Node`
   methods. The UI only learns about changes through `node.State` snapshots (`Snapshot()`, pushed as the `state`
   event, at most every 100 ms). New UI data therefore means: a field in `internal/node/types.go`, filled in
   `Snapshot()`, mirrored in `frontend/src/api.ts`, with sample data in `frontend/src/mock.ts`.
3. Protocol changes: add message types at the end of `internal/proto/proto.go`. A breaking change bumps
   `proto.Version`; peers with another version get a clear "update lanbeam on both" error.
4. Definition of done for every item:
   - `go test -race ./...` (on Linux with `-tags webkit2_41`), `golangci-lint run ./...`, and in `frontend/`
     `npm run lint && npm test && npm run build` are all clean.
   - New engine behaviour has a test in `internal/node/node_test.go` that runs two nodes over loopback.
   - UI uses only theme variables (`var(--primary)` and so on), builds DOM with `h()` (never `innerHTML`), keeps statuses
     as icon plus word, and works with the keyboard.
   - Screenshots regenerated with `python tools/screenshots.py docs/screenshots` and checked with
     `--size 1280x820` and `--size 900x640` for overlap or clipping.
   - README feature table updated; any number in it comes from an actual run; item moved to "Done" here.
5. Security rules: everything from a peer is untrusted. Validate sizes and counts before allocating, run every
   path through `transfer.SafeRelPath` and `within`, never overwrite, never run or open received files
   automatically, keep received text off the clipboard unless the user opted in, and keep new network features
   behind pairing.

Priorities: **P1** next release, **P2** soon, **P3** later.

---

## P1

### F1. Free-space check before accepting
- **Why:** a large offer fails halfway when the disk fills up.
- **Where:** `internal/transfer/diskfree_windows.go` (`windows.GetDiskFreeSpaceEx`), `diskfree_unix.go`
  (`unix.Statfs`), `node.receiveOffer`, `TransferView.FreeBytes`, offer dialog in `frontend/src/main.ts`.
- **Approach:** after `NewPlan`, compare `plan.Total - plan.Have` with free space on the download volume plus
  a 1% / 200 MB margin. Show free space in the offer dialog. If there's not enough, disable Accept and say how much is
  missing, or decline automatically when auto-accept is on.
- **Done when:** a unit test fakes the free-space function; the dialog shows "needs 3.2 GB, 1.1 GB free".

### F2. System tray, notifications and start with Windows
- **Why:** lanbeam must be running to receive; users want it in the tray, not as an open window.
- **Where:** Wails v2 has no tray API, so either move to Wails v3 (which has `SystemTray`), or use
  `github.com/getlantern/systray` in a separate goroutine. Notifications go through Windows toast notifications
  (`github.com/go-toast/toast` or WinRT via `go-ole`). Settings: "Start with Windows" writes
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\lanbeam` (quoted exe path with a `--minimized` flag).
- **Done when:** closing the window hides it to the tray (setting), incoming offers raise a notification with
  Accept / Open buttons, and the Run entry is created and removed cleanly.

### F3. Parallel streams for many small files
- **Why:** one file at a time over one connection is slow for thousands of small files (latency-bound).
- **Where:** `internal/transfer/send.go`, `receive.go`, protocol `Chunk` already carries the file index.
- **Approach:** keep one connection, but let the sender interleave up to 4 files' chunks while the receiver keeps
  4 open part files keyed by index. Or batch files under 64 KB into a single message type `TSmallFiles`. Measure
  first with a benchmark of 5,000 × 4 KB files and keep the simpler option if it reaches 80% of the gain.
- **Done when:** the new benchmark improves by at least 3× and resume/integrity tests still pass.

### F4. Share sheet integration ("Send to lanbeam")
- **Where:** a `--send PATH...` command-line flag handled by `SingleInstanceLock.OnSecondInstanceLaunch` in
  `main.go` (the running instance gets the args) plus an Explorer context menu entry
  (`HKCU\Software\Classes\*\shell\lanbeam` and `Directory\shell\lanbeam`) added from Settings.
- **Done when:** right-click → "Send with lanbeam" opens a device picker in the running app.

## P2

### F5. QR-code pairing and pairing over the internet relay
- QR: show a QR code with `lanbeam://pair?addr=…&port=…&fp=…` so a phone (future app) or a camera-equipped PC can
  connect without typing an address. Generate it in Go (`github.com/skip2/go-qrcode`) or TS.
- Relay (optional, off by default): rendezvous through a small self-hosted relay so devices on different networks can
  connect; the Noise session stays end-to-end, so the relay only sees ciphertext. Needs its own threat model section.

### F6. Transfer queue and bandwidth limit
- **Where:** `node` (a per-peer queue so a second send waits instead of opening another connection), Settings
  (limit in MB/s), `transfer.Send` (a token bucket around `WriteMessage`).
- **Done when:** a test with a 10 MB/s limit takes 1.0 ± 0.15 s for 10 MB.

### F7. Compression for compressible files
- zstd (`github.com/klauspost/compress/zstd`) per chunk when the offer says `compress: true`; skip for extensions
  that are already compressed (jpg, mp4, zip, …) and when a sampled chunk doesn't shrink by 10%. Hash the
  uncompressed data, so integrity stays the same. Cap decompressed chunk size to prevent decompression bombs.

### F8. Synced folders (one-way mirror)
- Pick a folder and a paired device; lanbeam watches it (`fsnotify`) and sends new or changed files. Deletions
  are not propagated in v1. Conflicts follow the existing no-overwrite rule.

### F9. Linux and macOS builds
- The engine is portable already. Add `wails build` for macOS (universal) and Linux (AppImage) in `release.yml`,
  replace Windows-only wording in the UI with platform-aware text, and read the GNOME/KDE accent colour in
  `internal/osinfo` (`gsettings get org.gnome.desktop.interface accent-color`).

## P3

### F10. Key rotation and device revocation broadcast
- Let a user regenerate their device key ("Reset identity"), which forgets all pairings locally and tells
  online paired devices to drop the old key (a signed `TRevoke` message).

### F11. Per-device download folders and file-type rules
- Paired-device settings: save to a different folder, auto-accept only images or documents, or never accept executables
  (`.exe`, `.msi`, `.bat`, `.ps1`, `.lnk`, `.scr`).

### F12. Glass surfaces
- The theming guide's frosted surface option for the nav rail and dialogs (Windows 11 Mica via
  `windows.Options{BackdropType: windows.Mica}` with a transparent webview), always with the solid fallback and
  forced off by "reduce transparency" and high contrast.

---

## Done
- 0.1.0: discovery (mDNS + beacon), pairing with commit/reveal codes, Noise XX sessions, file/folder transfer
  with resume and SHA-256, text snippets, transfer history, Material You theming with accessibility options,
  CLI, CI with vulnerability checks.
