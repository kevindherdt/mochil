# Hermes inventory helper

A small, read-only helper that lets BoboBooks show **what a Hermes profile has installed** (plugins, skills and tool
servers) in Settings, Hermes, "What she has installed". Hermes does not offer this list over its API, so the helper
runs Hermes's own list commands and serves only names, status and source as JSON.

- It cannot change anything and holds no Hermes password or key.
- `GET /inventory` returns `{profile, plugins, skills, mcp}`. The answer is cached for 60 seconds.
- BoboBooks reads it from the Hermes host on port 8643, or from `hermes.inventory_url` if you set that.

Run it by hand to try it:

    INVENTORY_BIND=0.0.0.0 python3 tools/hermes-inventory/inventory.py --profile companion

Bind to an address BoboBooks can reach (the same machine address you use for Hermes). The list is only names, so keep
it on your home network; do not expose the port to the internet.

To keep it running, install `hermes-inventory.service` as a user service (see the file).
