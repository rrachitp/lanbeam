import type { Settings, State } from "../api";
import { ACCENTS, type ColorVision, type ContrastPref, type Mode, type Motion, type Style } from "../theme/theme";
import { button, h, icon, patch, segmented, toggle } from "../ui/dom";
import { bytes } from "../ui/format";
import type { Ctx, Page } from "../ui/shell";
import { card, pageHeader } from "./common";

export function settingsPage(ctx: Ctx): Page {
  const appearance = h("div", { class: "stack" });
  const access = h("div", { class: "stack" });
  const device = h("div", { class: "stack" });
  const receiving = h("div", { class: "stack" });
  const about = h("div", { class: "stack" });
  const el = h("div", { class: "page", "aria-labelledby": "h-settings" },
    pageHeader("Settings", "Changes apply right away and are saved automatically."),
    h("div", { class: "settings-grid" },
      h("div", { class: "settings-col" }, card("Appearance", appearance), card("Accessibility", access)),
      h("div", { class: "settings-col" }, card("This device", device), card("Receiving", receiving), card("About", about))));

  const field = (label: string, control: HTMLElement, hint?: string) => h("div", { class: "field" }, h("div", { class: "label" }, label), control, hint ? h("div", { class: "hint" }, hint) : null);

  function save(partial: Partial<Settings>) {
    void ctx.run(() => ctx.api.saveSettings({ ...ctx.state.settings, ...partial }));
  }

  function paintTheme() {
    const t = ctx.theme;
    const p = t.prefs;
    const swatches = h("div", { class: "swatches", role: "radiogroup", "aria-label": "Accent colour" }, ...ACCENTS.map((a) => {
      const on = p.seedSource === "preset" && p.seed.toUpperCase() === a.hex;
      const b = h("button", { type: "button", class: `swatch${on ? " on" : ""}`, role: "radio", "aria-checked": String(on), "aria-label": a.name, title: a.name, "data-key": `sw-${a.name}` }, on ? icon("check", 18) : null);
      b.style.background = a.hex;
      b.addEventListener("click", () => t.set({ seedSource: "preset", seed: a.hex }));
      return b;
    }));
    const custom = h("input", { type: "color", class: "color-input", value: p.seed.toLowerCase(), "aria-label": "Custom colour", "data-key": "custom-color" });
    custom.addEventListener("input", () => t.set({ seedSource: "custom", seed: custom.value }));
    const hasAccent = !!t.os.accent;
    const winAccent = toggle("Use my Windows accent colour", p.seedSource === "windows", (v) => t.set({ seedSource: v ? "windows" : "preset" }), hasAccent ? undefined : "No system accent colour is available.", "win-accent");
    if (!hasAccent) (winAccent.querySelector("input") as HTMLInputElement).disabled = true;
    const roles = ["primary", "primary-container", "secondary-container", "tertiary-container", "surface-container-high", "success", "warning", "danger"];
    const preview = h("div", { class: "palette-strip", "aria-label": "Generated palette" }, ...roles.map((r) => {
      const s = h("span", { class: "palette-chip", title: r });
      s.style.background = `var(--${r})`;
      return s;
    }));
    patch(appearance,
      field("Theme", segmented<Mode>("Theme", [{ value: "light", label: "Light" }, { value: "dark", label: "Dark" }, { value: "system", label: "Auto" }], p.mode, (v) => t.set({ mode: v })), p.mode === "system" ? `Auto follows Windows; it is ${t.dark ? "dark" : "light"} now.` : undefined),
      field("Accent colour", swatches),
      h("div", { class: "inline-form" }, h("label", { class: "label", for: "custom-color" }, "Custom"), custom, h("span", { class: "mono hint" }, p.seed)),
      winAccent,
      field("Palette style", segmented<Style>("Palette style", [{ value: "tonal", label: "Tonal" }, { value: "vibrant", label: "Vibrant" }, { value: "neutral", label: "Muted" }, { value: "expressive", label: "Expressive" }, { value: "fidelity", label: "Faithful" }, { value: "monochrome", label: "Mono" }], p.style, (v) => t.set({ style: v }))),
      field("Generated palette", preview, "Every colour comes from your accent through Material You's colour science."));
    const scale = h("input", { type: "range", min: 0.875, max: 1.5, step: 0.125, value: p.textScale, class: "slider", "aria-label": "Text size", "data-key": "text-scale" });
    const scaleLabel = h("span", { class: "hint" }, `${Math.round(p.textScale * 100)}%`);
    scale.addEventListener("input", () => { scaleLabel.textContent = `${Math.round(Number(scale.value) * 100)}%`; });
    scale.addEventListener("change", () => t.set({ textScale: Number(scale.value) }));
    patch(access,
      field("Contrast", segmented<ContrastPref>("Contrast", [{ value: "system", label: "Auto" }, { value: "standard", label: "Standard" }, { value: "medium", label: "Medium" }, { value: "high", label: "High" }], p.contrast, (v) => t.set({ contrast: v })), "Auto follows Windows high-contrast settings."),
      field("Motion", segmented<Motion>("Motion", [{ value: "system", label: "Auto" }, { value: "full", label: "Full" }, { value: "reduced", label: "Reduced" }, { value: "none", label: "Off" }], p.motion, (v) => t.set({ motion: v })), "Auto follows Windows animation settings."),
      field("Text size", h("div", { class: "inline-form" }, scale, scaleLabel)),
      toggle("Bold focus ring", p.boldFocus, (v) => t.set({ boldFocus: v }), "A thicker outline shows where the keyboard focus is.", "bold-focus"),
      field("Colour vision", segmented<ColorVision>("Colour vision", [{ value: "default", label: "Default" }, { value: "protan", label: "Red-weak" }, { value: "deutan", label: "Green-weak" }, { value: "tritan", label: "Blue-weak" }], p.colorVision, (v) => t.set({ colorVision: v })), "Changes the success, warning and error colours. Statuses always have an icon and a word too."));
  }

  function paintDevice(s: State) {
    const name = h("input", { class: "input", value: s.settings.deviceName, maxlength: 64, "aria-label": "Device name", "data-key": "dev-name" });
    name.addEventListener("change", () => save({ deviceName: name.value }));
    const port = h("input", { class: "input narrow", type: "number", min: 1024, max: 65535, value: s.settings.port, "aria-label": "Port", "data-key": "port" });
    port.addEventListener("change", () => save({ port: Number(port.value) }));
    patch(device,
      field("Name", name, "Shown to other devices."),
      field("Fingerprint", h("div", { class: "mono" }, s.self.fingerprint), "Other devices see this when they pair with you."),
      toggle("Visible to nearby devices", s.settings.discoverable, (v) => save({ discoverable: v }), "Paired devices can still reach you by address when this is off.", "discoverable"),
      field("Port", port, s.self.port !== s.settings.port ? `Port ${s.settings.port} was busy, so ${s.self.port} is in use.` : "Allow lanbeam through Windows Firewall on private networks."));
    patch(receiving,
      field("Save files to", h("div", { class: "inline-form" }, h("div", { class: "path", title: s.settings.downloadDir }, s.settings.downloadDir),
        button("Change", () => void ctx.run(async () => { const d = await ctx.api.pickDownloadDir(); if (d) save({ downloadDir: d }); }), { kind: "outlined", icon: "folder", key: "pick-dir" }),
        button("Open", () => void ctx.run(() => ctx.api.openDownloads()), { kind: "text", icon: "open", key: "open-dir" }))),
      toggle("Ask before saving files", s.settings.askBeforeSaving, (v) => save({ askBeforeSaving: v }), "When off, files from any paired device are saved without asking.", "ask"),
      toggle("Copy received text to the clipboard", s.settings.copyTextToClipboard, (v) => save({ copyTextToClipboard: v }), "Off by default so another device can't overwrite what you copied.", "copy-text"),
      h("div", { class: "inline-form" }, button("Delete partial downloads", () => void ctx.run(async () => { const n = await ctx.api.clearPartials(); ctx.toast(n > 0 ? `Freed ${bytes(n)}.` : "There were no partial downloads."); }), { kind: "outlined", icon: "delete", key: "partials" }), h("span", { class: "hint" }, "Interrupted downloads are kept so they can resume.")));
    patch(about,
      h("div", {}, h("strong", {}, "lanbeam "), `${ctx.info.version}${ctx.info.demo ? " · demo mode" : ""}`),
      h("div", { class: "hint" }, "Encrypted file sharing for your local network. MIT licence © rrachitp."),
      h("div", { class: "hint" }, "Shortcuts: Ctrl+1–5 switch pages, Ctrl+T toggles light and dark."));
  }

  ctx.theme.onChange(paintTheme);
  paintTheme();
  let lastDevice = "";
  function update(s: State) {
    const key = JSON.stringify([s.settings, s.self.port, s.self.fingerprint]);
    const focusedInside = device.contains(document.activeElement) || receiving.contains(document.activeElement);
    if (key !== lastDevice && !(focusedInside && document.activeElement?.tagName === "INPUT")) {
      lastDevice = key;
      paintDevice(s);
    }
  }

  return { id: "settings", label: "Settings", icon: "settings", el, update };
}
