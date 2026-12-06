import { describe, expect, it } from "vitest";
import { ago, bytes, duration, initials, transferTitle } from "./format";

describe("format", () => {
  it("formats bytes", () => {
    expect(bytes(0)).toBe("0 B");
    expect(bytes(1536)).toBe("1.5 KB");
    expect(bytes(5 * 1024 ** 3)).toBe("5.0 GB");
    expect(bytes(250 * 1024 ** 2)).toBe("250 MB");
    expect(bytes(-1)).toBe("–");
  });
  it("formats durations", () => {
    expect(duration(42)).toBe("42 s");
    expect(duration(125)).toBe("2 min 5 s");
    expect(duration(7260)).toBe("2 h 1 min");
  });
  it("formats relative times", () => {
    const now = Date.parse("2026-12-06T12:00:00Z");
    expect(ago("2026-12-06T11:59:50Z", now)).toBe("just now");
    expect(ago("2026-12-06T11:30:00Z", now)).toBe("30 min ago");
    expect(ago("2026-12-05T12:00:00Z", now)).toBe("yesterday");
    expect(ago("0001-01-01T00:00:00Z", now)).toBe("never");
  });
  it("builds titles and initials", () => {
    expect(transferTitle({ outgoing: true, fileCount: 1, files: [{ path: "a/b/report.pdf" }], peerName: "Den" })).toBe("report.pdf to Den");
    expect(transferTitle({ outgoing: false, fileCount: 3, files: [], peerName: "Den" })).toBe("3 files from Den");
    expect(initials("Meera's laptop")).toBe("ML");
    expect(initials("  ")).toBe("?");
  });
});
