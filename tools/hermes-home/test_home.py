import unittest
import urllib.error

import home


class Fake(home.Home):
    def __init__(self, states, results=None):
        super().__init__("http://ha", "x", {"living room": "media_player.living_room_speaker"}, fetch_json=lambda url: results or [], sleep=lambda s: None)
        self.calls, self.states = [], list(states)

    def _request(self, method, path, body=None):
        if method == "POST":
            self.calls.append((path.rsplit("/", 1)[1], body))
            return []
        state = self.states.pop(0) if len(self.states) > 1 else self.states[0]
        return state


def st(state, muted=False):
    return {"state": state, "attributes": {"is_volume_muted": muted}}


class HomeTest(unittest.TestCase):
    def test_volume_is_capped_and_defaults_when_unreadable(self):
        self.assertEqual(home.clamp_volume(0.9), 0.3)
        self.assertEqual(home.clamp_volume("loud"), 0.15)
        self.assertEqual(home.clamp_volume(-1), 0.0)

    def test_speakers_come_from_the_setting_and_other_entities_are_refused(self):
        self.assertEqual(home.speakers_from_env("living room=media_player.a, bed=switch.danger"), {"living room": "media_player.a"})
        h = Fake([st("playing")])
        with self.assertRaises(ValueError):
            h.play_radio("klara", room="kitchen")

    def test_play_mutes_first_then_plays_sets_volume_and_unmutes(self):
        h = Fake([st("idle"), st("playing"), st("playing")])
        text = h.play_radio("Klara", volume=0.9)
        self.assertEqual([c[0] for c in h.calls], ["volume_mute", "play_media", "volume_set", "volume_mute"])
        self.assertTrue(h.calls[0][1]["is_volume_muted"])
        self.assertFalse(h.calls[3][1]["is_volume_muted"])
        self.assertEqual(h.calls[2][1]["volume_level"], 0.3)
        self.assertIn("Playing Klara", text)

    def test_it_does_not_claim_success_when_the_speaker_never_plays(self):
        h = Fake([st("idle")])
        self.assertIn("not playing properly", h.play_radio("klara"))

    def test_unknown_stations_are_looked_up_and_the_most_listened_working_one_wins(self):
        results = [{"name": "A", "url_resolved": "http://a", "clickcount": 5, "bitrate": 128},
                   {"name": "B", "url_resolved": "http://b", "clickcount": 50, "bitrate": 64},
                   {"name": "C", "url_resolved": "", "clickcount": 99}]
        h = Fake([st("playing")], results)
        self.assertEqual(h.find_station("radio paradise"), ("B", "http://b"))
        with self.assertRaises(ValueError):
            Fake([st("playing")], []).find_station("nothing here")

    def test_stopping_a_speaker_that_is_off_says_so_instead_of_failing(self):
        h = Fake([st("off")])
        self.assertIn("Nothing is playing", h.stop_music())
        self.assertEqual(h.calls, [])
        h = Fake([st("playing"), st("idle")])
        self.assertIn("Stopped", h.stop_music())
        self.assertEqual([c[0] for c in h.calls], ["media_stop"])

    def test_home_countries_beat_listener_counts_and_a_named_country_beats_both(self):
        results = [{"name": "Radio Maria", "countrycode": "UG", "url_resolved": "http://ug", "clickcount": 900, "bitrate": 64},
                   {"name": "Radio Maria Vlaanderen", "countrycode": "BE", "url_resolved": "http://be", "clickcount": 30, "bitrate": 128},
                   {"name": "Radio Maria", "countrycode": "NL", "url_resolved": "http://nl", "clickcount": 60, "bitrate": 128}]
        self.assertEqual(home.pick_station(results, "radio maria", "", ["BE", "NL"])["url_resolved"], "http://be")
        self.assertEqual(home.pick_station(results, "radio maria", "NL", ["BE", "NL"])["url_resolved"], "http://nl")
        self.assertEqual(home.pick_station(results, "radio maria", "", [])["url_resolved"], "http://ug")

    def test_a_named_country_without_that_station_is_reported_not_swapped(self):
        results = [{"name": "Radio Maria", "countrycode": "IT", "url_resolved": "http://it", "clickcount": 5, "bitrate": 64}]
        with self.assertRaises(ValueError):
            Fake([st("playing")], results).find_station("radio maria", "NL")

    def test_pause_resume_and_relative_volume(self):
        h = Fake([st("playing"), st("paused")])
        self.assertIn("Paused", h.pause_music())
        self.assertEqual(h.calls[0][0], "media_pause")
        h = Fake([st("idle")])
        self.assertIn("Nothing is playing", h.pause_music())
        h = Fake([st("paused"), st("playing")])
        self.assertIn("Resumed", h.resume_music())
        h = Fake([{"state": "playing", "attributes": {"volume_level": 0.28}}])
        self.assertIn("30%", h.change_volume("up"))
        self.assertEqual(h.calls[0][1]["volume_level"], 0.3)
        h = Fake([{"state": "playing", "attributes": {"volume_level": 0.15}}])
        h.change_volume("down")
        self.assertAlmostEqual(h.calls[0][1]["volume_level"], 0.10)
        h = Fake([{"state": "off", "attributes": {}}])
        self.assertIn("does not report a volume", h.change_volume("up"))

    def test_whats_playing_lists_every_speaker_with_its_state(self):
        h = Fake([{"state": "playing", "attributes": {"media_title": "Song", "volume_level": 0.15, "is_volume_muted": False}}])
        text = h.whats_playing()
        self.assertIn("living room: playing, Song, volume 15%", text)

    def test_a_failed_mute_does_not_stop_the_music(self):
        h = Fake([st("playing")])
        original = h._request
        def flaky(method, path, body=None):
            if path.endswith("volume_mute") and body.get("is_volume_muted"):
                raise urllib.error.URLError("busy")
            return original(method, path, body)
        h._request = flaky
        self.assertIn("Playing", h.play_radio("mnm"))


if __name__ == "__main__":
    unittest.main()
