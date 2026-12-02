---
title: State a rebuild replaces
created: 2026-12-02
updated: 2026-12-02
type: gotcha
tags: [invariant, gotcha]
sources: [docs/rewrite-plan.md, AGENTS.md]
---

# State a rebuild replaces

A settings save does not restart the process: it builds a **new** `multiServer` and swaps
the handler (`cmd/mochil/live.go:312` calls `a.build(candidate)`, which ends in
`web.NewMulti`). Every field on that struct is therefore disposable, and the reconcile
that runs during construction (`internal/web/multi.go:394`) starts from whatever the new
struct happens to hold.

Two guards that were written to protect a request in flight lived exactly there, and
both were silently lost at the moment they mattered:

- **The transfer claim** was a map on the server. A 25 GB move marks its journal entry in
  flight because its files step runs outside `metadataApplyMu`; the rebuilt server's map
  was empty, so its reconcile replayed the files step of a move that was still running. In
  the move path that can remove the book from both libraries.
- **The transcode seek offset** was per `session` in the engine's own map, but the
  engine's recovery data was partly on disk: a seek restarts ffmpeg in the same segment
  directory, and the reset cleared the remembered offset while leaving the previous run's
  `seg%05d` files behind. The watcher then shifted already-shifted fragments a second time
  and, once ffmpeg rewrote one of those names, skipped the fresh one for good.

## The rule

If two objects in the same process must agree about a live request, they must share the
object that holds the fact — or the fact must be derivable from disk. Not a copy of it.

The journal is now one per state path per process (`sharedTransferJournal`,
`internal/web/library_transfer_journal.go:75`), and the claim is a field on the entry it
belongs to (`InFlight bool \`json:"-"\`` at `library_transfer_journal.go:60`). Two
handles over one file each keep their own list, so they diverge the first time either
writes: the rebuilt server read the file *before* the live request claimed its entry and
kept that snapshot *after* the request had finished it.

The claim is deliberately **not persisted**. It describes a request running in this
process; an entry left claimed by a process that died must be replayed, not skipped
forever. Sharing the object is what makes it visible across a rebuild; not writing it to
disk is what makes a crash repairable. Both halves are pinned by
`TestAReplacedServerStillLeavesAnInFlightTransferAlone`.

The transcode half is fixed the other way round, because its state genuinely is the
directory: `resetTimeline` (`internal/transcode/engine.go:140`) deletes the previous
run's segments at or after the new start before clearing the offset. A name on disk is a
name the readiness check will trust, so it has to belong to the current run.

## Where to look next time

- `internal/web/multi.go:394` — what runs on every rebuild, and what the new struct
  starts with.
- `internal/web/library_transfer_reconcile.go:26` — the reconcile loop and its claim
  check.
- [[settings-and-modules]] — what a save actually does to the running server.
- [[reading-state]] — the other place a live request and a background job meet.
