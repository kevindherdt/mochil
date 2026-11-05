# local-llm

Runs a small model (Ling 3.0 tiny 8B, the same one the Mac serves) on this server's CPU with Ollama. It is an optional
third place for the router: desktop first, then this server, then the Mac.

1. Start it: `docker compose -f tools/local-llm/compose.yaml up -d`
2. Download the model once: `docker exec local-llm ollama pull maternion/ling-3.0-tiny:8b`
3. Measure: `python3 tools/local-llm/bench.py`. Look at "answer tokens/s" (a chat feels fine from about 8) and at the
   first message (the long shared prompt is read once, then cached).
4. If it is fast enough, let the router use it: add `Environment=LOCAL=http://127.0.0.1:11435` to
   `tools/llm-router/llm-router.service`, copy it to `~/.config/systemd/user/`, then
   `systemctl --user daemon-reload && systemctl --user restart llm-router`. Check `curl http://127.0.0.1:1235/router/status`
   shows `"local_up": true`.

To undo: remove the `LOCAL` line and restart the router; `docker compose -f tools/local-llm/compose.yaml down`.
The model stays loaded in memory (about 6 GB) while the container runs.
