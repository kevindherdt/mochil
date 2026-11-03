# Hindsight (memory for Hermes)

Start: `docker compose -f hindsight/compose.yaml up -d` from the app folder.
Memories are in `hindsight/data/` (git-ignored). Never delete that folder unless you mean to erase her memory.

Hermes setting (`~/.hermes/hindsight/config.json`, per profile): `"mode": "local_external"`, `"api_url": "http://localhost:8888"`.
Give each profile its own `bank_id` (for example `hermes` for the coding agent, `lyana` for the companion).

Backup: stop the container, copy `hindsight/data/`, start it again.
