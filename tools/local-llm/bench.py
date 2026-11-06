"""How fast is the model on this CPU? Measures what matters for Hermes: reading a long prompt, and writing an answer.

    python3 tools/local-llm/bench.py [model] [url]

Prints prompt-reading speed (tokens/s, with a ~6000-token prompt like Hermes' shared start), the time to first reply,
and writing speed (tokens/s). The second run reuses the first's prompt cache, as real chats do.
"""
import json
import sys
import time
import urllib.error
import urllib.request

model = sys.argv[1] if len(sys.argv) > 1 else "maternion/ling-3.0-tiny:8b"
base = (sys.argv[2] if len(sys.argv) > 2 else "http://127.0.0.1:11435").rstrip("/")
filler = ("You are a warm, helpful companion. Keep answers short and natural. " * 1)
system = (filler + "Rules: be kind, remember what matters, never invent facts. ") * 220  # roughly 6000 tokens


def ask(user, num_predict=120):
    body = json.dumps({"model": model, "stream": False, "keep_alive": -1, "options": {"num_predict": num_predict, "num_ctx": 8192},
                       "messages": [{"role": "system", "content": system}, {"role": "user", "content": user}]}).encode()
    request = urllib.request.Request(base + "/api/chat", body, {"Content-Type": "application/json"})
    started = time.time()
    try:
        with urllib.request.urlopen(request, timeout=1800) as response:
            data = json.load(response)
    except urllib.error.HTTPError as error:
        sys.exit("The server refused the request (%d): %s" % (error.code, error.read()[:300].decode("utf-8", "replace")))
    return data, time.time() - started


def rate(count, nanoseconds):
    return count / (nanoseconds / 1e9) if nanoseconds else 0.0


for label, user in (("first message (prompt read from scratch)", "Say hello and tell me one thing about tea."),
                    ("second message (prompt already cached)", "Now tell me one thing about coffee.")):
    data, seconds = ask(user)
    print("%s\n  total %.1f s | prompt %d tokens at %.0f tokens/s | answer %d tokens at %.1f tokens/s" % (
        label, seconds, data.get("prompt_eval_count", 0), rate(data.get("prompt_eval_count", 0), data.get("prompt_eval_duration", 0)),
        data.get("eval_count", 0), rate(data.get("eval_count", 0), data.get("eval_duration", 0))))
