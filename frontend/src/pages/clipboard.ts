import type { State, TextItem } from "../api";
import { button, emptyState, h, icon, patch } from "../ui/dom";
import { ago } from "../ui/format";
import type { Ctx, Page } from "../ui/shell";
import { card, pageHeader } from "./common";

const MAX = 64 * 1024;

export function clipboardPage(ctx: Ctx): Page {
  const target = h("select", { class: "input", "aria-label": "Send to" });
  const text = h("textarea", { class: "input textarea", rows: 5, placeholder: "Type or paste text, a link or a code…", "aria-label": "Text to send", spellcheck: "true" });
  const count = h("span", { class: "hint" }, "");
  const send = button("Send", () => void doSend(), { kind: "filled", icon: "send" });
  const paste = button("Paste", () => void ctx.run(async () => {
    text.value = (await ctx.api.readClipboard()).slice(0, MAX);
    updateCount();
    text.focus();
  }), { kind: "outlined", icon: "paste" });
  const history = h("div", { class: "list" });
  const updateCount = () => {
    const n = new TextEncoder().encode(text.value).length;
    count.textContent = n > MAX ? `Too long: ${Math.ceil(n / 1024)} KB of 64 KB` : `${text.value.length.toLocaleString()} characters`;
    count.classList.toggle("error-text", n > MAX);
    send.disabled = n === 0 || n > MAX || !target.value;
  };
  text.addEventListener("input", updateCount);
  text.addEventListener("keydown", (ev) => {
    if (ev.key === "Enter" && (ev.ctrlKey || ev.metaKey)) {
      ev.preventDefault();
      void doSend();
    }
  });
  target.addEventListener("change", updateCount);
  async function doSend() {
    if (send.disabled) return;
    send.disabled = true;
    const value = text.value;
    await ctx.run(async () => {
      await ctx.api.sendText(target.value, value);
      text.value = "";
    }, "Text sent.");
    updateCount();
  }
  const compose = card("Send text",
    h("div", { class: "field" }, h("label", { class: "label" }, "To"), target),
    text,
    h("div", { class: "compose-foot" }, count, h("span", { class: "grow" }), h("span", { class: "hint kbd-hint" }, "Ctrl+Enter to send"), paste, send));
  const el = h("div", { class: "page", "aria-labelledby": "h-clipboard" },
    pageHeader("Clipboard", "Send a snippet of text to a paired device. Received text is never copied unless you ask."),
    compose, h("section", { class: "section" }, h("h2", { class: "section-title" }, "Recent"), history));

  function item(t: TextItem): HTMLElement {
    return h("article", { class: "row-card text-item" },
      h("div", { class: "row-icon" }, icon(t.incoming ? "download" : "upload", 22)),
      h("div", { class: "row-body" },
        h("div", { class: "row-meta" }, h("strong", {}, t.incoming ? `From ${t.peerName}` : `To ${t.peerName}`), h("span", { class: "hint" }, ago(t.at))),
        h("div", { class: "snippet" }, t.text)),
      h("div", { class: "row-actions" }, button("Copy", () => void ctx.run(() => ctx.api.copyText(t.text), "Copied."), { kind: "tonal", icon: "copy", key: `copy-${t.id}` })));
  }

  function update(s: State) {
    const peers = (s.peers ?? []).filter((p) => p.trusted);
    const previous = ctx.preferredPeer ?? target.value;
    ctx.preferredPeer = undefined;
    const options = peers.length
      ? peers.map((p) => h("option", { value: p.id, selected: p.id === previous }, p.online ? p.name : `${p.name} (offline)`))
      : [h("option", { value: "" }, "No paired devices yet")];
    if (document.activeElement !== target) patch(target, ...options);
    if (!target.value && peers.length) target.value = (peers.find((p) => p.online) ?? peers[0]).id;
    updateCount();
    const texts = s.texts ?? [];
    patch(history, ...(texts.length ? texts.map(item) : [emptyState("clipboard", "Nothing yet", "Text you send or receive this session appears here. It is not saved to disk.")]));
  }

  return { id: "clipboard", label: "Clipboard", icon: "clipboard", el, update };
}
