import http.client
import http.server
import json
import threading
import unittest

import router


def fake(name, port_holder, seen):
    class H(http.server.BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"
        def log_message(self, *a): pass
        def do_GET(self):
            body = b'{"data":[{"id":"m"}]}'
            self.send_response(200); self.send_header("Content-Length", str(len(body))); self.end_headers(); self.wfile.write(body)
        def do_POST(self):
            data = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
            seen.append((name, data.get("model")))
            self.send_response(200); self.send_header("Content-Type", "text/event-stream"); self.send_header("Transfer-Encoding", "chunked"); self.end_headers()
            for piece in (b"data: one\n\n", b"data: two\n\n", b"data: [DONE]\n\n"):
                self.wfile.write(b"%x\r\n%s\r\n" % (len(piece), piece)); self.wfile.flush()
            self.wfile.write(b"0\r\n\r\n")
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
    port_holder.append(server.server_address[1])
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return server


class RouterTest(unittest.TestCase):
    def setUp(self):
        self.seen, ports = [], []
        self.primary = fake("pc", ports, self.seen)
        self.mac = fake("mac", ports, self.seen)
        router.PRIMARY, router.FALLBACK = "http://127.0.0.1:%d" % ports[0], "http://127.0.0.1:%d" % ports[1]
        router.STATE_FILE = "/dev/null"
        router.state.up = True
        self.front = router.Server(("127.0.0.1", 0), router.Handler)
        threading.Thread(target=self.front.serve_forever, daemon=True).start()

    def tearDown(self):
        for s in (self.front, self.primary, self.mac):
            s.shutdown(); s.server_close()

    def ask(self, model="gemma-4-mochi"):
        c = http.client.HTTPConnection("127.0.0.1", self.front.server_address[1], timeout=10)
        c.request("POST", "/v1/chat/completions", json.dumps({"model": model, "tools": [{"t": 1}], "messages": [{"role": "system", "content": "s"}, {"role": "user", "content": "hi"}]}), {"Content-Type": "application/json"})
        r = c.getresponse()
        return r.status, r.read()

    def test_the_desktop_is_used_when_it_is_up_and_the_stream_comes_through_whole(self):
        status, body = self.ask()
        self.assertEqual(status, 200)
        self.assertIn(b"data: one", body); self.assertIn(b"[DONE]", body)
        self.assertEqual(self.seen, [("pc", "gemma-4-mochi")])

    def test_the_mac_gets_the_request_with_its_own_model_name_when_the_desktop_is_down(self):
        router.state.up = False
        status, _ = self.ask()
        self.assertEqual(status, 200)
        self.assertEqual(self.seen, [("mac", "qwen3.5:4b")])

    def test_a_desktop_that_dies_mid_way_falls_back_for_that_request(self):
        self.primary.shutdown(); self.primary.server_close()
        status, _ = self.ask()
        self.assertEqual(status, 200)
        self.assertEqual(self.seen, [("mac", "qwen3.5:4b")])
        self.assertFalse(router.state.up)

    def with_local(self):
        ports = []
        self.local = fake("local", ports, self.seen)
        router.LOCAL = "http://127.0.0.1:%d" % ports[0]
        router.LOCAL_MODEL_MAP = {"gemma-4-mochi": "ling-local"}
        self.addCleanup(lambda: (setattr(router, "LOCAL", ""), setattr(router.state, "local_up", False)))
        return self.local

    def test_the_model_on_this_server_comes_before_the_mac_when_the_desktop_is_down(self):
        local = self.with_local()
        self.addCleanup(lambda: (local.shutdown(), local.server_close()))
        router.state.up, router.state.local_up = False, True
        self.assertEqual(self.ask()[0], 200)
        self.assertEqual(self.seen, [("local", "ling-local")])

    def test_the_desktop_still_wins_when_it_is_up(self):
        local = self.with_local()
        self.addCleanup(lambda: (local.shutdown(), local.server_close()))
        router.state.local_up = True
        self.ask()
        self.assertEqual(self.seen, [("pc", "gemma-4-mochi")])

    def test_a_local_model_that_dies_mid_way_falls_back_to_the_mac(self):
        local = self.with_local()
        local.shutdown(); local.server_close()
        router.state.up, router.state.local_up = False, True
        self.assertEqual(self.ask()[0], 200)
        self.assertEqual(self.seen, [("mac", "qwen3.5:4b")])
        self.assertFalse(router.state.local_up)

    def test_without_a_local_model_nothing_changes(self):
        router.state.up, router.state.local_up = False, True  # a stale flag is ignored while LOCAL is empty
        self.ask()
        self.assertEqual(self.seen, [("mac", "qwen3.5:4b")])

    def test_the_pieces(self):
        body = json.dumps({"model": "gemma-4-mochi", "messages": [{"role": "system", "content": "s"}], "tools": [{"a": 1}]}).encode()
        self.assertEqual(json.loads(router.rewrite_body(body, {"gemma-4-mochi": "q"}))["model"], "q")
        self.assertEqual(router.rewrite_body(b"not json", {}), b"not json")
        prefix = router.capture_prefix(body)
        self.assertEqual(prefix["tools"], [{"a": 1}])
        request = router.priming_request(prefix, "q")
        self.assertEqual(request["max_tokens"], 1)
        self.assertEqual(request["messages"][0], {"role": "system", "content": "s"})
        self.assertIsNone(router.capture_prefix(json.dumps({"messages": [{"role": "user", "content": "x"}]}).encode()))
        self.assertIsNone(router.capture_prefix(json.dumps({"messages": [{"role": "system", "content": "tiny"}]}).encode()))


if __name__ == "__main__":
    unittest.main()
