---
title: A poll that cannot reach the server is not the pairing failing
created: 2026-12-09
updated: 2026-12-09
type: gotcha
tags: [gotcha, android, jellyfin]
sources: [android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinQuickConnectPoller.kt, android/app/src/test/java/net/kdhmedia/mochil/jellyfin/JellyfinQuickConnectPollerTest.kt]
confidence: high
---

# A poll that cannot reach the server is not the pairing failing

## The trap

Quick Connect polls `GET /QuickConnect/Connect?secret=…` every five seconds while the user types the
code into *another* Jellyfin session. The loop used to end on the first `IOException`, so one unanswered
poll threw away a code that was still good for ten minutes and asked the user to approve a second one
(`JellyfinQuickConnectPoller.kt:48-70` before the fix).

That is the worst moment to be strict about the network: approving a code means leaving the app — on a
phone, switching to the Jellyfin app or a browser — so this process is in the background for exactly the
seconds the poll runs in. An app whose background data is restricted (`Data Saver`, a battery setting, a
VPN that does not carry it) resolves nothing, and Android reports a blocked lookup as
`UnknownHostException` — the same exception as a genuinely wrong host. The user saw "The name
aiostreams.kdhmedia.net does not resolve on this network" on a phone whose Jellyfin clients reached that
name fine, because those clients keep retrying and we did not.

## The mechanism

`JellyfinError.Unreachable` during a poll is now retried for `QUICK_CONNECT_MAX_UNREACHABLE_POLLS` (24
polls, two minutes at the five-second interval) and only then ends the pairing; the dialog keeps the code
and says it is still trying (`JellyfinScreen.kt`, `JellyfinPairingDialog`'s `reconnecting` line). Two
rules keep this honest:

- Only `Unreachable` is retried. `QuickConnectDisabled`, `Auth` and `BadResponse` are answers, not
  silence — a 404 there means the code expired and polling it again cannot help.
- The **exchange** (`POST /Users/AuthenticateWithQuickConnect`) is not retried at all. The server consumes
  the secret as it answers, so a retried exchange is a 401 that looks like a rejected pairing.

## The check

`JellyfinQuickConnectPollerTest` locks both halves: one failed poll followed by a healthy one completes
with the same code and the same token, and a server that never answers ends the wait after exactly the
allowance, one poll at a time. The address that never reaches the network (`jelly.example`, no scheme) is
a message rather than an exception thrown out of the flow.

## Related

- [[a-retry-allowance-counts-consecutive-failures]] — the same shape on the web player: bound the retry,
  and clear it only on real progress.
