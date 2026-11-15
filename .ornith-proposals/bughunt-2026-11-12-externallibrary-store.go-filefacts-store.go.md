# Boughunt 2026-11-12

## Files read
- /mnt/data/DEV/opds/internal/externallibrary/store.go (387 lines)
- /mnt/data/DEV/opds/internal/filefacts/store.go (107 lines)
- Tests read: externallibrary/store_test.go, write_rollback_narrow_test.go, write_scaling_test.go; filefacts/store_test.go

## Functions checked
externallibrary: Open, StableID, List, Get, Put, Remove, DeleteAccount, Progress, ListProgress, PutProgress, equivalentProgress, readiumTextLocation, saveLocked, normalizedAccount, ensureAccountLocked, validKey.
filefacts: Open, Get, Put, Save.

## Finding
No bug found.

Ruled out after verification:
- Atomic persistence (tempfile + fsync + rename) in saveLocked() and Save() — verified no leaked temp file: `defer os.Remove` fires on every error path after CreateTemp, and on success the rename moves the file so Remove is a harmless no-op.
- Lock coverage: every public mutating method locks; saveLocked()/ensureAccountLocked()/normalizedAccount() are non-locking helpers called only under lock (no reentrant-mutex deadlock). filefacts.Save() holds the mutex across MkdirAll/CreateTemp/Write/Close/Rename — proven by TestSaveHoldsTheLockForTheWholeWriteNotJustTheMarshal (a concurrent Put+Save is observed to block while the hook fires mid-write; the hook's comment notes this store previously had the "released early" bug and it is now fixed).
- Rollback correctness: Put/Remove/DeleteAccount/PutProgress restore prior state in-memory on save failure via targeted undo (priorTitle, priorEntry, or delete of the fresh account/chapter map), leaving sibling titles, sibling chapters and unrelated accounts untouched. Covered by write_rollback_narrow_test.go (6 tests, all pass).
- Map-index chains in Progress/ListProgress are safe for missing keys (Go returns zero value / nil map, not a panic).
- No resource leaks in Remove: early ErrNotExist return happens before `s.data.Accounts[account] = values` is reached when the account is absent.
- filefacts: corrupt/unreadable file surfaces as an error (not silently dropped), verified by TestACorruptFileIsReportedNotSilentlyDropped.

## Proposed diff
None.

## Why it is safe
Code is correct by construction: bounded, rollback-guarded writes; lock held for the entire write; concurrency-safe readers via RLock; and a full test suite (vet + go test green) that explicitly verifies each rollback and lock-coverage path.
