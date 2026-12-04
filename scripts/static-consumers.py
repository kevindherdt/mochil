#!/usr/bin/env python3
"""Classify every file under internal/web/static by who actually needs it.

A static reference closure is not enough to delete legacy files, and this repo
has now been bitten twice by trusting one:

  * vendor/foliate-js/vendor/pdfjs/pdf.worker.mjs is fetched at runtime from a
    path assembled in code (vendor/foliate-js/pdf.js:5 builds it with
    pdfjsPath()), so no reference exists for a closure to find.
  * the Android app's WebView imports /assets/hermes-avatar.js and
    /assets/hermes-scenes.js from the *server* (android .../assets/hermes_avatar.html),
    and the new React app loads /assets/vendor/hls.js/hls.light.min.js at
    runtime (web/src/lib/hls.ts), so consumers live outside this directory.

So this script classifies by consumer, across the whole repo, and prints what it
cannot place rather than guessing. Run it before deleting anything.

Usage: scripts/static-consumers.py [--json]
"""
from __future__ import annotations

import json
import os
import re
import subprocess
import sys

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
STATIC = os.path.join(REPO, "internal", "web", "static")
NEXT = os.path.join(STATIC, "next")          # the React build, shipped separately
ASSET_REF = re.compile(r"""["'`](/assets/[A-Za-z0-9._/-]+)""")
HTML_REF = re.compile(r"""(?:src|href)\s*=\s*["']([^"'#?]+)""")
MODULE_REF = re.compile(r"""(?:from\s*|import\s*\(?\s*)["']([^"']+)["']""")
TEXT_EXT = (".js", ".mjs", ".html", ".css", ".webmanifest")

# Paths the server builds at runtime instead of naming in markup.
RUNTIME = {
    "vendor/foliate-js/vendor/pdfjs/pdf.worker.mjs": "vendor/foliate-js/pdf.js builds it (pdfjsPath)",
}


def read(path: str) -> str:
    try:
        with open(path, encoding="utf-8", errors="ignore") as fh:
            return fh.read()
    except OSError:
        return ""


def norm(ref: str) -> str:
    return ref.split("?")[0].split("#")[0]


def resolve(base: str, ref: str) -> str | None:
    ref = norm(ref)
    if not ref or ref.startswith(("http", "data:", "mailto:", "//", "#", "/api")) or "${" in ref:
        return None
    if ref.startswith("/assets/"):
        return os.path.normpath(os.path.join(STATIC, ref[len("/assets/"):]))
    if ref.startswith("/"):
        return None
    return os.path.normpath(os.path.join(STATIC, os.path.dirname(base), ref))


def closure(entries: list[str]) -> set[str]:
    """Everything reachable from these entry files by static reference."""
    seen: set[str] = set()
    stack = [os.path.normpath(os.path.join(STATIC, e)) for e in entries]
    while stack:
        cur = stack.pop()
        if cur in seen or not os.path.isfile(cur):
            continue
        seen.add(cur)
        if not cur.endswith(TEXT_EXT):
            continue
        body = read(cur)
        for ref in set(HTML_REF.findall(body) + MODULE_REF.findall(body) + ASSET_REF.findall(body)):
            target = resolve(cur, ref)
            if target and target.startswith(STATIC):
                stack.append(target)
    return seen


def grep(pattern: str, *paths: str) -> list[str]:
    """Lines outside the static tree that name a file, i.e. consumers a closure cannot see."""
    cmd = ["grep", "-rnE", pattern, "--include=*.go", "--include=*.kt", "--include=*.ts",
           "--include=*.tsx", "--include=*.lua", "--include=*.html", "--include=*.js",
           "--include=*.nix", "--include=*.sh", "--include=*.md", *paths]
    out = subprocess.run(cmd, cwd=REPO, capture_output=True, text=True).stdout
    return [ln for ln in out.splitlines() if ln.strip()]


def main() -> int:
    as_json = "--json" in sys.argv

    # Entry pages, and the three the parity doc says may be deleted.
    live = closure(["reader.html", "reader-readium.html", "login.html", "pair.html",
                    "404.html", "sw.js", "manifest.webmanifest"])
    legacy = closure(["editor.html", "import.html", "hermes.html"]) - live

    every = []
    for dirpath, _, names in os.walk(STATIC):
        if os.path.abspath(dirpath) == NEXT or dirpath.startswith(NEXT + os.sep):
            continue
        for name in names:
            every.append(os.path.normpath(os.path.join(dirpath, name)))

    # Anything the rest of the repo names by /assets/… URL: the Android WebView, the
    # React app, Go templates, the KOReader plugin.
    external: dict[str, list[str]] = {}
    for line in grep(r"/assets/[A-Za-z0-9._/-]+", "internal", "cmd", "android", "web", "scripts", "docs"):
        source = line.split(":", 1)[0]
        # References inside the static tree are the closure's job, not a client's.
        if source.startswith(("internal/web/static/", "android/app/build/")):
            continue
        # A test naming an asset is a fixture, not a client that breaks.
        if "_test.go" in source or "/test/" in source or "static_test/" in source:
            continue
        for ref in ASSET_REF.findall(line):
            name = ref[len("/assets/"):]
            external.setdefault(name, []).append(source)

    known_external = {os.path.normpath(os.path.join(STATIC, n)) for n in external}

    # An external consumer drags its own dependencies along: the Android WebView imports
    # /assets/hermes-avatar.js, which loads /assets/vendor/avatar/*. Those are not named by
    # any page here, so the page closure never reaches them — close over them separately.
    external_closure = closure([os.path.relpath(p, STATIC) for p in known_external
                                if os.path.isfile(p)]) if known_external else set()

    buckets: dict[str, list[str]] = {"live_page": [], "legacy_page": [], "external": [],
                                     "runtime": [], "unreferenced": []}
    for path in every:
        rel = os.path.relpath(path, STATIC)
        # Order matters: a shipped client outside this tree outranks any page here,
        # because that client keeps working after the legacy pages are deleted.
        if path in known_external:
            buckets["external"].append(rel)
        elif path in external_closure:
            buckets["external"].append(rel)
        elif path in live:
            buckets["live_page"].append(rel)
        elif path in legacy:
            buckets["legacy_page"].append(rel)
        elif rel in RUNTIME:
            buckets["runtime"].append(rel)
        else:
            buckets["unreferenced"].append(rel)

    def size(files: list[str]) -> float:
        total = sum(os.path.getsize(os.path.join(STATIC, f)) for f in files)
        return round(total / 1024, 1)

    if as_json:
        print(json.dumps({k: {"count": len(v), "kB": size(v), "files": sorted(v)}
                          for k, v in buckets.items()}, indent=1))
        return 0

    print(f"{'bucket':16} {'files':>6} {'size':>10}   meaning")
    meanings = {
        "live_page": "reachable from a page that still ships",
        "legacy_page": "only the three superseded pages need it",
        "external": "a client outside this tree fetches it (Android WebView, React app, Go)",
        "runtime": "a path assembled in code fetches it",
        "unreferenced": "nothing in the repo names it — verify a live request log before deleting",
    }
    for key in ("live_page", "legacy_page", "external", "runtime", "unreferenced"):
        f = buckets[key]
        print(f"{key:16} {len(f):>6} {size(f):>9} kB   {meanings[key]}")

    if buckets["external"]:
        print("\nexternal consumers (do NOT delete — these break a shipped client):")
        for rel in sorted(buckets["external"]):
            if rel in external:
                where = ", ".join(sorted(set(external[rel])))
            else:
                where = "loaded by one of the files above"
            print(f"  {rel:44} ← {where}")
    if buckets["unreferenced"]:
        print("\nunreferenced — check these against a real request log first:")
        for rel in sorted(buckets["unreferenced"]):
            print(f"  {rel}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
