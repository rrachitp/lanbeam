import type { Backend, Peer, Settings, State, TextItem, Transfer } from "./api";
import type { OsSignals } from "./theme/theme";

const MB = 1024 * 1024;
const ago = (s: number) => new Date(Date.now() - s * 1000).toISOString();

/** A self-contained backend with sample data, used in a plain browser and for screenshots. */
export function demoBackend(scene: string | null): Backend {
  const listeners: Array<(s: State) => void> = [];
  const peers: Peer[] = [
    { id: "K3F29QXA7MBD2HTR", name: "Workshop desktop", fingerprint: "K3F2-9QXA-7MBD-2HTR", addrs: ["192.168.1.24"], port: 47613, online: true, trusted: true, autoAccept: true, lastSeen: ago(2), pairedAt: ago(86400 * 12) },
    { id: "P8LM4ZC6WN2EYT7Q", name: "Meera's laptop", fingerprint: "P8LM-4ZC6-WN2E-YT7Q", addrs: ["192.168.1.31"], port: 47613, online: true, trusted: false, autoAccept: false, lastSeen: ago(1), pairedAt: "0001-01-01T00:00:00Z" },
    { id: "B7RT2KXH9VD3MA6N", name: "Living room PC", fingerprint: "B7RT-2KXH-9VD3-MA6N", addrs: ["192.168.1.40"], port: 47613, online: true, trusted: true, autoAccept: false, lastSeen: ago(4), pairedAt: ago(86400 * 40) },
    { id: "H4QW8ZP2LC7XKT5R", name: "Office laptop", fingerprint: "H4QW-8ZP2-LC7X-KT5R", addrs: ["192.168.1.57"], port: 47613, online: false, trusted: true, autoAccept: false, lastSeen: ago(3600 * 5), pairedAt: ago(86400 * 3) },
  ];
  const photos = Array.from({ length: 6 }, (_, i) => ({ path: `Holiday 2026/IMG_20${41 + i}.jpg`, size: (3.2 + i * 0.4) * MB }));
  const transfers: Transfer[] = [
    { id: "t1", peerId: "K3F29QXA7MBD2HTR", peerName: "Workshop desktop", outgoing: true, files: photos, fileCount: 128, totalBytes: 2.41 * 1024 * MB, doneBytes: 1.47 * 1024 * MB, resumedFrom: 0, state: "active", startedAt: ago(22), bytesPerSec: 92 * MB, resumable: false },
    { id: "t2", peerId: "B7RT2KXH9VD3MA6N", peerName: "Living room PC", outgoing: false, files: [{ path: "Quarterly report.pdf", size: 4.6 * MB }, { path: "Budget 2027.xlsx", size: 0.8 * MB }], fileCount: 2, totalBytes: 5.4 * MB, doneBytes: 5.4 * MB, resumedFrom: 0, state: "done", startedAt: ago(1500), finishedAt: ago(1498), bytesPerSec: 0, saved: ["Quarterly report.pdf", "Budget 2027.xlsx"], folder: "C:\\Users\\you\\Downloads\\lanbeam", resumable: false },
    { id: "t3", peerId: "H4QW8ZP2LC7XKT5R", peerName: "Office laptop", outgoing: true, files: [{ path: "Project video final.mp4", size: 3.9 * 1024 * MB }], fileCount: 1, totalBytes: 3.9 * 1024 * MB, doneBytes: 1.2 * 1024 * MB, resumedFrom: 0, state: "failed", error: "Connection lost: the other device went to sleep.", startedAt: ago(7200), finishedAt: ago(7000), bytesPerSec: 0, resumable: true },
    { id: "t4", peerId: "B7RT2KXH9VD3MA6N", peerName: "Living room PC", outgoing: true, files: [{ path: "setup-tools.zip", size: 48 * MB }], fileCount: 1, totalBytes: 48 * MB, doneBytes: 0, resumedFrom: 0, state: "declined", error: "Declined on Living room PC.", startedAt: ago(86400), finishedAt: ago(86390), bytesPerSec: 0, resumable: false },
  ];
  const texts: TextItem[] = [
    { id: "x1", peerId: "B7RT2KXH9VD3MA6N", peerName: "Living room PC", text: "Wi-Fi for guests: Garden-Guest / pass in the drawer", at: ago(300), incoming: true },
    { id: "x2", peerId: "K3F29QXA7MBD2HTR", peerName: "Workshop desktop", text: "https://example.com/specs/laser-cutter-settings", at: ago(5400), incoming: false },
  ];
  const settings: Settings = { deviceName: "Studio PC", downloadDir: "C:\\Users\\you\\Downloads\\lanbeam", port: 47613, discoverable: true, askBeforeSaving: true, copyTextToClipboard: false };
  const state: State = {
    self: { id: "G35D23MF2W7KLUPT", fingerprint: "G35D-23MF-2W7K-LUPT", name: settings.deviceName, port: 47613, addrs: ["192.168.1.18"] },
    peers, transfers, texts, settings, notices: [],
    pairings: scene === "pairing" ? [{ id: "p1", peerId: "P8LM4ZC6WN2EYT7Q", peerName: "Meera's laptop", fingerprint: "P8LM-4ZC6-WN2E-YT7Q", code: "738 101", incoming: true, state: "confirm" }] : [],
  };
  if (scene === "offer") {
    transfers.unshift({ id: "t0", peerId: "B7RT2KXH9VD3MA6N", peerName: "Living room PC", outgoing: false, files: [{ path: "Scans/Passport.pdf", size: 2.1 * MB }, { path: "Scans/Lease agreement.pdf", size: 5.7 * MB }, { path: "Scans/Receipt 0412.png", size: 1.3 * MB }], fileCount: 3, totalBytes: 9.1 * MB, doneBytes: 0, resumedFrom: 0, state: "offer", startedAt: ago(3), bytesPerSec: 0, folder: settings.downloadDir, resumable: false });
  }
  if (scene === "empty") {
    state.peers = [];
    state.transfers = [];
    state.texts = [];
  }
  const emit = () => listeners.forEach((cb) => cb(structuredClone(state)));
  const transfer = (id: string) => transfers.find((t) => t.id === id);
  const ok = async () => { emit(); };
  const os: OsSignals = { dark: matchMedia("(prefers-color-scheme: dark)").matches, accent: "#0078D4", highContrast: false, reducedMotion: matchMedia("(prefers-reduced-motion: reduce)").matches };
  return {
    info: async () => ({ version: "0.1.0", platform: "demo", demo: true }),
    state: async () => structuredClone(state),
    osSignals: async () => os,
    onState: (cb) => listeners.push(cb),
    onText: () => undefined,
    onFilesDropped: () => undefined,
    pickAndSend: async () => { throw new Error("Demo mode: file sending needs the desktop app."); },
    sendPaths: async () => { throw new Error("Demo mode: file sending needs the desktop app."); },
    sendText: async (peerId, text) => {
      const p = peers.find((x) => x.id === peerId);
      texts.unshift({ id: String(Math.random()), peerId, peerName: p?.name ?? "", text, at: new Date().toISOString(), incoming: false });
      emit();
    },
    readClipboard: async () => "",
    copyText: async (t) => { await navigator.clipboard?.writeText(t).catch(() => undefined); },
    pair: async (peerId) => {
      const p = peers.find((x) => x.id === peerId);
      state.pairings = [{ id: "p2", peerId, peerName: p?.name ?? "", fingerprint: p?.fingerprint ?? "", code: "204 961", incoming: false, state: "confirm" }];
      emit();
    },
    confirmPairing: async (id, accept) => {
      const p = state.pairings?.find((x) => x.id === id);
      if (p) {
        p.state = accept ? "done" : "failed";
        p.error = accept ? undefined : "You cancelled pairing.";
        const peer = peers.find((x) => x.id === p.peerId);
        if (peer && accept) { peer.trusted = true; peer.pairedAt = new Date().toISOString(); }
      }
      emit();
    },
    dismissPairing: async (id) => { state.pairings = (state.pairings ?? []).filter((p) => p.id !== id); emit(); },
    addByAddress: async () => { throw new Error("Demo mode: no network access."); },
    respond: async (id, accept) => {
      const t = transfer(id);
      if (t) { t.state = accept ? "done" : "declined"; t.doneBytes = accept ? t.totalBytes : 0; t.saved = accept ? t.files.map((f) => f.path) : undefined; }
      return ok();
    },
    cancel: async (id) => { const t = transfer(id); if (t) { t.state = "canceled"; t.error = "You cancelled this transfer."; t.resumable = t.outgoing; } return ok(); },
    resume: async (id) => { const t = transfer(id); if (t) { t.state = "active"; t.error = undefined; t.bytesPerSec = 88 * MB; } return ok(); },
    forget: async (id) => { const p = peers.find((x) => x.id === id); if (p) p.trusted = false; return ok(); },
    setAutoAccept: async (id, on) => { const p = peers.find((x) => x.id === id); if (p) p.autoAccept = on; return ok(); },
    renameDevice: async (id, name) => { const p = peers.find((x) => x.id === id); if (p) p.name = name; return ok(); },
    saveSettings: async (s) => { Object.assign(settings, s); state.self.name = s.deviceName; emit(); return settings; },
    saveAppearance: async () => undefined,
    pickDownloadDir: async () => "",
    openFolder: async () => undefined,
    openDownloads: async () => undefined,
    clearHistory: async () => { state.transfers = transfers.filter((t) => t.state === "active" || t.state === "offer"); state.texts = []; emit(); },
    clearPartials: async () => 0,
    dismissNotice: async () => undefined,
    setTitleBarTheme: async () => undefined,
  };
}
