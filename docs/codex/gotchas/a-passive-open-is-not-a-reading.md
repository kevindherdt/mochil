---
title: A passive open is not a reading
created: 2026-12-04
updated: 2026-12-04
type: gotcha
tags: [gotcha, sync]
sources: [internal/web/koreader_plugin.go, internal/reading/store.go, internal/web/koreader_link_rewind_test.go]
confidence: high
---

# A passive open is not a reading

**The trap.** A device pushes progress when it opens a book, not only when the reader turns a page. For a document
digest the server has never seen, the handler links it to a catalogue book by title/filename evidence and then
recorded the pushed position unconditionally — so the *first* sync of a second copy of a book (epub vs kepub, a
re-download, a converted file) set the book back to that copy's page one, for every device on the account. The push
is a valid push; it is simply not a read.

**The rule.** On the first link only, if the matched book already has a position (`Fraction > 0.002`, `Finished`, or
a `KoSyncSeenAt`), the stored position wins: skip the record, skip the KoSync mirror, and skip the `Finished`
override. Do not use timestamps to tell the two apart — a device that just opened the book reports *now*, which is
newer than the last accepted push no matter how stale its page is. The link is still recorded (a book keeps up to
eight document digests), so the next pull from that device hits the fast path and is offered the stored position.

**Why not "newest timestamp wins".** `RecordKoSync` already compares a push against the last *accepted push* rather
than the server clock, precisely because device clocks drift. That guard decides whether a push carries new
information; it cannot decide whether a position is a reading.

**The client half is the same trap from the other side.** Declining "Mochil has a newer reading position" used to
clear nothing: `push()` in `core.lua` skips only when the payload equals `last_sent_position`, which the declined
position never became, so closing the book re-pushed the stale position over the newer one — the same rewind as the
first link, from a device that is already linked. The decline now records the position it kept
(`declined_position`) and a passive push equal to it returns early; turning a page changes the payload and the push
resumes. The field is deliberately in memory only: a fresh open asks again, which is the right time to ask. It is cleared by
the first successful push, because the reader has since chosen a place of their own — and returning to the declined
one after that is a move like any other, not a decline.

**The exception that keeps the rule honest:** a first link is only an open if it is not *ahead* of the stored
position. A copy read offline to 90% while the library sits at 62% is progress, and discarding it would lose a real
reading in the name of protecting one — the server treats an equal-or-behind first link as passive, and anything
ahead (or finished) as a record.

**Locked by** `TestPluginFirstLinkDoesNotRewindAnExistingPosition` and, for the client, the Lua test "a position the
reader declined to replace is not pushed back over it": link `books/a1` at 0.62 through one digest, then
PUT a second digest at 0.01 with a fresh timestamp — the fraction must still be 0.62.
