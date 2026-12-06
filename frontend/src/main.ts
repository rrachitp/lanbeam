import "./styles.css";
import { errorText, wailsBackend, type Backend, type Pairing, type State, type Transfer } from "./api";
import { demoBackend } from "./mock";
import { avatar } from "./pages/common";
import { clipboardPage } from "./pages/clipboard";
import { devicesPage } from "./pages/devices";
import { nearbyPage } from "./pages/nearby";
import { settingsPage } from "./pages/settings";
import { transfersPage } from "./pages/transfers";
import { button, h, icon } from "./ui/dom";
import { bytes, plural } from "./ui/format";
import { ThemeController, Toaster, buildShell, openDialog, runAction, type Ctx, type Page } from "./ui/shell";

async function boot() {
  const params = new URLSearchParams(location.search);
  const api: Backend = wailsBackend() ?? demoBackend(params.get("scene"));
  const [info, state, os] = await Promise.all([api.info(), api.state(), api.osSignals()]);
  const toaster = new Toaster();
  const theme = new ThemeController(api, state.settings.appearance, os);
  const dialogRoot = { close: null as null | (() => void), key: "" };
  const hidden = new Set<string>();

  const ctx: Ctx = {
    api, info, state, theme,
    toast: (m, k, a) => toaster.show(m, k, a),
    run: (action, success) => runAction(toaster, action, success),
    confirm: (title, body, ok, danger) => new Promise((resolve) => {
      const done = (v: boolean) => { close(); resolve(v); };
      const content = h("div", {},
        h("h2", { id: "confirm-title", class: "dialog-title" }, title),
        h("p", { class: "dialog-body" }, body),
        h("div", { class: "dialog-actions" }, button("Cancel", () => done(false), { kind: "text" }), button(ok, () => done(true), { kind: danger ? "danger" : "filled" })));
      const close = openDialog(content, () => done(false), "confirm-title");
    }),
    navigate: (id, peerId) => { ctx.preferredPeer = peerId; shell.select(id); render(ctx.state); },
  };

  const pages: Page[] = [nearbyPage(ctx), transfersPage(ctx), clipboardPage(ctx), devicesPage(ctx), settingsPage(ctx)];
  const shell = buildShell(ctx, pages);
  document.body.replaceChildren(shell.root, toaster.el);
  if (info.demo) shell.root.querySelector(".rail-spacer")?.after(h("div", { class: "demo-badge", title: "Sample data: open the desktop app to use the network" }, "Demo"));
  if (info.error) toaster.show(`lanbeam could not start networking: ${info.error}`, "error");
  shell.select(params.get("page") ?? "nearby");

  let seenNotices = 0;
  function render(s: State) {
    ctx.state = s;
    for (const p of pages) p.update(s);
    const notices = s.notices ?? [];
    for (let i = seenNotices; i < notices.length; i++) toaster.show(notices[i], notices[i].includes("failed") ? "error" : "info");
    seenNotices = notices.length;
    showDialogs(s);
  }

  function showDialogs(s: State) {
    const pairing = (s.pairings ?? []).find((p) => !hidden.has(p.id) && p.state !== "exchanging");
    const offer = (s.transfers ?? []).find((t) => t.state === "offer" && !hidden.has(t.id));
    let key = "";
    let content: HTMLElement | null = null;
    let onEscape = () => undefined as void;
    if (pairing) {
      key = `pair-${pairing.id}-${pairing.state}`;
      if (pairing.state === "done") {
        hidden.add(pairing.id);
        toaster.show(`Paired with ${pairing.peerName}. You can now send files both ways.`);
        void api.dismissPairing(pairing.id);
        key = "";
      } else {
        content = pairingDialog(pairing);
        onEscape = () => {
          if (pairing.state === "confirm") void ctx.run(() => api.confirmPairing(pairing.id, false));
          else { hidden.add(pairing.id); void api.dismissPairing(pairing.id); }
          closeDialog();
        };
      }
    } else if (offer) {
      key = `offer-${offer.id}`;
      content = offerDialog(offer);
      onEscape = () => { hidden.add(offer.id); closeDialog(); };
    }
    if (key === dialogRoot.key) return;
    closeDialog();
    if (content) {
      dialogRoot.key = key;
      dialogRoot.close = openDialog(content, onEscape, "dialog-title");
    }
  }

  function closeDialog() {
    dialogRoot.close?.();
    dialogRoot.close = null;
    dialogRoot.key = "";
  }

  function pairingDialog(p: Pairing): HTMLElement {
    const head = h("div", { class: "dialog-head" }, avatar(p.peerName, p.peerId, theme.dark, 48), h("div", {}, h("h2", { id: "dialog-title", class: "dialog-title" }, p.incoming ? `${p.peerName} wants to pair` : `Pairing with ${p.peerName}`), h("div", { class: "mono hint" }, p.fingerprint)));
    if (p.state === "failed") {
      return h("div", {}, head, h("p", { class: "dialog-body" }, p.error ?? "Pairing did not finish."),
        h("div", { class: "dialog-actions" }, button("Close", () => { hidden.add(p.id); void api.dismissPairing(p.id); closeDialog(); }, { kind: "filled" })));
    }
    const waiting = p.state === "waiting";
    return h("div", {}, head,
      h("p", { class: "dialog-body" }, waiting ? `Waiting for ${p.peerName} to confirm the code…` : `Check that ${p.peerName} shows exactly this code. If it is different, someone may be listening in: choose "Codes differ".`),
      h("div", { class: "code", "aria-label": `Code ${p.code.split("").join(" ")}` }, p.code),
      h("div", { class: "dialog-actions" },
        button(waiting ? "Cancel" : "Codes differ", () => void ctx.run(() => api.confirmPairing(p.id, false)), { kind: "text" }),
        waiting ? null : button("They match", () => void ctx.run(() => api.confirmPairing(p.id, true)), { kind: "filled", icon: "check" })));
  }

  function offerDialog(t: Transfer): HTMLElement {
    const list = h("ul", { class: "file-list" }, ...t.files.slice(0, 6).map((f) => h("li", {}, icon("file", 18), h("span", { class: "file-name" }, f.path), h("span", { class: "hint" }, bytes(f.size)))));
    const more = t.fileCount > 6 ? h("div", { class: "hint" }, `and ${(t.fileCount - 6).toLocaleString()} more`) : null;
    return h("div", {},
      h("div", { class: "dialog-head" }, avatar(t.peerName, t.peerId, theme.dark, 48), h("div", {}, h("h2", { id: "dialog-title", class: "dialog-title" }, `${t.peerName} wants to send you ${plural(t.fileCount, "file")}`), h("div", { class: "hint" }, `${bytes(t.totalBytes)} · saved to ${t.folder ?? "your download folder"}`))),
      list, more,
      t.resumedFrom > 0 ? h("p", { class: "hint" }, `Continues an earlier transfer: ${bytes(t.resumedFrom)} is already here.`) : null,
      h("div", { class: "dialog-actions" },
        button("Later", () => { hidden.add(t.id); closeDialog(); }, { kind: "text" }),
        button("Decline", () => void ctx.run(() => api.respond(t.id, false)), { kind: "outlined" }),
        button("Accept", () => void ctx.run(() => api.respond(t.id, true)), { kind: "filled", icon: "check" })));
  }


  let pending: State | null = null;
  api.onState((s) => {
    if (!pending) requestAnimationFrame(() => { if (pending) render(pending); pending = null; });
    pending = s;
  });
  api.onText((t) => toaster.show(`Text from ${t.peerName}`, "info", { label: "Copy", run: () => void ctx.run(() => api.copyText(t.text), "Copied.") }));
  api.onFilesDropped((x, y, paths) => {
    const target = (document.elementFromPoint(x, y) as HTMLElement | null)?.closest<HTMLElement>("[data-drop-peer]");
    if (!target?.dataset.dropPeer) {
      toaster.show("Drop files on a paired, online device to send them.");
      return;
    }
    void ctx.run(() => api.sendPaths(target.dataset.dropPeer!, paths));
  });
  theme.onChange(() => render(ctx.state));
  render(state);
}

boot().catch((e) => {
  document.body.textContent = `lanbeam failed to start: ${errorText(e)}`;
});
