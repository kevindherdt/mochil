# BoboBooks Bug-Hunt — 2026-11-12

## Files read
- internal/web/external_library_http.go
- internal/web/folder_browser.go

## Functions checked
external_library_http.go:
- (*multiServer).apiExternalLibrary (GET/POST/DELETE routing, path parsing, PUT/DELETE error mapping)
- savedOPDSTitles (OPDS/device filter)
- (*multiServer).externalLibraryProgress (GET chapter-list vs single, PUT with conflict/missing errors)

folder_browser.go:
- resolvedBrowseRoots (symlink resolution + containment pre-filter)
- withinRoot (path-containment predicate)
- (*multiServer).apiFolders (GET only, root selection, directory listing, truncation)

## Verification
- `go vet ./internal/web/` → clean.
- `go test ./internal/web/` → ok (cached).
- Existing tests cover the security-sensitive paths: folder_browser_test.go has TestFolderBrowserListsOnlyFoldersInsideRoots (hidden dirs, files, and escaping symlinks excluded) and TestFolderBrowserRefusesEscapes (symlink escape, path-outside-root, `/etc`, relative path → all rejected; missing folder → 404).

## Finding
No bug found.

Ruled out candidates:
- external_library_http.go: GET/POST/DELETE/progress routing is mutually exclusive and guarded by explicit len(parts) checks; error mapping (os.ErrNotExist → 404, externallibrary.ErrConflict → 409) is consistent with the PUT handler. No unchecked error, no leak, no lock misuse.
- folder_browser.go: containment uses EvalSymlinks on both root and each child (relative-path check is on the *resolved* target, so a symlink cannot escape). The longest-real-root selection in apiFolders defeats the prefix trap (/mnt/data vs /mnt/data2) since Rel() alone would treat /mnt/data2/x as inside /mnt/data. Truncation caps at maximumBrowsedFolders (500) and sets Truncated=true before appending the 501st entry.
- Symlink-TCTOU between EvalSymlinks and Stat per child is a theoretical hardening note, not a concrete triggerable bug; apiFolders is admin-only and there is no observable mis-listing on a normal (non-simultaneous) walk. Not filed.

## Proposed diff
None.

## Why it is safe
Both files are well-structured, vet-clean, and already covered by passing tests that assert the exact behaviors a fix would target. Reporting clean rather than a doubtful finding.
