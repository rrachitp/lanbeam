import { avatarColors } from "../theme/theme";
import { h } from "../ui/dom";
import { initials } from "../ui/format";

export function avatar(name: string, id: string, dark: boolean, size = 40): HTMLElement {
  const c = avatarColors(id, dark);
  const el = h("span", { class: "avatar", "aria-hidden": "true" }, initials(name));
  el.style.background = c.bg;
  el.style.color = c.fg;
  el.style.width = el.style.height = `${size}px`;
  el.style.fontSize = `${Math.round(size * 0.38)}px`;
  return el;
}

export function pageHeader(title: string, subtitle: string, ...actions: HTMLElement[]): HTMLElement {
  return h("header", { class: "page-header" }, h("div", { class: "page-titles" }, h("h1", { id: `h-${title.toLowerCase().replace(/\s+/g, "-")}` }, title), h("p", { class: "subtitle" }, subtitle)), actions.length ? h("div", { class: "page-actions" }, ...actions) : null);
}

export function section(title: string, ...children: Array<Node | null>): HTMLElement {
  return h("section", { class: "section" }, h("h2", { class: "section-title" }, title), ...children);
}

export function card(title: string | null, ...children: Array<Node | string | null>): HTMLElement {
  return h("section", { class: "card" }, title ? h("h2", { class: "card-title" }, title) : null, ...children);
}
