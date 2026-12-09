---
title: A second writer of the shelf keeps only what it knows about
created: 2026-12-09
updated: 2026-12-09
type: gotcha
tags: [gotcha, android, jellyfin]
sources: [android/app/src/main/java/net/kdhmedia/mochil/catalogue/VideoLibraries.kt, android/app/src/main/java/net/kdhmedia/mochil/catalogue/LibraryViewModel.kt, android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinLibraryRegistry.kt, android/app/src/test/java/net/kdhmedia/mochil/catalogue/VideoLibrariesTest.kt, android/app/src/test/java/net/kdhmedia/mochil/catalogue/DeviceLibrarySignOutTest.kt]
confidence: high
---

# A second writer of the shelf keeps only what it knows about

## The trap

The Android rail is drawn from one list, `LibraryState.allLibraries`, and two different refreshes wrote it.
Cold start and the resume pull composed it — server rows, then this device's `jellyfin:*` rows
(`android/app/src/main/java/net/kdhmedia/mochil/catalogue/VideoLibraries.kt:34`) — but the library *summary* refresh on every `ON_RESUME` (which is every
return from the player) assigned only what it had asked the server for
(`android/app/src/main/java/net/kdhmedia/mochil/catalogue/LibraryViewModel.kt:120-126` before the fix). The device rows were not filtered out, the visibility
store did not drop them and the directory still held them on disk: nothing had a reason to re-read it, so the rail
stayed short until the process restarted.

The same shape hid a second bug: a first Jellyfin sign-in refreshed the registry
(`android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinLibraryRegistry.kt:27`) but the settings screen and the rail do not share a view model —
`JellyfinViewModel` is created per screen with `viewModel()` — so nothing told the rail to compose again.

## Why it looked like a server bug

The restart that "fixed" it re-ran the only path that composed (`LibraryViewModel.kt:67` → `refreshInto`), and a
refresh that reads the whole registry always wins. Both symptoms therefore read as "the server stopped answering"
while the answer was on disk the whole time.

## What now holds it

One rule, one place: any writer of `allLibraries` that has only the server's list goes back through
`VideoLibraries` (`android/app/src/main/java/net/kdhmedia/mochil/catalogue/VideoLibraries.kt:52` for a summary refresh, `:76` for a change the device made on its
own), and the visibility filter is re-applied to the *whole* shelf, never to a subset
(`android/app/src/main/java/net/kdhmedia/mochil/catalogue/LibraryState.kt:77`). State that only changes offline flags stays out of the device path, so a device
change does not end an offline shelf.

The push side is a process-wide tick, `DeviceLibraryEvents` (`android/app/src/main/java/net/kdhmedia/mochil/catalogue/VideoLibraries.kt:117`), raised by the
registry on a *good* answer and on `forget` (`android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinLibraryRegistry.kt:34,44`) and collected by the shelf's
view model on the main thread (`android/app/src/main/java/net/kdhmedia/mochil/catalogue/VideoLibraries.kt:95-107`, launched at `android/app/src/main/java/net/kdhmedia/mochil/catalogue/LibraryViewModel.kt:48`).
A failed refresh raises nothing, so rows a server cannot confirm keep their place.

The network refresh hands back nothing to draw: it composes *at the moment it writes*, against the shelf the state
holds then (`android/app/src/main/java/net/kdhmedia/mochil/catalogue/VideoLibraries.kt:140-141`). A snapshot read before the
servers answered would be written over whatever landed in between, and the tick that carried that change has already
been consumed — the loss is permanent, not delayed.

The same reasoning bounds the one guard on the device path: it skips only the *cold start*, when there is nothing on the
rail to fold into (`allLibraries.isEmpty()`), not every load (`android/app/src/main/java/net/kdhmedia/mochil/catalogue/VideoLibraries.kt:80`).
`initialLoading` is set for any first-page load, so guarding on it alone ate a tick that arrived while a library was
being opened, and nothing composed afterwards.

## A selection that moves on its own needs a fetch

The same tick can take away the row that was selected: a video server is the only library that can disappear from the
rail without the server saying anything, and when it goes, `shelved` falls back to the first publication library and
clears `books`/`series`/`authors` (`android/app/src/main/java/net/kdhmedia/mochil/catalogue/LibraryState.kt:77-95`). Nothing
loads the replacement. Tapping it cannot either: the row is already selected, and every tap path early-returns on an
unchanged id, so the shelf stays empty with no error and only a restart clears it. The device-change collector therefore
loads the replacement itself when the selection moved (`android/app/src/main/java/net/kdhmedia/mochil/catalogue/VideoLibraries.kt:105`,
`android/app/src/main/java/net/kdhmedia/mochil/catalogue/LibraryViewModel.kt:48-49`), the same thing
`setLibraryVisible` (`android/app/src/main/java/net/kdhmedia/mochil/catalogue/LibraryViewModel.kt:195-196`) does when a hidden library
takes the selection away.

Two invariants to keep when touching this:

- `navigation.saveLibraries` stores the server's own list (`android/app/src/main/java/net/kdhmedia/mochil/catalogue/LibraryViewModel.kt:120`); the cache must
  never learn a `jellyfin:*` id, and the rail composes it back on read.
- Pass the whole shelf to anything that filters — the visible subset round-trips into `allLibraries` and hides what
  was filtered out.

## See also

- [[overview]] — where device state lives versus server state.
- [[a-poll-failure-is-not-a-pairing-failure]] — the other Jellyfin path where "one bad answer" ended something durable.
