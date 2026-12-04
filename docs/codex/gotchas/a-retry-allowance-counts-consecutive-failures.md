---
title: A retry allowance counts consecutive failures, and only real media clears it
created: 2026-12-04
updated: 2026-12-04
type: gotcha
tags: [gotcha, perf]
sources: [web/src/features/library/VideoPlayback.tsx, web/src/lib/hlsRetries.ts, web/src/lib/hls.ts, web/tests/player/hlsRetries.test.ts]
confidence: high
---

# A retry allowance counts consecutive failures, and only real media clears it

## The trap

The HLS player caps fatal network recovery at three attempts, because a manifest 404 or an
offline client fails again the instant it is retried and an unbounded `loadSource` loop hammers
our own server (`web/src/features/library/VideoPlayback.tsx:180-190`). Shipping that cap made
the counter a budget for the whole playback: nothing reset it, so a film that recovered from
three separate blips played fine and then, on the fourth, showed "Playback stopped. Try again."
with no retry left (`VideoPlayback.tsx:149` was a plain `let networkRetries = 0`).

## The mechanism

The allowance lives in `web/src/lib/hlsRetries.ts:22-34`. `fail()` returns the backoff delay or
`undefined` when the allowance is spent; `healthy()` clears it. What calls `healthy()` is the
part that matters: `Hls.Events.FRAG_LOADED` (`VideoPlayback.tsx:174`), a segment that actually
arrived.

Not `MANIFEST_PARSED`. A playlist that parses and then 404s its segments would fire it on every
attempt, clearing the counter each time and resurrecting exactly the request loop the cap was
added to prevent. Manifest parse proves the playlist file is reachable, not that the film plays.

## The check

Any bounded-retry policy is a *consecutive* budget: recovery must be able to restore it, and the
signal that restores it has to be evidence the operation actually worked end to end — a fragment
fetched, a write committed, a page rendered — never the cheap step that precedes the failure
point. Locked by `web/tests/player/hlsRetries.test.ts` (three recoveries then a fourth failure
still retries; three consecutive failures stop).

## Related

- [[streaming-without-a-write-timeout]] — the same instinct on the server: bound the resource by
  evidence of progress, not by a clock.
- [[overview]] — where the player sits in the request path.
