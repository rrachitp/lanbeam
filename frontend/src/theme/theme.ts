import {
  Blend,
  Contrast,
  DynamicScheme,
  Hct,
  MaterialDynamicColors as M,
  SchemeExpressive,
  SchemeFidelity,
  SchemeMonochrome,
  SchemeNeutral,
  SchemeTonalSpot,
  SchemeVibrant,
  TonalPalette,
  argbFromHex,
  hexFromArgb,
} from "@material/material-color-utilities";

export type Mode = "system" | "light" | "dark";
export type SeedSource = "preset" | "custom" | "windows";
export type Style = "tonal" | "vibrant" | "neutral" | "expressive" | "fidelity" | "monochrome";
export type ContrastPref = "system" | "standard" | "medium" | "high";
export type Motion = "system" | "full" | "reduced" | "none";
export type ColorVision = "default" | "protan" | "deutan" | "tritan";

export interface Prefs {
  version: 1;
  mode: Mode;
  seedSource: SeedSource;
  seed: string;
  style: Style;
  contrast: ContrastPref;
  motion: Motion;
  textScale: number;
  boldFocus: boolean;
  colorVision: ColorVision;
}

export interface OsSignals {
  dark: boolean;
  accent: string | null;
  highContrast: boolean;
  reducedMotion: boolean;
}

export interface Effective {
  dark: boolean;
  seed: string;
  style: Style;
  contrastLevel: number;
  motion: "full" | "reduced" | "none";
  textScale: number;
  boldFocus: boolean;
  colorVision: ColorVision;
}

export const ACCENTS: ReadonlyArray<{ name: string; hex: string }> = [
  { name: "Ocean", hex: "#2563EB" },
  { name: "Sky", hex: "#0EA5E9" },
  { name: "Teal", hex: "#0D9488" },
  { name: "Forest", hex: "#16A34A" },
  { name: "Lime", hex: "#65A30D" },
  { name: "Amber", hex: "#D97706" },
  { name: "Coral", hex: "#EA580C" },
  { name: "Crimson", hex: "#DC2626" },
  { name: "Rose", hex: "#DB2777" },
  { name: "Violet", hex: "#7C3AED" },
  { name: "Indigo", hex: "#4F46E5" },
  { name: "Graphite", hex: "#64748B" },
];

export const DEFAULT_PREFS: Prefs = {
  version: 1,
  mode: "system",
  seedSource: "preset",
  seed: "#0D9488",
  style: "tonal",
  contrast: "system",
  motion: "system",
  textScale: 1,
  boldFocus: false,
  colorVision: "default",
};

const HEX = /^#[0-9a-fA-F]{6}$/;

function pick<T extends string>(value: unknown, allowed: readonly T[], fallback: T): T {
  return typeof value === "string" && (allowed as readonly string[]).includes(value) ? (value as T) : fallback;
}

/** Validates untrusted stored preferences; unknown keys are dropped and bad values fall back to defaults. */
export function sanitizePrefs(raw: unknown): Prefs {
  const r = (raw && typeof raw === "object" ? raw : {}) as Record<string, unknown>;
  const d = DEFAULT_PREFS;
  const scale = typeof r.textScale === "number" && Number.isFinite(r.textScale) ? r.textScale : d.textScale;
  return {
    version: 1,
    mode: pick(r.mode, ["system", "light", "dark"], d.mode),
    seedSource: pick(r.seedSource, ["preset", "custom", "windows"], d.seedSource),
    seed: typeof r.seed === "string" && HEX.test(r.seed) ? r.seed.toUpperCase() : d.seed,
    style: pick(r.style, ["tonal", "vibrant", "neutral", "expressive", "fidelity", "monochrome"], d.style),
    contrast: pick(r.contrast, ["system", "standard", "medium", "high"], d.contrast),
    motion: pick(r.motion, ["system", "full", "reduced", "none"], d.motion),
    textScale: Math.min(1.5, Math.max(0.875, Math.round(scale * 1000) / 1000)),
    boldFocus: r.boldFocus === true,
    colorVision: pick(r.colorVision, ["default", "protan", "deutan", "tritan"], d.colorVision),
  };
}

/** Combines preferences with OS signals. Accessibility signals from the OS win over defaults. */
export function resolve(prefs: Prefs, os: OsSignals): Effective {
  const dark = prefs.mode === "system" ? os.dark : prefs.mode === "dark";
  const seed = prefs.seedSource === "windows" && os.accent && HEX.test(os.accent) ? os.accent : prefs.seed;
  let contrastLevel = { system: os.highContrast ? 1 : 0, standard: 0, medium: 0.5, high: 1 }[prefs.contrast];
  if (os.highContrast) contrastLevel = 1;
  let motion: Effective["motion"] = prefs.motion === "system" ? (os.reducedMotion ? "reduced" : "full") : prefs.motion;
  if (os.reducedMotion && motion === "full") motion = "reduced";
  return {
    dark,
    seed,
    style: prefs.style,
    contrastLevel,
    motion,
    textScale: prefs.textScale,
    boldFocus: prefs.boldFocus || contrastLevel === 1,
    colorVision: prefs.colorVision,
  };
}

const ROLES = [
  "primary", "onPrimary", "primaryContainer", "onPrimaryContainer",
  "secondary", "onSecondary", "secondaryContainer", "onSecondaryContainer",
  "tertiary", "onTertiary", "tertiaryContainer", "onTertiaryContainer",
  "error", "onError", "errorContainer", "onErrorContainer",
  "surface", "surfaceDim", "surfaceBright", "onSurface", "onSurfaceVariant",
  "surfaceContainerLowest", "surfaceContainerLow", "surfaceContainer", "surfaceContainerHigh", "surfaceContainerHighest",
  "outline", "outlineVariant", "inverseSurface", "inverseOnSurface", "inversePrimary", "scrim",
] as const;

const kebab = (s: string) => s.replace(/[A-Z]/g, (c) => "-" + c.toLowerCase());

function scheme(e: Effective): DynamicScheme {
  const hct = Hct.fromInt(argbFromHex(e.seed));
  switch (e.style) {
    case "vibrant": return new SchemeVibrant(hct, e.dark, e.contrastLevel);
    case "neutral": return new SchemeNeutral(hct, e.dark, e.contrastLevel);
    case "expressive": return new SchemeExpressive(hct, e.dark, e.contrastLevel);
    case "fidelity": return new SchemeFidelity(hct, e.dark, e.contrastLevel);
    case "monochrome": return new SchemeMonochrome(hct, e.dark, e.contrastLevel);
    default: return new SchemeTonalSpot(hct, e.dark, e.contrastLevel);
  }
}

const STATUS_SEEDS: Record<ColorVision, { success: string; warning: string; danger: string }> = {
  default: { success: "#16A34A", warning: "#D97706", danger: "#DC2626" },
  protan: { success: "#2563EB", warning: "#CA8A04", danger: "#EA580C" },
  deutan: { success: "#2563EB", warning: "#CA8A04", danger: "#EA580C" },
  tritan: { success: "#0D9488", warning: "#DB2777", danger: "#DC2626" },
};

function statusRoles(name: string, fixed: string, seed: string, dark: boolean, contrast: number): Record<string, string> {
  const harmonized = Blend.harmonize(argbFromHex(fixed), argbFromHex(seed));
  const pal = TonalPalette.fromInt(harmonized);
  const shift = contrast >= 1 ? 10 : 0;
  const tones = dark ? [80 + shift / 2, 20, 30 - shift, 90 + shift / 2] : [40 - shift, 100, 90 + shift / 2, 10];
  return {
    [name]: hexFromArgb(pal.tone(tones[0])),
    ["on-" + name]: hexFromArgb(pal.tone(tones[1])),
    [name + "-container"]: hexFromArgb(pal.tone(tones[2])),
    ["on-" + name + "-container"]: hexFromArgb(pal.tone(tones[3])),
  };
}

/** Builds every CSS custom property for an effective theme. */
export function tokens(e: Effective): Record<string, string> {
  const s = scheme(e);
  const out: Record<string, string> = {};
  for (const role of ROLES) out["--" + kebab(role)] = hexFromArgb((M as unknown as Record<string, { getArgb(s: DynamicScheme): number }>)[role].getArgb(s));
  const status = STATUS_SEEDS[e.colorVision];
  const extra = {
    ...statusRoles("success", status.success, e.seed, e.dark, e.contrastLevel),
    ...statusRoles("warning", status.warning, e.seed, e.dark, e.contrastLevel),
    ...statusRoles("danger", status.danger, e.seed, e.dark, e.contrastLevel),
  };
  for (const [k, v] of Object.entries(extra)) out["--" + k] = v;
  const duration = e.motion === "none" ? 0 : e.motion === "reduced" ? 100 : 150;
  out["--duration-fast"] = duration + "ms";
  out["--duration-base"] = (e.motion === "full" ? 250 : duration) + "ms";
  out["--text-scale"] = String(e.textScale);
  out["--focus-width"] = e.boldFocus ? "3px" : "2px";
  return out;
}

/** Background and text colours for an avatar, derived from a stable label hash. */
export function avatarColors(label: string, dark: boolean): { bg: string; fg: string } {
  let h = 2166136261;
  for (let i = 0; i < label.length; i++) {
    h ^= label.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  const hue = (h >>> 0) % 360;
  return {
    bg: hexFromArgb(Hct.from(hue, 36, dark ? 30 : 88).toInt()),
    fg: hexFromArgb(Hct.from(hue, 36, dark ? 90 : 20).toInt()),
  };
}

export function contrastRatio(a: string, b: string): number {
  return Contrast.ratioOfTones(Hct.fromInt(argbFromHex(a)).tone, Hct.fromInt(argbFromHex(b)).tone);
}

export const STORAGE_KEY = "lanbeam.appearance";

/** Applies tokens to the document and caches them for the no-flash loader in index.html. */
export function apply(e: Effective, root: HTMLElement = document.documentElement): Record<string, string> {
  const vars = tokens(e);
  for (const [k, v] of Object.entries(vars)) root.style.setProperty(k, v);
  root.dataset.mode = e.dark ? "dark" : "light";
  root.dataset.motion = e.motion;
  root.style.colorScheme = e.dark ? "dark" : "light";
  return vars;
}

export function saveCache(prefs: Prefs, vars: Record<string, string>, dark: boolean): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify({ version: 1, prefs, vars, dark }));
  } catch {
    /* storage may be unavailable */
  }
}

export function loadCachedPrefs(): Prefs | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    return raw ? sanitizePrefs(JSON.parse(raw).prefs) : null;
  } catch {
    return null;
  }
}
