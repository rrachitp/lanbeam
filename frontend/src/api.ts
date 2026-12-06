import type { OsSignals } from "./theme/theme";

export interface Self { id: string; fingerprint: string; name: string; port: number; addrs: string[] }
export interface Peer {
  id: string; name: string; fingerprint: string; addrs: string[]; port: number;
  online: boolean; trusted: boolean; autoAccept: boolean; lastSeen: string; pairedAt: string;
}
export interface FileView { path: string; size: number }
export type TransferState = "waiting" | "offer" | "active" | "done" | "declined" | "canceled" | "failed";
export interface Transfer {
  id: string; peerId: string; peerName: string; outgoing: boolean; files: FileView[]; fileCount: number;
  totalBytes: number; doneBytes: number; resumedFrom: number; state: TransferState; error?: string;
  startedAt: string; finishedAt?: string; bytesPerSec: number; saved?: string[]; folder?: string; resumable: boolean;
}
export type PairState = "exchanging" | "confirm" | "waiting" | "done" | "failed";
export interface Pairing { id: string; peerId: string; peerName: string; fingerprint: string; code: string; incoming: boolean; state: PairState; error?: string }
export interface TextItem { id: string; peerId: string; peerName: string; text: string; at: string; incoming: boolean }
export interface Settings {
  deviceName: string; downloadDir: string; port: number; discoverable: boolean;
  askBeforeSaving: boolean; copyTextToClipboard: boolean; appearance?: unknown;
}
export interface State {
  self: Self; peers: Peer[] | null; transfers: Transfer[] | null; pairings: Pairing[] | null;
  texts: TextItem[] | null; settings: Settings; notices: string[] | null;
}
export interface AppInfo { version: string; platform: string; demo: boolean; error?: string }

export interface Backend {
  info(): Promise<AppInfo>;
  state(): Promise<State>;
  osSignals(): Promise<OsSignals>;
  onState(cb: (s: State) => void): void;
  onText(cb: (t: TextItem) => void): void;
  onFilesDropped(cb: (x: number, y: number, paths: string[]) => void): void;
  pickAndSend(peerId: string, folder: boolean): Promise<string>;
  sendPaths(peerId: string, paths: string[]): Promise<string>;
  sendText(peerId: string, text: string): Promise<void>;
  readClipboard(): Promise<string>;
  copyText(text: string): Promise<void>;
  pair(peerId: string): Promise<void>;
  confirmPairing(id: string, ok: boolean): Promise<void>;
  dismissPairing(id: string): Promise<void>;
  addByAddress(address: string): Promise<Peer>;
  respond(id: string, accept: boolean): Promise<void>;
  cancel(id: string): Promise<void>;
  resume(id: string): Promise<void>;
  forget(id: string): Promise<void>;
  setAutoAccept(id: string, on: boolean): Promise<void>;
  renameDevice(id: string, name: string): Promise<void>;
  saveSettings(s: Settings): Promise<Settings>;
  saveAppearance(json: string): Promise<void>;
  pickDownloadDir(): Promise<string>;
  openFolder(transferId: string): Promise<void>;
  openDownloads(): Promise<void>;
  clearHistory(): Promise<void>;
  clearPartials(): Promise<number>;
  dismissNotice(i: number): Promise<void>;
  setTitleBarTheme(dark: boolean): Promise<void>;
}

type GoApp = Record<string, (...args: unknown[]) => Promise<unknown>>;
interface WailsWindow {
  go?: { main?: { App?: GoApp } };
  runtime?: {
    EventsOn(name: string, cb: (...args: unknown[]) => void): void;
    OnFileDrop(cb: (x: number, y: number, paths: string[]) => void, useDropTarget: boolean): void;
  };
}

export function wailsBackend(): Backend | null {
  const w = window as unknown as WailsWindow;
  const app = w.go?.main?.App;
  const rt = w.runtime;
  if (!app || !rt) return null;
  const call = <T,>(name: string, ...args: unknown[]) => app[name](...args) as Promise<T>;
  return {
    info: () => call("Info"),
    state: () => call("GetState"),
    osSignals: () => call("GetOSSignals"),
    onState: (cb) => rt.EventsOn("state", (s) => cb(s as State)),
    onText: (cb) => rt.EventsOn("text", (t) => cb(t as TextItem)),
    onFilesDropped: (cb) => rt.OnFileDrop(cb, true),
    pickAndSend: (p, f) => call("PickAndSend", p, f),
    sendPaths: (p, paths) => call("SendPaths", p, paths),
    sendText: (p, t) => call("SendText", p, t),
    readClipboard: () => call("ReadClipboard"),
    copyText: (t) => call("CopyText", t),
    pair: (p) => call("Pair", p),
    confirmPairing: (id, ok) => call("ConfirmPairing", id, ok),
    dismissPairing: (id) => call("DismissPairing", id),
    addByAddress: (a) => call("AddByAddress", a),
    respond: (id, a) => call("Respond", id, a),
    cancel: (id) => call("Cancel", id),
    resume: (id) => call("Resume", id),
    forget: (id) => call("Forget", id),
    setAutoAccept: (id, on) => call("SetAutoAccept", id, on),
    renameDevice: (id, n) => call("RenameDevice", id, n),
    saveSettings: (s) => call("SaveSettings", s),
    saveAppearance: (j) => call("SaveAppearance", j),
    pickDownloadDir: () => call("PickDownloadDir"),
    openFolder: (id) => call("OpenFolder", id),
    openDownloads: () => call("OpenDownloads"),
    clearHistory: () => call("ClearHistory"),
    clearPartials: () => call("ClearPartials"),
    dismissNotice: (i) => call("DismissNotice", i),
    setTitleBarTheme: (d) => call("SetTitleBarTheme", d),
  };
}

export function errorText(e: unknown): string {
  if (e instanceof Error) return e.message;
  if (typeof e === "string") return e;
  return "Something went wrong.";
}
