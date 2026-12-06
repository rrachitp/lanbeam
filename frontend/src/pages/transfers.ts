import type { State, Transfer } from "../api";
import { button, chip, emptyState, h, icon, patch } from "../ui/dom";
import { ago, bytes, duration, transferTitle } from "../ui/format";
import type { Ctx, Page } from "../ui/shell";
import { pageHeader } from "./common";

const ACTIVE = new Set(["offer", "waiting", "active"]);

export function statusChip(t: Transfer): HTMLElement {
  switch (t.state) {
    case "offer": return chip("Waiting for you", "warning", "info");
    case "waiting": return chip("Waiting for answer", "neutral", "history");
    case "active": return chip(t.outgoing ? "Sending" : "Receiving", "primary", t.outgoing ? "upload" : "download");
    case "done": return chip(t.outgoing ? "Sent" : "Received", "success", "check");
    case "declined": return chip("Declined", "neutral", "close");
    case "canceled": return chip("Cancelled", "neutral", "close");
    default: return chip("Failed", "danger", "error");
  }
}

export function transfersPage(ctx: Ctx): Page {
  const active = h("div", { class: "list" });
  const history = h("div", { class: "list" });
  const activeSection = h("section", { class: "section" }, h("h2", { class: "section-title" }, "In progress"), active);
  const historySection = h("section", { class: "section" }, h("h2", { class: "section-title" }, "Earlier"), history);
  const empty = h("div");
  const clear = button("Clear history", () => void ctx.run(() => ctx.api.clearHistory()), { kind: "text", icon: "delete" });
  const el = h("div", { class: "page", "aria-labelledby": "h-transfers" },
    pageHeader("Transfers", "Files you sent and received. Interrupted transfers can be resumed from where they stopped.", clear),
    empty, activeSection, historySection);

  function row(t: Transfer): HTMLElement {
    const pct = t.totalBytes > 0 ? Math.min(100, (t.doneBytes / t.totalBytes) * 100) : t.state === "done" ? 100 : 0;
    const names = t.files.slice(0, 3).map((f) => f.path).join(", ") + (t.fileCount > 3 ? `, and ${(t.fileCount - 3).toLocaleString()} more` : "");
    let detail = `${bytes(t.totalBytes)} · ${ago(t.finishedAt ?? t.startedAt)}`;
    if (t.state === "active") {
      const left = t.bytesPerSec > 0 ? (t.totalBytes - t.doneBytes) / t.bytesPerSec : NaN;
      detail = `${bytes(t.doneBytes)} of ${bytes(t.totalBytes)} · ${t.bytesPerSec > 0 ? bytes(t.bytesPerSec) + "/s" : "starting"}${Number.isFinite(left) ? " · " + duration(left) + " left" : ""}`;
    } else if (t.state === "offer" && t.resumedFrom > 0) {
      detail = `${bytes(t.totalBytes)} · continues from ${bytes(t.resumedFrom)} already received`;
    }
    const actions = h("div", { class: "row-actions" });
    if (t.state === "offer") {
      actions.append(button("Decline", () => void ctx.run(() => ctx.api.respond(t.id, false)), { kind: "text", key: `d-${t.id}` }), button("Accept", () => void ctx.run(() => ctx.api.respond(t.id, true)), { kind: "filled", icon: "check", key: `a-${t.id}` }));
    } else if (t.state === "active" || t.state === "waiting") {
      actions.append(button("Cancel", () => void ctx.run(() => ctx.api.cancel(t.id)), { kind: "outlined", icon: "close", key: `c-${t.id}` }));
    } else if (t.resumable) {
      actions.append(button("Resume", () => void ctx.run(() => ctx.api.resume(t.id)), { kind: "tonal", icon: "resume", key: `r-${t.id}` }));
    } else if (t.state === "done" && !t.outgoing) {
      actions.append(button("Show in folder", () => void ctx.run(() => ctx.api.openFolder(t.id)), { kind: "tonal", icon: "open", key: `o-${t.id}` }));
    }
    const bar = t.state === "active" || (t.state === "failed" && t.doneBytes > 0)
      ? h("div", { class: `progress${t.state === "failed" ? " stalled" : ""}`, role: "progressbar", "aria-valuemin": 0, "aria-valuemax": 100, "aria-valuenow": Math.round(pct), "aria-label": "Progress" }, h("div", { class: "progress-fill", style: `width:${pct.toFixed(1)}%` }))
      : null;
    return h("article", { class: `row-card state-${t.state}` },
      h("div", { class: "row-icon" }, icon(t.outgoing ? "upload" : "download", 22)),
      h("div", { class: "row-body" },
        h("div", { class: "row-title" }, transferTitle(t)),
        h("div", { class: "row-sub hint" }, names),
        bar,
        h("div", { class: "row-meta" }, statusChip(t), h("span", { class: "hint" }, detail)),
        t.error ? h("div", { class: t.state === "failed" ? "row-error" : "hint" }, t.error) : null),
      actions);
  }

  function update(s: State) {
    const list = s.transfers ?? [];
    const now = list.filter((t) => ACTIVE.has(t.state));
    const done = list.filter((t) => !ACTIVE.has(t.state));
    activeSection.hidden = now.length === 0;
    historySection.hidden = done.length === 0;
    clear.hidden = done.length === 0 && (s.texts ?? []).length === 0;
    patch(empty, list.length === 0 ? emptyState("transfers", "No transfers yet", "Files you send or receive appear here.", button("Find devices", () => ctx.navigate("nearby"), { kind: "tonal", icon: "nearby" })) : null);
    patch(active, ...now.map(row));
    patch(history, ...done.map(row));
  }

  return { id: "transfers", label: "Transfers", icon: "transfers", el, update };
}
