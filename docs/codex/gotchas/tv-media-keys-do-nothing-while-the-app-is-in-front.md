---
title: TV media keys do nothing while the app is in front
created: 2026-12-10
updated: 2026-12-10
type: gotcha
tags: [gotcha, android, playback]
sources: [android/app/src/main/java/net/kdhmedia/mochil/ui/TvMediaKeys.kt, android/app/src/main/java/net/kdhmedia/mochil/playback/PlaybackService.kt, android/app/src/main/java/net/kdhmedia/mochil/ui/TvNavRail.kt, android/app/src/main/java/net/kdhmedia/mochil/ui/TvPlaybackDock.kt]
---

# TV media keys do nothing while the app is in front

A television remote's play/pause and stop keys are not delivered to the audio session the app built; they are
delivered to the Activity that is in front. `PlaybackService` builds a `MediaSession` over the app's player
(`android/app/src/main/java/net/kdhmedia/mochil/playback/PlaybackService.kt:89`) and hands it to the platform
(`PlaybackService.kt:163`), which is enough for the system to show a card and enough to answer the keys while the app
is *backgrounded* — and nothing at all while the app is on screen. Measured on `emulator-5554`: with a track paused,
`adb shell dumpsys media_session` reported `state=PAUSED`, and `KEYCODE_MEDIA_PLAY_PAUSE` (85),
`KEYCODE_MEDIA_PLAY` (126), `KEYCODE_MEDIA_PAUSE` (127) and `KEYCODE_MEDIA_STOP` (86) each left the session
byte-identical. So the one control every TV remote has for silencing audio was answered by nobody.

## The fix is a root key handler, not session plumbing

Media keys are answered by a preview handler attached to the root of the TV app
(`android/app/src/main/java/net/kdhmedia/mochil/ui/TvConnectedApp.kt:139` →
`android/app/src/main/java/net/kdhmedia/mochil/ui/TvMediaKeys.kt:53`). It is at the root because these keys are not
aimed at a control: they have to work from the Home grid, from a library, from settings, whatever holds focus. Each
keycode is mapped to one command (`TvMediaKeys.kt:13`) and the command is handed to the playback controller:

| Key | Keycode | Command |
|---|---|---|
| `MEDIA_PLAY_PAUSE`, `HEADSETHOOK` | 85, 79 | toggle |
| `MEDIA_PLAY` | 126 | play (no-op when already playing) |
| `MEDIA_PAUSE` | 127 | pause |
| `MEDIA_STOP` | 86 | stop — same end state as the Stop button |
| `MEDIA_NEXT`, `MEDIA_PREVIOUS` | 87, 88 | next / previous |

Two details that are the whole reason this works:

- **Consume the release as well.** The handler returns `true` for a media keycode whatever the event type. Consuming
  only the press leaves the release to be offered again, and an unconsumed key is a second chance for the platform to
  act on the same press.
- **Ignore a repeating press.** `repeatCount != 0` is consumed without acting, or a finger held on the button toggles
  playback once per repeat.

`STOP` deliberately calls the same close path the Stop button uses, so one behaviour has two ways in rather than two
implementations that can drift. What "stopped" means, measured: `state=PlaybackState {state=NONE(0), position=0,
speed=0.0}`, an emptied queue and no mini-player. The session *object* is still listed by `dumpsys media_session`, because a
Media3 session lives as long as its service and the app's `MediaController` is bound to that service for the app's
lifetime (`android/app/src/main/java/net/kdhmedia/mochil/playback/PlaybackViewModel.kt:86`); releasing it would
disconnect the controller that every later Play goes through. Assert `state=NONE`, not an empty session list.

## The other half: a stop a remote can find

Media keys are not the only way off a podcast, and the previous UI had no designed one. The dock in the corner is a
`Surface` over the content; its buttons carried their names on the glyph inside them rather than on the button, so the
accessibility tree showed an unnamed button and a named picture and TalkBack had nothing to read out
(`android/app/src/main/java/net/kdhmedia/mochil/ui/TvControls.kt:179` now merges the descendants and sets the name on
the node that acts). The X was labelled "Close player", which is what a person reads on an X — not what it does; it is
the stop, it is drawn as a square and it says so (`android/app/src/main/java/net/kdhmedia/mochil/ui/TvPlaybackDock.kt:81`).
The Now Playing screen goes further and spells the stop out as a word next to the queue toggle, because there the two
corner icons were the only way to tell "stop the audio" from "leave the queue"
(`android/app/src/main/java/net/kdhmedia/mochil/ui/TvNowPlayingScreen.kt:101`).

The way in is a rail row, not a focus triangle. A "Now playing" entry appears in the nav rail while audio is playing
(`android/app/src/main/java/net/kdhmedia/mochil/ui/TvNavRail.kt:246`), highlighted while the Now Playing screen is
showing (`TvNavRail.kt:107`), so Left from that screen lands on something instead of nowhere. A row that appears and
disappears is kept below the destinations that never move, so a remote's muscle memory for Home and Settings survives.

## Verifying it, not reading it

The behaviour lives in `dumpsys`, not in the code:

```sh
adb shell dumpsys media_session | grep -A2 "net.kdhmedia.mochil"
adb shell input keyevent 85   # PLAY_PAUSE: state must flip PLAYING <-> PAUSED
adb shell input keyevent 86   # STOP: state must read NONE(0) and the player must be empty afterwards
```

From a screen that is not the dock — the Home grid — or the test proves only that a handler exists. In Robolectric,
`android/app/src/test/java/net/kdhmedia/mochil/ui/TvMediaKeyTest.kt:67` drives the keys into a focused grid item and
asserts the transport's state afterwards; the press-and-release pair is asserted to produce exactly one command, which
is the bug in the "consume the press only" version of this code.

Related: [[a-debug-apk-cannot-install-over-the-emulator]] for getting a build onto `emulator-5554` at all, and
[[a-rail-derives-its-width-from-the-grid]] for the rail the Now playing row lives in.
