"""Home actions for Lyana: play a radio station, stop, set the volume.

Why this exists: Google/Cast speakers play a loud connection sound at their last volume, and a small model does not
reliably follow a four-step routine. So the routine lives here, in code: mute, play, wait for it to start, set a quiet
volume, unmute, and check the result. It can only touch the speakers listed in HOME_SPEAKERS, and never goes louder
than MAX_VOLUME. Reads HASS_URL and HASS_TOKEN from the environment; the token is never printed or returned.
"""
import contextlib
import json
import os
import socket
import time
import urllib.error
import urllib.parse
import urllib.request

MAX_VOLUME = 0.3
DEFAULT_VOLUME = 0.15
# Direct addresses that were checked to play. Any other station is looked up in the public Radio Browser directory.
KNOWN_STATIONS = {
    "studio brussel": "http://icecast.vrtcdn.be/stubru-high.mp3",
    "stubru": "http://icecast.vrtcdn.be/stubru-high.mp3",
    "radio 1": "http://icecast.vrtcdn.be/radio1-high.mp3",
    "klara": "http://icecast.vrtcdn.be/klara-high.mp3",
    "mnm": "http://icecast.vrtcdn.be/mnm-high.mp3",
}
DIRECTORIES = ["de1", "de2", "nl1", "at1", "fi1"]  # mirrors of the public Radio Browser directory
DIRECTORY = "https://{mirror}.api.radio-browser.info/json/stations/byname/"
HOME_COUNTRIES = ["BE", "NL"]  # preferred when the request does not say where a station is from


@contextlib.contextmanager
def ipv4_only():
    """This machine has no working IPv6 route, and some mirrors answer on it first, so only use IPv4 here."""
    real = socket.getaddrinfo
    socket.getaddrinfo = lambda host, port, family=0, *a, **k: real(host, port, socket.AF_INET, *a, **k)
    try:
        yield
    finally:
        socket.getaddrinfo = real


def speakers_from_env(text):
    """'living room=media_player.living_room_speaker,bedroom=media_player.bedroom_jbl_2' -> {'living room': entity}."""
    rooms = {}
    for part in (text or "").split(","):
        name, _, entity = part.partition("=")
        if name.strip() and entity.strip().startswith("media_player."):
            rooms[name.strip().lower()] = entity.strip()
    return rooms


def clamp_volume(value):
    try:
        number = float(value)
    except (TypeError, ValueError):
        return DEFAULT_VOLUME
    return max(0.0, min(MAX_VOLUME, number))


def pick_station(results, query="", country="", preferred=None):
    """The best directory match. A named country wins, then the home countries, then a name that matches exactly,
    then the most listened to, then the best bitrate."""
    usable = [s for s in results if s.get("url_resolved") and s.get("lastcheckok", 1)]
    if not usable:
        return None
    order = [country.upper()] if country else list(preferred or [])
    wanted = query.strip().lower()

    def score(s):
        code = (s.get("countrycode") or "").upper()
        place = order.index(code) if code in order else len(order)
        name = (s.get("name") or "").strip().lower()
        match = 0 if name == wanted else 1 if name.startswith(wanted) else 2
        return (place, match, -int(s.get("clickcount") or 0), -int(s.get("bitrate") or 0))

    return sorted(usable, key=score)[0]


class Home:
    def __init__(self, base_url, token, speakers, fetch_json=None, sleep=time.sleep):
        self.base = base_url.rstrip("/")
        self.token = token
        self.speakers = speakers
        self.fetch_json = fetch_json or self._fetch_json
        self.sleep = sleep

    # -- plumbing -----------------------------------------------------------------------------------------------
    def _request(self, method, path, body=None):
        data = json.dumps(body).encode() if body is not None else None
        request = urllib.request.Request(self.base + path, data=data, method=method, headers={
            "Authorization": "Bearer " + self.token, "Content-Type": "application/json"})
        with urllib.request.urlopen(request, timeout=15) as response:
            return json.loads(response.read() or b"null")

    def _fetch_json(self, url):
        """`url` has {mirror} where the mirror goes; the next mirror is tried when one does not answer."""
        last = None
        for mirror in DIRECTORIES:
            try:
                with ipv4_only(), urllib.request.urlopen(urllib.request.Request(url.replace("{mirror}", mirror), headers={"User-Agent": "bobobooks-home/1"}), timeout=8) as response:
                    return json.loads(response.read())
            except (urllib.error.URLError, OSError, ValueError) as error:
                last = error
        raise ValueError("The station directory did not answer (%s)" % (str(last)[:80],))

    def _service(self, service, entity, **data):
        return self._request("POST", "/api/services/media_player/" + service, {"entity_id": entity, **data})

    def _state(self, entity):
        return self._request("GET", "/api/states/" + entity)

    def entity_for(self, room):
        name = (room or "living room").strip().lower()
        if name in self.speakers:
            return name, self.speakers[name]
        raise ValueError("I can only use these speakers: " + ", ".join(sorted(self.speakers)))

    # -- station lookup -------------------------------------------------------------------------------------------
    def find_station(self, station, country=""):
        text = station.strip()
        if text.startswith("http://") or text.startswith("https://"):
            return text, text
        known = KNOWN_STATIONS.get(text.lower())
        if known:
            return text, known
        query = DIRECTORY + urllib.parse.quote(text) + "?limit=60&hidebroken=true&order=clickcount&reverse=true"
        found = pick_station(self.fetch_json(query), text, country, HOME_COUNTRIES)
        if not found:
            raise ValueError("I could not find a station called " + text)
        place = (found.get("countrycode") or "").upper()
        if country and place != country.upper():
            raise ValueError("I could not find a station called %s in %s" % (text, country.upper()))
        return "%s%s" % (found.get("name", text).strip(), " (%s)" % place if place else ""), found["url_resolved"]

    # -- the actions ----------------------------------------------------------------------------------------------
    def play_radio(self, station, room="living room", volume=DEFAULT_VOLUME, country=""):
        room_name, entity = self.entity_for(room)
        name, url = self.find_station(station, country)
        level = clamp_volume(volume)
        try:
            self._service("volume_mute", entity, is_volume_muted=True)  # no loud connection sound
        except urllib.error.URLError:
            pass
        self._service("play_media", entity, media_content_id=url, media_content_type="music")
        state = ""
        for _ in range(25):
            self.sleep(1)
            state = self._state(entity)["state"]
            if state == "playing":
                break
        self._service("volume_set", entity, volume_level=level)
        self._service("volume_mute", entity, is_volume_muted=False)
        self.sleep(1)
        final = self._state(entity)
        playing = final["state"] == "playing"
        muted = bool(final["attributes"].get("is_volume_muted"))
        if playing and not muted:
            return "Playing %s in the %s at volume %d%%." % (name, room_name, round(level * 100))
        return "I started %s in the %s but it is not playing properly (state: %s, muted: %s)." % (name, room_name, final["state"], muted)

    def stop_music(self, room="living room"):
        room_name, entity = self.entity_for(room)
        before = self._state(entity)["state"]
        if before in ("off", "idle", "standby", "unavailable", "unknown"):
            return "Nothing is playing in the %s (it is %s)." % (room_name, before)
        self._service("media_stop", entity)
        self.sleep(1)
        return "Stopped the music in the %s (state: %s)." % (room_name, self._state(entity)["state"])

    def set_volume(self, volume, room="living room"):
        room_name, entity = self.entity_for(room)
        level = clamp_volume(volume)
        self._service("volume_set", entity, volume_level=level)
        return "Volume in the %s is now %d%% (never louder than %d%%)." % (room_name, round(level * 100), round(MAX_VOLUME * 100))


    def pause_music(self, room="living room"):
        room_name, entity = self.entity_for(room)
        state = self._state(entity)["state"]
        if state != "playing":
            return "Nothing is playing in the %s (it is %s)." % (room_name, state)
        self._service("media_pause", entity)
        self.sleep(1)
        return "Paused the music in the %s (state: %s)." % (room_name, self._state(entity)["state"])

    def resume_music(self, room="living room"):
        room_name, entity = self.entity_for(room)
        state = self._state(entity)["state"]
        if state == "playing":
            return "The %s is already playing." % room_name
        if state != "paused":
            return "There is nothing paused in the %s (it is %s). Ask me to play a station instead." % (room_name, state)
        self._service("media_play", entity)
        self.sleep(1)
        return "Resumed the music in the %s (state: %s)." % (room_name, self._state(entity)["state"])

    def change_volume(self, direction, room="living room", step=0.05):
        """A little louder or quieter, from where it is now; never above MAX_VOLUME."""
        room_name, entity = self.entity_for(room)
        current = self._state(entity)["attributes"].get("volume_level")
        if current is None:
            return "The %s does not report a volume right now (it may be off). Start something first, or give me a level." % room_name
        change = abs(float(step)) if direction == "up" else -abs(float(step))
        level = clamp_volume(float(current) + change)
        self._service("volume_set", entity, volume_level=level)
        return "Volume in the %s is now %d%% (never louder than %d%%)." % (room_name, round(level * 100), round(MAX_VOLUME * 100))

    def set_muted(self, muted, room="living room"):
        room_name, entity = self.entity_for(room)
        self._service("volume_mute", entity, is_volume_muted=bool(muted))
        return "The %s is now %s." % (room_name, "muted" if muted else "unmuted")

    def whats_playing(self, room=""):
        """What each speaker (or one speaker) is doing right now."""
        names = [self.entity_for(room)[0]] if room else sorted(self.speakers)
        lines = []
        for name in names:
            try:
                state = self._state(self.speakers[name])
            except urllib.error.URLError:
                lines.append("%s: not reachable" % name)
                continue
            a = state["attributes"]
            what = a.get("media_title") or a.get("media_content_id") or ""
            volume = a.get("volume_level")
            detail = "%s%s%s" % (state["state"], ", " + str(what)[:60] if what and state["state"] in ("playing", "paused") else "",
                                 ", volume %d%%" % round(volume * 100) if volume is not None else "")
            lines.append("%s: %s%s" % (name, detail, " (muted)" if a.get("is_volume_muted") else ""))
        return "\n".join(lines)


def _env_file_values():
    """Read NAME=value lines from this profile's .env files, in order of precedence."""
    import pathlib
    homes = []
    home = os.environ.get("HERMES_HOME")
    if home:
        homes.append(pathlib.Path(home))
    homes.append(pathlib.Path.home() / ".hermes")
    values = {}
    for folder in homes:
        for candidate in (folder / ".env", folder / ".env.local"):
            try:
                text = candidate.read_text(encoding="utf-8", errors="replace")
            except OSError:
                continue
            for line in text.splitlines():
                line = line.strip()
                if not line or line.startswith("#") or "=" not in line:
                    continue
                key, _, value = line.partition("=")
                key = key.strip().removeprefix("export ").strip()
                value = value.strip().strip('"').strip("'")
                if key and value and key not in values:
                    values[key] = value
    return values


def from_env():
    """Credentials from the environment, else from this profile's .env.

    Hermes strips secrets it consumes itself (HASS_TOKEN is one) from an MCP child's environment, and a
    ``${VAR}`` entry that does not resolve under the connecting profile is dropped. So the file is the
    reliable source here; HERMES_HOME is always passed and names the right profile.
    """
    file_values = _env_file_values()
    url = os.environ.get("HASS_URL") or file_values.get("HASS_URL") or "http://127.0.0.1:8123"
    token = os.environ.get("HASS_TOKEN") or file_values.get("HASS_TOKEN")
    if not token:
        raise RuntimeError("no HASS_TOKEN in the environment or in $HERMES_HOME/.env")
    speakers = (os.environ.get("HOME_SPEAKERS") or file_values.get("HOME_SPEAKERS")
                or "living room=media_player.living_room_speaker")
    return Home(url, token, speakers_from_env(speakers))
