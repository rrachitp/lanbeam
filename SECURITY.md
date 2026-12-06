# Security

lanbeam accepts connections from the local network, so everything a peer sends is treated as untrusted.

## What protects you

- **Authentication and encryption.** Every connection uses the Noise XX handshake (X25519, ChaCha20-Poly1305,
  BLAKE2s). Each device has a long-term key stored in `%APPDATA%\lanbeam\device.key` (readable only by your user).
- **Pairing.** Nobody can send you files or text until you have paired. Pairing shows a 6-digit code on both
  devices; it is derived from the session and from nonces exchanged with a commit-then-reveal step, so an
  attacker in the middle cannot make both codes match except by a one-in-a-million guess. If the codes differ,
  cancel.
- **Identity checks.** A device's ID is the hash of its public key. lanbeam checks the key on every connection,
  so a device that announces someone else's name or ID cannot connect as them.
- **You decide what is saved.** Offers are shown with every file name and size and must be accepted, unless you
  turn on "Accept files without asking" for a specific paired device (or globally).
- **Safe file names.** Paths from the other device are rebuilt part by part. `..`, absolute paths, backslashes,
  Windows reserved names (`CON`, `NUL`, `COM1`, …), control and bidirectional-override characters are rejected
  or replaced, long names are shortened, and the final path is checked to be inside the download folder.
  Existing files are never overwritten (`name (1).ext` is used instead), and symbolic links are never followed
  when sending a folder.
- **Integrity.** Each file is checked against the sender's SHA-256 before it is moved out of the hidden partial
  folder. A mismatch discards the file.
- **Limits.** Messages are capped at 4 MB, offers at 10,000 files, text snippets at 64 KB, concurrent incoming
  connections at 8, pairing attempts at 4 at a time; handshakes and every wait have timeouts.
- **No silent clipboard writes.** Received text is shown in the app and is only copied to your clipboard if you
  turn that on.
- **Frontend hardening.** The UI never inserts peer-supplied text as HTML (enforced by an ESLint rule), and the
  page has a strict Content Security Policy that only allows the app's own scripts plus one hashed inline script.
- **Files are written atomically.** Settings, pairings and history are written to a temporary file and renamed.
- **Dependencies are checked** in CI with `govulncheck` and `npm audit`, and the Go toolchain is pinned to a patched
  release.

## Limits worth knowing

- Discovery (mDNS and the broadcast beacon) announces your device name and port to the local network. Turn off
  "Visible to nearby devices" to stop that; paired devices can still reach you by address.
- lanbeam trusts your operating system account: anyone who can read your `%APPDATA%\lanbeam` folder can copy
  your device key.

Please report vulnerabilities privately through GitHub's "Report a vulnerability" on this repository.
