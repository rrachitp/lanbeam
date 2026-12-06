"""Renders the frontend with demo data in Chrome and saves light/dark screenshots.

Usage: python tools/screenshots.py OUT_DIR [--size 1280x820] [--pages nearby,transfers]
Needs: `npm run build` in frontend/, and `pip install playwright` with Chrome or `playwright install chromium`.
"""
import argparse
import functools
import http.server
import pathlib
import threading

from playwright.sync_api import sync_playwright

ROOT = pathlib.Path(__file__).resolve().parent.parent / "frontend" / "dist"
SHOTS = [
    ("nearby", "nearby", None),
    ("transfers", "transfers", None),
    ("clipboard", "clipboard", None),
    ("devices", "devices", None),
    ("settings", "settings", None),
    ("pairing", "nearby", "pairing"),
    ("offer", "nearby", "offer"),
    ("empty", "nearby", "empty"),
]


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("out")
    ap.add_argument("--size", default="1280x820")
    ap.add_argument("--only", default="")
    args = ap.parse_args()
    w, h = (int(v) for v in args.size.split("x"))
    out = pathlib.Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    handler = functools.partial(http.server.SimpleHTTPRequestHandler, directory=str(ROOT))
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    base = f"http://127.0.0.1:{server.server_address[1]}/"
    only = set(filter(None, args.only.split(",")))
    with sync_playwright() as p:
        browser = p.chromium.launch(channel="chrome")
        for scheme in ("light", "dark"):
            ctx = browser.new_context(viewport={"width": w, "height": h}, color_scheme=scheme, device_scale_factor=1)
            page = ctx.new_page()
            errors = []
            page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
            page.on("pageerror", lambda e: errors.append(str(e)))
            for name, target, scene in SHOTS:
                if only and name not in only:
                    continue
                url = f"{base}?page={target}" + (f"&scene={scene}" if scene else "")
                page.goto(url)
                page.wait_for_selector(".app")
                page.wait_for_timeout(350)
                page.screenshot(path=str(out / f"{name}-{scheme}.png"))
            if errors:
                print("console errors:", errors)
            ctx.close()
        browser.close()
    server.shutdown()


if __name__ == "__main__":
    main()
