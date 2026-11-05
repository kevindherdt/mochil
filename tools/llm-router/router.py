"""A small router in front of Lyana's language model.

The main model is on the desktop, which is off at night. Without this, every message first waits for the desktop to
time out (30 s, three tries) before Hermes moves to the backup model on the Mac. This router checks the desktop every
few seconds and sends each request to whichever machine is up. When the desktop is down it also asks the Mac to read
the long shared prompt ahead of time, so the first message of the night is not the slow one.

Optionally a model that runs on this server sits between them (LOCAL, LOCAL_MODEL_MAP): when the desktop is down and
that model answers, it is used before the Mac, so the night does not depend on another machine at all.

Environment: PRIMARY (http://host:port), FALLBACK (http://host:port), MODEL_MAP (primary=fallback, ...), PORT,
and optionally LOCAL (http://host:port) with LOCAL_MODEL_MAP (primary=local, ...).
Only the standard library is used.
"""
import http.client
import http.server
import json
import os
import socketserver
import threading
import time
import urllib.parse

PRIMARY = os.environ.get("PRIMARY", "http://192.168.50.20:1234")
FALLBACK = os.environ.get("FALLBACK", "http://192.168.50.249:11434")
MODEL_MAP = dict(p.split("=", 1) for p in os.environ.get("MODEL_MAP", "gemma-4-mochi=qwen3.5:4b").split(",") if "=" in p)
LOCAL = os.environ.get("LOCAL", "")  # empty: no model on this server, desktop then Mac as before
LOCAL_MODEL_MAP = dict(p.split("=", 1) for p in os.environ.get("LOCAL_MODEL_MAP", "gemma-4-mochi=maternion/ling-3.0-tiny:8b").split(",") if "=" in p)
PORT = int(os.environ.get("PORT", "1235"))
STATE_FILE = os.environ.get("STATE_FILE", os.path.expanduser("~/.hermes/llm-router-prefix.json"))
CHECK_EVERY = 5.0
PRIME_EVERY = 900.0


def split_url(url):
    parts = urllib.parse.urlsplit(url)
    return parts.hostname, parts.port or (443 if parts.scheme == "https" else 80)


def rewrite_body(body, model_map):
    """The request body for the backup machine: the same request with the backup model's name."""
    try:
        data = json.loads(body)
    except ValueError:
        return body
    if isinstance(data, dict) and data.get("model") in model_map:
        data["model"] = model_map[data["model"]]
        return json.dumps(data).encode()
    return body


def priming_request(prefix, model):
    """A one-token request that shares its long start (system message and tools) with real chat requests."""
    return {"model": model, "stream": False, "max_tokens": 1, "tools": prefix.get("tools"),
            "messages": [prefix["system"], {"role": "user", "content": "hi"}]}


def capture_prefix(body):
    """The shared start of a chat request, or None when it has no system message."""
    try:
        data = json.loads(body)
    except ValueError:
        return None
    messages = data.get("messages") if isinstance(data, dict) else None
    if not messages or messages[0].get("role") != "system" or not data.get("tools"):
        return None  # side requests (titles, summaries) have no tools and a tiny prompt: not worth preparing
    return {"system": messages[0], "tools": data.get("tools")}


class State:
    def __init__(self):
        self.up = True
        self.local_up = False
        self.changed = time.time()
        self.lock = threading.Lock()

    def set(self, up):
        with self.lock:
            if up != self.up:
                self.up, self.changed = up, time.time()
                log("desktop is now %s" % ("UP, using the desktop model" if up else "DOWN, using the Mac"))
                return True
        return False


state = State()
last_prefix = None


def log(message):
    print(time.strftime("%H:%M:%S"), message, flush=True)


def backup():
    """Where requests go while the desktop is down, and the model names to use there."""
    if LOCAL and state.local_up:
        return LOCAL, LOCAL_MODEL_MAP
    return FALLBACK, MODEL_MAP


def local_answers(timeout=1.5):
    return bool(LOCAL) and primary_answers(timeout, LOCAL)


def primary_answers(timeout=1.5, url=None):
    host, port = split_url(url or PRIMARY)
    try:
        connection = http.client.HTTPConnection(host, port, timeout=timeout)
        connection.request("GET", "/v1/models")
        ok = connection.getresponse().status < 500
        connection.close()
        return ok
    except (OSError, http.client.HTTPException):
        return False


def prime_the_mac():
    prefix = last_prefix
    if not prefix:
        return
    target, names = backup()
    host, port = split_url(target)
    model = next(iter(names.values()), "")
    try:
        started = time.time()
        connection = http.client.HTTPConnection(host, port, timeout=300)
        connection.request("POST", "/v1/chat/completions", json.dumps(priming_request(prefix, model)), {"Content-Type": "application/json"})
        connection.getresponse().read()
        connection.close()
        log("%s has read the shared prompt ahead of time (%.0f s)" % ("this server" if target == LOCAL else "the Mac", time.time() - started))
    except (OSError, http.client.HTTPException) as error:
        log("could not prepare %s: %s" % ("this server" if target == LOCAL else "the Mac", error))


def watcher():
    primed = 0.0
    while True:
        up = primary_answers()
        state.set(up)
        if LOCAL:
            was = state.local_up
            state.local_up = local_answers()
            if state.local_up != was:
                log("the model on this server is now %s" % ("UP" if state.local_up else "DOWN"))
        if not up and time.time() - primed > PRIME_EVERY:
            primed = time.time()
            prime_the_mac()
        if up:
            primed = 0.0
        time.sleep(CHECK_EVERY)


class Handler(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def _send(self, status, body, content_type="application/json"):
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/router/status":
            return self._send(200, json.dumps({"desktop_up": state.up, "local_up": state.local_up, "since": int(state.changed), "primed": bool(last_prefix)}).encode())
        self._forward(b"")

    def do_POST(self):
        length = int(self.headers.get("Content-Length") or 0)
        self._forward(self.rfile.read(length))

    def _forward(self, body):
        global last_prefix
        use_primary = state.up
        if use_primary and self.path.endswith("/chat/completions"):
            prefix = capture_prefix(body)
            if prefix:
                last_prefix = prefix
                try:
                    with open(STATE_FILE, "w") as handle:
                        json.dump(prefix, handle)
                except OSError:
                    pass
        for attempt in (0, 1, 2):
            target, names = (PRIMARY, {}) if use_primary else backup()
            payload = body if use_primary else rewrite_body(body, names)
            host, port = split_url(target)
            try:
                connection = http.client.HTTPConnection(host, port, timeout=600)
                headers = {k: v for k, v in self.headers.items() if k.lower() not in ("host", "content-length", "connection")}
                connection.request(self.command, self.path, payload or None, headers)
                response = connection.getresponse()
            except (OSError, http.client.HTTPException):
                if use_primary and attempt == 0:  # the desktop went away mid-way: use the backup for this request
                    state.set(False)
                    use_primary = False
                    continue
                if target == LOCAL and LOCAL:  # the model on this server went away: the Mac takes this request
                    state.local_up = False
                    log("the model on this server stopped answering, using the Mac")
                    continue
                return self._send(502, b'{"error":"The language model is not reachable"}')
            self.send_response(response.status)
            for key, value in response.getheaders():
                if key.lower() not in ("transfer-encoding", "connection", "content-length"):
                    self.send_header(key, value)
            self.send_header("Transfer-Encoding", "chunked")
            self.end_headers()
            try:
                while True:
                    chunk = response.read1(8192) if hasattr(response, "read1") else response.read(8192)
                    if not chunk:
                        break
                    self.wfile.write(b"%x\r\n%s\r\n" % (len(chunk), chunk))
                    self.wfile.flush()
                self.wfile.write(b"0\r\n\r\n")
            except (OSError, http.client.HTTPException):
                pass
            finally:
                connection.close()
            return


class Server(socketserver.ThreadingMixIn, http.server.HTTPServer):
    daemon_threads = True
    allow_reuse_address = True

    def handle_error(self, request, client_address):
        pass  # a client that hangs up mid-request is normal, and its traceback only fills the log


def main():
    global last_prefix
    try:
        with open(STATE_FILE) as handle:
            last_prefix = json.load(handle)
    except (OSError, ValueError):
        pass
    state.up = primary_answers()
    log("router on port %d; desktop is %s" % (PORT, "up" if state.up else "down"))
    threading.Thread(target=watcher, daemon=True).start()
    Server(("127.0.0.1", PORT), Handler).serve_forever()


if __name__ == "__main__":
    main()
