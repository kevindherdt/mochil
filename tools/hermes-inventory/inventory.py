#!/usr/bin/env python3
"""Read-only list of what a Hermes profile has installed, for BoboBooks' Settings page.

It runs Hermes's own list commands and serves only names, status and source as JSON on GET /inventory. It never
changes anything and holds no Hermes password. See README.md.
"""
import argparse
import http.server
import json
import os
import re
import shutil
import subprocess
import threading
import time

CACHE_SECONDS = 60
_cache = {"at": 0.0, "value": None}
_lock = threading.Lock()


def find_hermes():
    found = shutil.which("hermes")
    if found:
        return found
    base = os.path.expanduser("~/.hermes/installs")
    for root, _dirs, files in os.walk(base):
        if "hermes" in files and root.endswith("venv/bin"):
            return os.path.join(root, "hermes")
    return None


def run(binary, profile, *args):
    env = dict(os.environ, COLUMNS="220", NO_COLOR="1")
    out = subprocess.run([binary, "-p", profile, *args], capture_output=True, text=True, timeout=60, env=env)
    return out.stdout


def parse_plugins(text):
    try:
        items = json.loads(text)
    except ValueError:
        return []
    return [
        {"name": str(i.get("name", "")), "status": str(i.get("status", "")), "version": str(i.get("version") or ""),
         "source": str(i.get("source", "")), "description": str(i.get("description") or "")[:240]}
        for i in items if isinstance(i, dict) and i.get("name")
    ]


def parse_skills(text):
    """Rows of the skills table: name, category, source, trust, status."""
    rows = []
    for line in text.splitlines():
        if "│" not in line:
            continue
        cells = [c.strip() for c in line.strip().strip("│").split("│")]
        if len(cells) < 5 or cells[0] in ("Name", ""):
            continue
        rows.append({"name": cells[0], "category": cells[1], "source": cells[2], "status": cells[4]})
    return rows


def parse_mcp(text):
    rows = []
    for line in text.splitlines():
        match = re.match(r"^\s+([A-Za-z0-9_.-]+)\s+(\S.*?)\s{2,}(\S+)\s+(?:[✓✗x\-]\s*)?(enabled|disabled)\s*$", line)
        if match and match.group(1) != "Name":
            rows.append({"name": match.group(1), "tools": match.group(3), "status": match.group(4)})
    return rows


def collect(binary, profile):
    return {
        "profile": profile,
        "plugins": parse_plugins(run(binary, profile, "plugins", "list", "--json")),
        "skills": parse_skills(run(binary, profile, "skills", "list")),
        "mcp": parse_mcp(run(binary, profile, "mcp", "list")),
    }


def cached(binary, profile):
    with _lock:
        if _cache["value"] is None or time.time() - _cache["at"] > CACHE_SECONDS:
            _cache["value"], _cache["at"] = collect(binary, profile), time.time()
        return _cache["value"]


def make_handler(binary, profile):
    class Handler(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path.split("?")[0] != "/inventory":
                self.send_error(404)
                return
            try:
                body = json.dumps(cached(binary, profile)).encode()
            except Exception:
                self.send_error(502, "Hermes did not answer")
                return
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *args):
            pass

    return Handler


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--profile", default="companion")
    parser.add_argument("--bind", default=os.environ.get("INVENTORY_BIND", "127.0.0.1"))
    parser.add_argument("--port", type=int, default=int(os.environ.get("INVENTORY_PORT", "8643")))
    args = parser.parse_args()
    binary = find_hermes()
    if not binary:
        raise SystemExit("hermes was not found")
    http.server.ThreadingHTTPServer((args.bind, args.port), make_handler(binary, args.profile)).serve_forever()


if __name__ == "__main__":
    main()
