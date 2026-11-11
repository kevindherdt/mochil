# Hindsight (memory for Hermes)

Start: `docker compose -f hindsight/compose.yaml up -d` from the app folder.
Memories are in `hindsight/data/` (git-ignored). Never delete that folder unless you mean to erase her memory.

Hermes setting (`~/.hermes/hindsight/config.json`, per profile): `"mode": "local_external"`, `"api_url": "http://localhost:8888"`.
Give each profile its own `bank_id` (for example `hermes` for the coding agent, `lyana` for the companion).

## LLM provider (model-agnostic, multi-tier fallback)

Hindsight uses an LLM to extract facts on every `retain`. `compose.yaml` wires up to three tiers
(primary + two fallbacks), tried in order on failure (`HINDSIGHT_API_LLM_STRATEGY: failover`).
None of this needs editing `compose.yaml` — override any of it in `./.env` (git-ignored at the repo
root; never commit a real key there).

Defaults out of the box: tier 0 = mac-mini (Ollama, LAN), tier 1 = gaming-pc (LM Studio, LAN),
tier 2 = empty (skipped until you fill it in).

To add a real cloud provider as a fallback (your own Anthropic/OpenAI key — separate from
whatever login Hermes itself uses), add to `./.env`:

```
HINDSIGHT_LLM_2_PROVIDER=anthropic
HINDSIGHT_LLM_2_MODEL=claude-haiku-5-5
HINDSIGHT_LLM_2_KEY=sk-ant-...
```

(or `HINDSIGHT_LLM_PROVIDER`/`_1_` to replace tier 0/1 instead of adding tier 2). Supported
`PROVIDER` values include `openai`, `anthropic`, `gemini`, `chatgpt`, `claude-code` (drives a
logged-in CLI instead of a metered key), `groq`, `deepseek`, `bedrock`, `vertexai`, `openrouter`,
`ollama`, `lmstudio`, `llamacpp`, and any OpenAI-compatible endpoint via `_BASE_URL`. Leave
`_BASE_URL` unset for a hosted provider — Hindsight uses that provider's own default endpoint;
only set it for a self-hosted OpenAI-compatible server.

After changing `.env`: `docker compose -f hindsight/compose.yaml up -d` (recreates the container
with the new env — `.env` values are NOT hot-reloaded).

Backup: stop the container, copy `hindsight/data/`, start it again.
