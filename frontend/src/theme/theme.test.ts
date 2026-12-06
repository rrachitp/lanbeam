import { describe, expect, it } from "vitest";
import { ACCENTS, DEFAULT_PREFS, contrastRatio, resolve, sanitizePrefs, tokens, type OsSignals, type Prefs } from "./theme";

const os: OsSignals = { dark: false, accent: "#0078D4", highContrast: false, reducedMotion: false };

describe("resolve", () => {
  it("follows the OS when mode is system", () => {
    expect(resolve(DEFAULT_PREFS, { ...os, dark: true }).dark).toBe(true);
    expect(resolve({ ...DEFAULT_PREFS, mode: "light" }, { ...os, dark: true }).dark).toBe(false);
  });

  it("uses the Windows accent only when asked and valid", () => {
    expect(resolve({ ...DEFAULT_PREFS, seedSource: "windows" }, os).seed).toBe("#0078D4");
    expect(resolve({ ...DEFAULT_PREFS, seedSource: "windows" }, { ...os, accent: null }).seed).toBe(DEFAULT_PREFS.seed);
  });

  it("lets OS accessibility settings override preferences", () => {
    const e = resolve({ ...DEFAULT_PREFS, contrast: "standard", motion: "full" }, { ...os, highContrast: true, reducedMotion: true });
    expect(e.contrastLevel).toBe(1);
    expect(e.boldFocus).toBe(true);
    expect(e.motion).toBe("reduced");
  });
});

describe("sanitizePrefs", () => {
  it("drops bad values", () => {
    const p = sanitizePrefs({ mode: "neon", seed: "red", textScale: 9, boldFocus: "yes", extra: 1 });
    expect(p).toEqual({ ...DEFAULT_PREFS, textScale: 1.5 });
  });
  it("accepts good values", () => {
    const p: Prefs = { ...DEFAULT_PREFS, mode: "dark", seed: "#7C3AED", style: "vibrant", colorVision: "deutan" };
    expect(sanitizePrefs(JSON.parse(JSON.stringify(p)))).toEqual(p);
  });
});

describe("tokens", () => {
  const seeds = [...ACCENTS.map((a) => a.hex), "#FFFF00", "#0000FF", "#808080", "#00FF00"];
  const pairs: Array<[string, string]> = [
    ["primary", "on-primary"], ["primary-container", "on-primary-container"],
    ["secondary-container", "on-secondary-container"], ["tertiary-container", "on-tertiary-container"],
    ["error", "on-error"], ["surface", "on-surface"], ["surface-container-low", "on-surface"],
    ["surface-container-high", "on-surface-variant"], ["inverse-surface", "inverse-on-surface"],
    ["success", "on-success"], ["success-container", "on-success-container"],
    ["warning", "on-warning"], ["warning-container", "on-warning-container"],
    ["danger", "on-danger"], ["danger-container", "on-danger-container"],
  ];
  it("keeps every text pair at 4.5:1 or more", () => {
    let checked = 0;
    for (const seed of seeds) {
      for (const dark of [false, true]) {
        for (const contrastLevel of [0, 0.5, 1]) {
          for (const colorVision of ["default", "deutan", "tritan"] as const) {
            const t = tokens({ dark, seed, style: "tonal", contrastLevel, motion: "full", textScale: 1, boldFocus: false, colorVision });
            for (const [bg, fg] of pairs) {
              expect(contrastRatio(t["--" + bg], t["--" + fg]), `${seed} ${dark} ${contrastLevel} ${bg}/${fg}`).toBeGreaterThanOrEqual(4.5);
              checked++;
            }
          }
        }
      }
    }
    expect(checked).toBe(seeds.length * 2 * 3 * 3 * pairs.length);
  });
});
