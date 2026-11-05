#!/bin/sh
# Starts the helper with whichever Hermes Python environment is newest and has the `mcp` package.
# Hermes replaces its environments on every update (the folder names change), so a fixed path breaks; this finds the current one.
# Usage (as the MCP server command): run.sh /path/to/tools/hermes-home/server.py
for python in $(ls -t "$HOME"/.hermes/installs/*/environments/*/venv/bin/python 2>/dev/null); do
  if "$python" -c "import mcp.server.mcpserver" 2>/dev/null; then
    exec "$python" "$@"
  fi
done
echo "hermes-home: no Hermes Python environment with the mcp package was found under ~/.hermes/installs" >&2
exit 1
