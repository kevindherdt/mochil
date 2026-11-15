# BoboBooks overnight bug-hunt — vaultwriter

## Files read
- internal/vaultwriter/attachment.go (full, 118 lines)
- internal/vaultwriter/linked_move.go (full, 20 lines)
- Supporting context read for caller verification: internal/vaultwriter/writer.go, internal/vaultwriter/linked_move_test.go, internal/vaultwriter/attachment_test.go
- `go vet ./internal/vaultwriter/` — clean. `go test ./internal/vaultwriter/` — ok (passes).

## Functions checked
- attachment.go: safeAttachmentName, CreateAttachment, MoveFolder
- linked_move.go: completeLinkedMove
- writer.go (callers): MovePage, TrashPage (both call completeLinkedMove); resolve, CreatePage/UpdatePage/CreateFolder (mutex + durability patterns compared).

## Finding
No bug found.

### What I checked and ruled out
- **completeLinkedMove ordering (durability):** syncs dir(target) first, only then os.Remove(source), then syncs dir(source). On the first sync failure it returns WITHOUT removing source, so the durable original is retained (test `TestLinkedMoveSyncsDestinationBeforeRemovingOriginal` drives both success and sync-failure branches and asserts `calls==1`, source still present, destination intact). The second-sync failure after the link is gone is a pure durability edge that MovePage/TrashPage propagate without retry, matching the in-file contract ("Callers must report the failure, not automatically retry"). Not a data-loss path.
- **CreateAttachment clobber safety:** O_EXCL creation under w.mu.Lock(); on fs.ErrExist it retries with a numeric suffix up to 1000 attempts, returning ErrExists only after exhausting. No replace-existing, no leak (file is always Closed/removed). content-type validation and len bounds happen before the lock.
- **safeAttachmentName:** ext validated against imageTypes map before use; stem sanitization strips control chars and path-se dangerous runes, trims leading dots, and rejects empty/over-120 stems. No off-by-one; extension always a real map key so no zero-value compare.
- **MoveFolder self-nesting:** checks target != source and target not a descendant of source (HasPrefix sourcePath+sep). It does not guard source being a descendant of target, but os.Rename would refuse to place a directory inside itself (ENOTEMPTY/EAGAIN), so no corruption — the operation simply fails. Not a triggering-sequence data bug.
- **Mutex/lock scope:** every mutation holds w.mu for its full duration; no lock released before work done.

## Proposed diff
None.

## Why it is safe
The reviewed code is a carefully audited durability primitive (POSIX no-clobber link primitive, pre-link directory sync, revision checks on moves). Existing tests cover the success and failure branches. Nothing to change this run.
