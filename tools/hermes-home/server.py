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


@server.tool()
def pause_music(room: str = "living room") -> str:
    """Pause the music on a speaker (it can be resumed)."""
    return safely(lambda: actions().pause_music(room))


@server.tool()
def resume_music(room: str = "living room") -> str:
    """Continue paused music on a speaker."""
    return safely(lambda: actions().resume_music(room))


@server.tool()
def volume_up(room: str = "living room") -> str:
    """A little louder (5 points), never above 30 percent."""
    return safely(lambda: actions().change_volume("up", room))


@server.tool()
def volume_down(room: str = "living room") -> str:
    """A little quieter (5 points)."""
    return safely(lambda: actions().change_volume("down", room))


@server.tool()
def mute_speaker(muted: bool = True, room: str = "living room") -> str:
    """Mute (muted true) or unmute (muted false) a speaker without stopping the music."""
    return safely(lambda: actions().set_muted(muted, room))


@server.tool()
def whats_playing(room: str = "") -> str:
    """What the speakers are playing right now, with volume. Leave `room` empty to check all of them."""
    return safely(lambda: actions().whats_playing(room))


if __name__ == "__main__":
    server.run()
