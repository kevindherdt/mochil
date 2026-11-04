"""Home actions for Lyana: play a radio station, stop, set the volume.

Why this exists: Google/Cast speakers play a loud connection sound at their last volume, and a small model does not
reliably follow a four-step routine. So the routine lives here, in code: mute, play, wait for it to start, set a quiet
volume, unmute, and check the result. It can only touch the speakers listed in HOME_SPEAKERS, and never goes louder
than MAX_VOLUME. Reads HASS_URL and HASS_TOKEN from the environment; the token is never printed or returned.
"""
import json
import os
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
DIRECTORY = "https://de1.api.radio-browser.info/json/stations/byname/"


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


def pick_station(results):
    """The best directory match: working, highest bitrate among the most listened to."""
    usable = [s for s in results if s.get("url_resolved") and s.get("lastcheckok", 1)]
    if not usable:
        return None
    usable.sort(key=lambda s: (-int(s.get("clickcount") or 0), -int(s.get("bitrate") or 0)))
    return usable[0]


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
        with urllib.request.urlopen(urllib.request.Request(url, headers={"User-Agent": "bobobooks-home/1"}), timeout=10) as response:
            return json.loads(response.read())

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
        query = DIRECTORY + urllib.parse.quote(text) + "?limit=15&hidebroken=true&order=clickcount&reverse=true"
        if country:
            query += "&countrycode=" + urllib.parse.quote(country.upper()[:2])
        found = pick_station(self.fetch_json(query))
        if not found:
            raise ValueError("I could not find a station called " + text)
        return found.get("name", text).strip(), found["url_resolved"]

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


def from_env():
    return Home(os.environ.get("HASS_URL", "http://127.0.0.1:8123"), os.environ["HASS_TOKEN"],
                speakers_from_env(os.environ.get("HOME_SPEAKERS") or "living room=media_player.living_room_speaker"))
