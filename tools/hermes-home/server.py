"""MCP server for Hermes: three safe home actions (see home.py). Started by Hermes from its config.yaml."""
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
try:
    from mcp.server.mcpserver import MCPServer as Server  # mcp 2.x, what Hermes ships
except ImportError:  # mcp 1.x
    from mcp.server.fastmcp import FastMCP as Server  # noqa: E402

import home  # noqa: E402

server = Server("home")
_home = None


def actions():
    global _home
    if _home is None:
        _home = home.from_env()
    return _home


def safely(call):
    try:
        return call()
    except Exception as error:  # reported to Lyana as text, never a crash
        return "That did not work: %s" % (str(error)[:200] or type(error).__name__)


@server.tool()
def play_radio(station: str, room: str = "living room", volume: float = 0.15, country: str = "") -> str:
    """Play an internet radio station on a speaker. Handles muting, the quiet volume and unmuting itself, and checks
    that it is really playing. `station` is a name (any country; add a 2-letter `country` such as BE or NL to narrow
    it) or a direct stream address. Volume is 0 to 1 and is never louder than 0.3."""
    return safely(lambda: actions().play_radio(station, room, volume, country))


@server.tool()
def stop_music(room: str = "living room") -> str:
    """Stop whatever is playing on a speaker."""
    return safely(lambda: actions().stop_music(room))


@server.tool()
def set_speaker_volume(volume: float, room: str = "living room") -> str:
    """Set a speaker's volume (0 to 1, never louder than 0.3)."""
    return safely(lambda: actions().set_volume(volume, room))


if __name__ == "__main__":
    server.run()
