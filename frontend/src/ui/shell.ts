import type { AppInfo, Backend, State } from "../api";
import { errorText } from "../api";
import { apply, loadCachedPrefs, resolve, sanitizePrefs, saveCache, type OsSignals, type Prefs } from "../theme/theme";
import { h, icon } from "./dom";
import type { IconName } from "./icons";

export interface Page {
  id: string;
  label: string;
  icon: IconName;
  el: HTMLElement;
  update(state: State): void;
}

export interface Ctx {
  api: Backend;
  info: AppInfo;
  state: State;
  theme: ThemeController;
  toast(message: string, kind?: "info" | "error", action?: { label: string; run: () => void }): void;
  run(action: () => Promise<unknown>, success?: string): Promise<void>;
  confirm(title: string, body: string, ok: string, danger?: boolean): Promise<boolean>;
  navigate(id: string, peerId?: string): void;
  preferredPeer?: string;
}

export class ThemeController {
  prefs: Prefs;
  os: OsSignals;
  dark = false;
  private listeners: Array<() => void> = [];
  private saveTimer = 0;

  constructor(private api: Backend, stored: unknown, os: OsSignals) {
    this.prefs = stored ? sanitizePrefs(stored) : loadCachedPrefs() ?? sanitizePrefs({});
    this.os = os;
    const mq = (q: string, fn: (m: boolean) => void) => {
      const m = matchMedia(q);
      m.addEventListener("change", () => fn(m.matches));
    };
    mq("(prefers-color-scheme: dark)", (v) => this.setOs({ dark: v }));
    mq("(prefers-reduced-motion: reduce)", (v) => this.setOs({ reducedMotion: v }));
    mq("(prefers-contrast: more)", (v) => this.setOs({ highContrast: v }));
    this.apply();
  }

  onChange(fn: () => void): void {
    this.listeners.push(fn);
  }

  setOs(partial: Partial<OsSignals>): void {
    this.os = { ...this.os, ...partial };
    this.apply();
  }

  set(partial: Partial<Prefs>): void {
    this.prefs = sanitizePrefs({ ...this.prefs, ...partial });
    this.apply();
    window.clearTimeout(this.saveTimer);
    this.saveTimer = window.setTimeout(() => void this.api.saveAppearance(JSON.stringify(this.prefs)).catch(() => undefined), 300);
  }

  toggleDark(): void {
    this.set({ mode: this.dark ? "light" : "dark" });
  }

  private apply(): void {
    const e = resolve(this.prefs, this.os);
    this.dark = e.dark;
    const vars = apply(e);
    saveCache(this.prefs, vars, e.dark);
    void this.api.setTitleBarTheme(e.dark).catch(() => undefined);
    this.listeners.forEach((fn) => fn());
  }
}

export function buildShell(ctx: Ctx, pages: Page[]): { root: HTMLElement; select(id: string): void } {
  const pill = h("div", { class: "nav-pill", "aria-hidden": "true" });
  const items = pages.map((p, i) => {
    const b = h("button", { class: "nav-item", type: "button", "data-page": p.id, title: `${p.label} (Ctrl+${i + 1})` }, h("span", { class: "nav-icon" }, icon(p.icon, 22)), h("span", { class: "nav-label" }, p.label));
    b.addEventListener("click", () => select(p.id));
    return b;
  });
  const themeBtn = h("button", { class: "nav-item nav-theme", type: "button", title: "Light or dark (Ctrl+T)", "aria-label": "Switch between light and dark" });
  const paintThemeBtn = () => themeBtn.replaceChildren(h("span", { class: "nav-icon" }, icon(ctx.theme.dark ? "sun" : "moon", 22)));
  themeBtn.addEventListener("click", () => ctx.theme.toggleDark());
  ctx.theme.onChange(paintThemeBtn);
  paintThemeBtn();

  const navList = h("div", { class: "nav-list" }, pill, ...items);
  const rail = h("nav", { class: "rail", "aria-label": "Sections" }, h("div", { class: "brand", "aria-hidden": "true" }, icon("wifi", 24)), navList, h("div", { class: "rail-spacer" }), themeBtn);
  const main = h("main", { class: "main", id: "main" }, ...pages.map((p) => p.el));
  const root = h("div", { class: "app" }, rail, main);

  let current = "";
  function select(id: string) {
    const index = pages.findIndex((p) => p.id === id);
    if (index < 0) return;
    current = id;
    pages.forEach((p, i) => {
      p.el.hidden = i !== index;
      items[i].classList.toggle("active", i === index);
      if (i === index) items[i].setAttribute("aria-current", "page");
      else items[i].removeAttribute("aria-current");
    });
    requestAnimationFrame(() => {
      pill.style.transform = `translateY(${items[index].offsetTop}px)`;
      pill.style.height = `${items[index].offsetHeight}px`;
      pill.classList.add("ready");
    });
    main.scrollTop = 0;
    document.title = `${pages[index].label} · lanbeam`;
  }
  window.addEventListener("keydown", (ev) => {
    if (!(ev.ctrlKey || ev.metaKey) || ev.altKey) return;
    const n = Number(ev.key);
    if (n >= 1 && n <= pages.length) {
      ev.preventDefault();
      select(pages[n - 1].id);
    } else if (ev.key.toLowerCase() === "t") {
      ev.preventDefault();
      ctx.theme.toggleDark();
    }
  });
  window.addEventListener("resize", () => current && select(current));
  return { root, select };
}

export class Toaster {
  readonly el = h("div", { class: "toasts", role: "status", "aria-live": "polite" });

  show(message: string, kind: "info" | "error" = "info", action?: { label: string; run: () => void }): void {
    const close = () => {
      t.classList.add("leaving");
      window.setTimeout(() => t.remove(), 200);
    };
    const act = action ? h("button", { class: "toast-action", type: "button" }, action.label) : null;
    act?.addEventListener("click", () => {
      action?.run();
      close();
    });
    const t = h("div", { class: `toast toast-${kind}` }, icon(kind === "error" ? "error" : "info", 18), h("span", { class: "toast-text" }, message), act);
    this.el.append(t);
    while (this.el.children.length > 3) this.el.firstElementChild?.remove();
    window.setTimeout(close, kind === "error" ? 7000 : 4500);
  }
}

/** A modal dialog with a focus trap. Escape runs onEscape. */
export function openDialog(content: HTMLElement, onEscape: () => void, labelledBy: string): () => void {
  const previous = document.activeElement as HTMLElement | null;
  const box = h("div", { class: "dialog", role: "dialog", "aria-modal": "true", "aria-labelledby": labelledBy, tabindex: -1 }, content);
  const scrim = h("div", { class: "scrim" }, box);
  const focusables = () => Array.from(box.querySelectorAll<HTMLElement>("button:not([disabled]), input, textarea, select, [tabindex='0']"));
  const onKey = (ev: KeyboardEvent) => {
    if (ev.key === "Escape") {
      ev.preventDefault();
      onEscape();
    } else if (ev.key === "Tab") {
      const f = focusables();
      if (f.length === 0) return;
      const first = f[0];
      const last = f[f.length - 1];
      if (ev.shiftKey && document.activeElement === first) {
        ev.preventDefault();
        last.focus();
      } else if (!ev.shiftKey && document.activeElement === last) {
        ev.preventDefault();
        first.focus();
      }
    }
  };
  scrim.addEventListener("keydown", onKey);
  document.body.append(scrim);
  requestAnimationFrame(() => (box.querySelector<HTMLElement>("[data-autofocus]") ?? box).focus());
  return () => {
    scrim.remove();
    previous?.focus?.();
  };
}

export async function runAction(toaster: Toaster, action: () => Promise<unknown>, success?: string): Promise<void> {
  try {
    await action();
    if (success) toaster.show(success);
  } catch (e) {
    toaster.show(errorText(e), "error");
  }
}
