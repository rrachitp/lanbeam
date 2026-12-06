import type { Peer, State } from "../api";
import { button, chip, emptyState, h, icon, patch } from "../ui/dom";
import { ago } from "../ui/format";
import type { Ctx, Page } from "../ui/shell";
import { avatar, card, pageHeader } from "./common";

export function nearbyPage(ctx: Ctx): Page {
  const selfBox = h("div", { class: "self-strip" });
  const grid = h("div", { class: "device-grid", role: "list" });
  const address = h("input", { type: "text", class: "input", placeholder: "192.168.1.20 or 192.168.1.20:47613", "aria-label": "Device address", spellcheck: "false", maxlength: 120 });
  const addBtn = button("Add", () => void add(), { icon: "add", kind: "outlined" });
  address.addEventListener("keydown", (ev) => {
    if (ev.key === "Enter") void add();
  });
  async function add() {
    const value = address.value.trim();
    if (!value) return;
    addBtn.disabled = true;
    await ctx.run(async () => {
      const p = await ctx.api.addByAddress(value);
      address.value = "";
      ctx.toast(`Found ${p.name}.`);
    });
    addBtn.disabled = false;
  }
  const manual = card(
    "Not listed?",
    h("p", { class: "hint" }, "Some networks block discovery. Enter the other device's address, shown at the top of its Nearby page."),
    h("div", { class: "inline-form" }, address, addBtn),
  );
  const el = h("div", { class: "page", "aria-labelledby": "h-nearby" },
    pageHeader("Nearby", "Devices on your network that are running lanbeam. Drop files on a paired device to send them."),
    selfBox, grid, manual);

  function peerCard(p: Peer): HTMLElement {
    const status = h("div", { class: "chips" },
      p.trusted ? chip("Paired", "primary", "lock") : chip("Not paired", "neutral", "link"),
      p.online ? chip("Online", "success", "check") : chip(`Seen ${ago(p.lastSeen)}`, "neutral", "history"));
    const actions = h("div", { class: "card-actions" });
    if (p.trusted && p.online) {
      actions.append(
        button("Send files", () => void ctx.run(() => ctx.api.pickAndSend(p.id, false)), { kind: "filled", icon: "send", key: `files-${p.id}` }),
        button("Folder", () => void ctx.run(() => ctx.api.pickAndSend(p.id, true)), { icon: "folder", key: `folder-${p.id}` }),
        button("Text", () => ctx.navigate("clipboard", p.id), { kind: "text", icon: "clipboard", key: `text-${p.id}` }),
      );
    } else if (!p.trusted && p.online) {
      actions.append(button("Pair", () => void ctx.run(() => ctx.api.pair(p.id)), { kind: "filled", icon: "link", key: `pair-${p.id}` }));
      actions.append(h("span", { class: "hint" }, "Pair once to send files securely."));
    } else {
      actions.append(h("span", { class: "hint" }, "Open lanbeam on this device to send to it."));
    }
    const c = h("article", { class: `device-card${p.online ? "" : " offline"}`, role: "listitem", "data-drop-peer": p.trusted && p.online ? p.id : null, "aria-label": p.name },
      h("div", { class: "device-head" }, avatar(p.name, p.id, ctx.theme.dark, 44), h("div", { class: "device-names" }, h("div", { class: "device-name" }, p.name), h("div", { class: "mono hint" }, p.fingerprint))),
      status, actions,
      p.trusted && p.online ? h("div", { class: "drop-hint" }, icon("download", 18), "Drop to send") : null);
    if (p.trusted && p.online) c.style.setProperty("--wails-drop-target", "drop");
    return c;
  }

  function update(s: State) {
    const visible = s.settings.discoverable;
    patch(selfBox,
      avatar(s.self.name, s.self.id, ctx.theme.dark, 36),
      h("div", { class: "self-text" },
        h("div", { class: "self-name" }, `This device: ${s.self.name}`),
        h("div", { class: "hint" }, h("span", { class: "mono" }, s.self.fingerprint), ` · ${(s.self.addrs ?? []).join(", ") || "no network"} · port ${s.self.port}`)),
      visible ? chip("Visible", "success", "wifi") : chip("Hidden", "warning", "warning"),
      chip("End-to-end encrypted", "neutral", "lock"));
    const peers = s.peers ?? [];
    if (peers.length === 0) {
      patch(grid, emptyState("nearby", "Looking for devices…", "Open lanbeam on another computer on the same network. It appears here within a few seconds."));
    } else {
      patch(grid, ...peers.map(peerCard));
    }
  }

  return { id: "nearby", label: "Nearby", icon: "nearby", el, update };
}
