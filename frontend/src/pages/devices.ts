import type { Peer, State } from "../api";
import { button, chip, emptyState, h, iconButton, patch, toggle } from "../ui/dom";
import { ago } from "../ui/format";
import type { Ctx, Page } from "../ui/shell";
import { avatar, card, pageHeader } from "./common";

export function devicesPage(ctx: Ctx): Page {
  const list = h("div", { class: "list" });
  let editing = "";
  const about = card("How pairing keeps you safe",
    h("ul", { class: "bullets" },
      h("li", {}, "Every device has its own key. Pairing stores the other device's key, so nobody can pretend to be it later."),
      h("li", {}, "When you pair, both screens show the same 6-digit code. If the codes differ, someone is in the middle: cancel."),
      h("li", {}, "Files and text are encrypted end to end with the Noise protocol (X25519, ChaCha20-Poly1305) and checked with SHA-256."),
      h("li", {}, "Only paired devices can send you anything, and you are asked before files are saved unless you allow a device below.")));
  const el = h("div", { class: "page", "aria-labelledby": "h-paired-devices" },
    pageHeader("Paired devices", "Devices that can send you files and text."),
    list, about);

  function row(p: Peer): HTMLElement {
    const nameEl = editing === p.id ? nameEditor(p) : h("div", { class: "device-name" }, p.name);
    return h("article", { class: "row-card device-row" },
      avatar(p.name, p.id, ctx.theme.dark, 44),
      h("div", { class: "row-body" },
        h("div", { class: "row-title-line" }, nameEl, editing === p.id ? null : iconButton("edit", `Rename ${p.name}`, () => { editing = p.id; update(ctx.state); }, `ren-${p.id}`)),
        h("div", { class: "hint" }, h("span", { class: "mono" }, p.fingerprint), ` · paired ${ago(p.pairedAt)} · ${p.online ? "online now" : "last seen " + ago(p.lastSeen)}`),
        h("div", { class: "row-meta" }, p.online ? chip("Online", "success", "check") : chip("Offline", "neutral", "history")),
        toggle("Accept files without asking", p.autoAccept, (v) => void ctx.run(() => ctx.api.setAutoAccept(p.id, v)), "Files from this device are saved straight to your download folder.", `auto-${p.id}`)),
      h("div", { class: "row-actions" }, button("Forget", () => void forget(p), { kind: "outlined", icon: "delete", key: `forget-${p.id}` })));
  }

  function nameEditor(p: Peer): HTMLElement {
    const input = h("input", { class: "input", value: p.name, maxlength: 64, "aria-label": "Device name", "data-autofocus": "true" });
    const save = () => {
      editing = "";
      const v = input.value.trim();
      if (v && v !== p.name) void ctx.run(() => ctx.api.renameDevice(p.id, v));
      else update(ctx.state);
    };
    input.addEventListener("keydown", (ev) => {
      if (ev.key === "Enter") save();
      if (ev.key === "Escape") { editing = ""; update(ctx.state); }
    });
    input.addEventListener("blur", save);
    requestAnimationFrame(() => { input.focus(); input.select(); });
    return input;
  }

  async function forget(p: Peer) {
    const ok = await ctx.confirm(`Forget ${p.name}?`, "It will no longer be able to send you anything until you pair again.", "Forget", true);
    if (ok) await ctx.run(() => ctx.api.forget(p.id), `Forgot ${p.name}.`);
  }

  function update(s: State) {
    if (editing && list.contains(document.activeElement) && document.activeElement?.tagName === "INPUT") return;
    const paired = (s.peers ?? []).filter((p) => p.trusted);
    patch(list, ...(paired.length ? paired.map(row) : [emptyState("devices", "No paired devices", "Pair from the Nearby page. You only need to do it once per device.", button("Go to Nearby", () => ctx.navigate("nearby"), { kind: "tonal", icon: "nearby" }))]));
  }

  return { id: "devices", label: "Devices", icon: "devices", el, update };
}
