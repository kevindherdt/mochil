#!/usr/bin/env python3
"""Read-only list of what a Hermes profile has installed, for BoboBooks' Settings page.

It runs Hermes's own list commands and serves only names, status and source as JSON on GET /inventory. It never
changes anything and holds no Hermes password. See README.md.
"""
import argparse
import hmac
import http.server
import json
import os
import re
import shutil
import subprocess
import threading
import time
from urllib.parse import unquote_plus

CACHE_SECONDS = 60
CATALOG_SECONDS = 600
INSTALLABLE_TIERS = ("official", "verified")  # community entries are shown but never installed from here
NAME_PATTERN = re.compile(r"^[a-z0-9][a-z0-9._-]{0,80}$")
IDENTIFIER_PATTERN = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._/-]{0,160}$")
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


def parse_catalog(text):
    """Rows of `hermes plugins browse`: name, category, tier, description, pinned, capabilities."""
    rows = []
    for line in text.splitlines():
        if "│" not in line:
            continue
        cells = [c.strip() for c in line.strip().strip("│").split("│")]
        if len(cells) < 6 or cells[0] in ("Name", "") or not cells[2]:
            continue
        rows.append({"name": cells[0], "category": cells[1], "tier": cells[2], "description": cells[3],
                     "capabilities": "" if cells[5] == "—" else cells[5], "installable": cells[2] in INSTALLABLE_TIERS})
    return rows


_catalog = {"at": 0.0, "rows": []}


def plugin_catalog(binary, profile):
    with _lock:
        if not _catalog["rows"] or time.time() - _catalog["at"] > CATALOG_SECONDS:
            _catalog["rows"], _catalog["at"] = parse_catalog(run(binary, profile, "plugins", "browse")), time.time()
        return _catalog["rows"]


def search_plugins(binary, profile, query, limit=60):
    query = query.strip().lower()
    installed = {p["name"] for p in cached(binary, profile)["plugins"]}
    rows = [dict(r, installed=r["name"] in installed) for r in plugin_catalog(binary, profile)
            if not query or query in r["name"].lower() or query in r["description"].lower() or query in r["category"].lower()]
    rows.sort(key=lambda r: (not r["installable"], r["name"]))  # reviewed ones first
    return rows[:limit]


def search_skills(binary, profile, query, limit=30):
    query = query.strip()
    if len(query) < 2:
        return []
    try:
        items = json.loads(run(binary, profile, "skills", "search", query, "--source", "official", "--json", "--limit", str(limit)))
    except ValueError:
        return []
    return [{"name": str(i.get("name", "")), "identifier": str(i.get("identifier", "")), "source": str(i.get("source", "")),
             "description": str(i.get("description") or "")[:240], "installable": i.get("source") == "official"}
            for i in items if isinstance(i, dict) and i.get("name") and i.get("identifier")]


def profile_key(profile):
    """The profile's own API key, read here on the host so BoboBooks needs no second secret."""
    try:
        with open(os.path.expanduser("~/.hermes/profiles/%s/.env" % profile), encoding="utf-8") as handle:
            for line in handle:
                if line.startswith("API_SERVER_KEY="):
                    return line.split("=", 1)[1].strip().strip('"').strip("'")
    except OSError:
        pass
    return ""


def install(binary, profile, kind, name):
    """Installs one reviewed entry, left disabled. Returns (ok, message)."""
    if kind == "plugin":
        if not NAME_PATTERN.match(name):
            return False, "That is not a plugin name"
        row = next((r for r in plugin_catalog(binary, profile) if r["name"] == name), None)
        if row is None or not row["installable"]:
            return False, "Only official or verified plugins from the catalog can be installed here"
        command = ["plugins", "install", name, "--no-enable"]
    elif kind == "skill":
        if not IDENTIFIER_PATTERN.match(name):
            return False, "That is not a skill identifier"
        found = [s for s in search_skills(binary, profile, name.split("/")[-1], 50) if s["identifier"] == name and s["installable"]]
        if not found:
            return False, "Only official skills can be installed here"
        command = ["skills", "install", name, "--yes"]
    else:
        return False, "Unknown kind"
    try:
        out = subprocess.run([binary, "-p", profile, *command], capture_output=True, text=True, timeout=300,
                             env=dict(os.environ, COLUMNS="200", NO_COLOR="1"))
    except subprocess.TimeoutExpired:
        return False, "The install took too long"
    with _lock:
        _cache["value"] = None
    tail = (out.stdout + out.stderr).strip()[-600:]
    return out.returncode == 0, tail or ("Installed" if out.returncode == 0 else "The install failed")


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
        def reply(self, value, status=200):
            body = json.dumps(value).encode()
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self):
            path, _, query = self.path.partition("?")
            params = dict(p.split("=", 1) for p in query.split("&") if "=" in p)
            q = unquote_plus(params.get("q", ""))[:80]
            try:
                if path == "/inventory":
                    self.reply(cached(binary, profile))
                elif path == "/catalog/plugins":
                    self.reply({"items": search_plugins(binary, profile, q)})
                elif path == "/catalog/skills":
                    self.reply({"items": search_skills(binary, profile, q)})
                else:
                    self.send_error(404)
            except Exception:
                self.send_error(502, "Hermes did not answer")

        def do_POST(self):
            if self.path != "/install":
                self.send_error(404)
                return
            key = profile_key(profile)
            given = self.headers.get("Authorization", "")
            if not key or not hmac.compare_digest(given, "Bearer " + key):
                self.send_error(403, "Not allowed")
                return
            try:
                size = int(self.headers.get("Content-Length", "0"))
                request = json.loads(self.rfile.read(min(size, 2048)) or b"{}")
                ok, message = install(binary, profile, str(request.get("kind", "")), str(request.get("name", "")))
            except Exception:
                self.send_error(400)
                return
            self.reply({"ok": ok, "message": message})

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
