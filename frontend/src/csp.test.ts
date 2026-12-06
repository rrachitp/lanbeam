// @vitest-environment node
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

describe("index.html", () => {
  it("allows its inline theme script by hash and nothing else inline", () => {
    const html = readFileSync(new URL("../index.html", import.meta.url), "utf8");
    const scripts = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)];
    expect(scripts).toHaveLength(1);
    const hash = createHash("sha256").update(scripts[0][1]).digest("base64");
    expect(html).toContain(`'sha256-${hash}'`);
    expect(html).not.toContain("'unsafe-eval'");
    expect(html).toMatch(/script-src 'self' 'sha256-/);
  });
});
