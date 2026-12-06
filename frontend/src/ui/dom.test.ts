import { describe, expect, it } from "vitest";
import { h, patch } from "./dom";

describe("dom helpers", () => {
  it("treats strings as text, never HTML", () => {
    const el = h("div", {}, "<img src=x onerror=alert(1)>");
    expect(el.querySelector("img")).toBeNull();
    expect(el.textContent).toBe("<img src=x onerror=alert(1)>");
  });
  it("keeps focus on the element with the same key after patching", () => {
    const box = h("div");
    document.body.append(box);
    patch(box, h("button", { "data-key": "a" }, "A"), h("button", { "data-key": "b" }, "B"));
    (box.querySelector('[data-key="b"]') as HTMLElement).focus();
    patch(box, h("button", { "data-key": "a" }, "A2"), h("button", { "data-key": "b" }, "B2"));
    expect(document.activeElement?.textContent).toBe("B2");
  });
});
