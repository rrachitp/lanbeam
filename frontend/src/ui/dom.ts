import { icons, type IconName } from "./icons";

type Child = Node | string | null | undefined | false;
type Attrs = Record<string, string | number | boolean | null | undefined | EventListener>;

/** Creates an element. Strings become text nodes, so peer-supplied text is never parsed as HTML. */
export function h<K extends keyof HTMLElementTagNameMap>(tag: K, attrs: Attrs = {}, ...children: Child[]): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v === null || v === undefined || v === false) continue;
    if (k.startsWith("on") && typeof v === "function") el.addEventListener(k.slice(2).toLowerCase(), v);
    else if (k === "class") el.className = String(v);
    else if (v === true) el.setAttribute(k, "");
    else el.setAttribute(k, String(v));
  }
  for (const c of children) if (c !== null && c !== undefined && c !== false) el.append(c);
  return el;
}

const SVG = "http://www.w3.org/2000/svg";

export function icon(name: IconName, size = 20): SVGSVGElement {
  const svg = document.createElementNS(SVG, "svg");
  svg.setAttribute("viewBox", "0 0 20 20");
  svg.setAttribute("width", String(size));
  svg.setAttribute("height", String(size));
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("class", "icon");
  const path = document.createElementNS(SVG, "path");
  path.setAttribute("d", icons[name]);
  path.setAttribute("fill", "currentColor");
  svg.append(path);
  return svg;
}

export function button(label: string, onClick: () => void, opts: { kind?: "filled" | "tonal" | "outlined" | "text" | "danger"; icon?: IconName; key?: string; title?: string; disabled?: boolean } = {}): HTMLButtonElement {
  const b = h("button", { class: `btn btn-${opts.kind ?? "tonal"}`, type: "button", "data-key": opts.key, title: opts.title, disabled: opts.disabled }, opts.icon ? icon(opts.icon, 18) : null, h("span", {}, label));
  b.addEventListener("click", onClick);
  return b;
}

export function iconButton(name: IconName, label: string, onClick: () => void, key?: string): HTMLButtonElement {
  const b = h("button", { class: "icon-btn", type: "button", "aria-label": label, title: label, "data-key": key }, icon(name));
  b.addEventListener("click", onClick);
  return b;
}

/** Replaces children but keeps keyboard focus on the element with the same data-key. */
export function patch(container: Element, ...nodes: Child[]): void {
  const active = document.activeElement as HTMLElement | null;
  const key = active && container.contains(active) ? active.dataset.key : undefined;
  container.replaceChildren(...nodes.filter((n): n is Node | string => !!n));
  if (key) (container.querySelector(`[data-key="${CSS.escape(key)}"]`) as HTMLElement | null)?.focus();
}

export function chip(text: string, tone: "success" | "warning" | "danger" | "neutral" | "primary", name?: IconName): HTMLElement {
  return h("span", { class: `chip chip-${tone}` }, name ? icon(name, 16) : null, text);
}

export function toggle(label: string, checked: boolean, onChange: (v: boolean) => void, hint?: string, key?: string): HTMLElement {
  const input = h("input", { type: "checkbox", role: "switch", checked, "data-key": key });
  input.addEventListener("change", () => onChange(input.checked));
  return h("label", { class: "toggle-row" }, h("span", { class: "toggle-text" }, h("span", {}, label), hint ? h("span", { class: "hint" }, hint) : null), h("span", { class: "switch" }, input, h("span", { class: "track" })));
}

export function segmented<T extends string>(label: string, options: Array<{ value: T; label: string }>, value: T, onChange: (v: T) => void): HTMLElement {
  const group = h("div", { class: "segmented", role: "radiogroup", "aria-label": label });
  options.forEach((o, i) => {
    const b = h("button", { type: "button", role: "radio", "aria-checked": String(o.value === value), tabindex: o.value === value ? 0 : -1, class: o.value === value ? "on" : "" }, o.label);
    b.addEventListener("click", () => onChange(o.value));
    b.addEventListener("keydown", (ev) => {
      const k = (ev as KeyboardEvent).key;
      const delta = k === "ArrowRight" || k === "ArrowDown" ? 1 : k === "ArrowLeft" || k === "ArrowUp" ? -1 : 0;
      if (!delta) return;
      ev.preventDefault();
      const next = options[(i + delta + options.length) % options.length];
      onChange(next.value);
      requestAnimationFrame(() => (group.querySelector('[aria-checked="true"]') as HTMLElement | null)?.focus());
    });
    group.append(b);
  });
  return group;
}

export function emptyState(name: IconName, title: string, hint: string, action?: HTMLElement): HTMLElement {
  return h("div", { class: "empty" }, h("div", { class: "empty-icon" }, icon(name, 32)), h("div", { class: "empty-title" }, title), h("div", { class: "hint" }, hint), action ?? null);
}
