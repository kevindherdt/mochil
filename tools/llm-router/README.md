# llm-router

Sends Lyana's language-model requests to the desktop when it answers, and to the Mac when it does not, so a message at
night does not wait for the desktop to time out. While the desktop is down it also asks the Mac to read the shared
prompt ahead of time. Standard library only.

Install (user service):

    cp llm-router.service ~/.config/systemd/user/ && systemctl --user daemon-reload && systemctl --user enable --now llm-router
    curl http://127.0.0.1:1235/router/status

Then point the companion profile's `model.base_url` at `http://127.0.0.1:1235/v1` (the model name stays `gemma-4-mochi`).
To undo: put `http://192.168.50.20:1234/v1` back and stop the service. Tests: `python3 -m unittest test_router`.

Optional middle step: set `LOCAL=http://127.0.0.1:11435` (and `LOCAL_MODEL_MAP`) to use a model running on this server
(`tools/local-llm`) before the Mac when the desktop is down. `/router/status` then also reports `local_up`.
