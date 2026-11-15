# Music names overnight bug-hunt (2026-11-12)

## Files read
- /mnt/data/DEV/opds/internal/musicnames/musicnames.go (171 lines, full)
- /mnt/data/DEV/opds/internal/musicnames/preclean.go (107 lines, full)
- `go vet ./internal/musicnames/` -> clean; `go test ./internal/musicnames/` -> ok.

## Functions checked
musicnames.go: Clean, albumArtist, ProposeFileNames, propose, ValidateRename, leftPad.
preclean.go: (package-level regex vars), hasLower, letters, sentenceCase, tidyText, PreClean.

## Finding
No bug found.

Ruled out concretely:
- Resource leak / goroutine / lock: neither file spawns goroutines, opens handles, or uses locks. No leaks or lock-ordering issues possible.
- Nil-deref / unchecked error: functions take no pointers to dereference; `regexp.MustCompile` at package init would panic on a bad regex (tests pass, so the four regexes compile). ValidateRename returns errors explicitly and its caller checks them (musicrename.go:78).
- Off-by-one: `Clean` truncates with `runes[:maximumComponent]` guarded by `len(runes) > maximumComponent` (120) — slice always in bounds, and TrimRight keeps the result <= 120. `leftPad` builds to `width = max(2, len(strconv.Itoa(len(tracks))))`, so an empty/one-track album still pads to >= 2 digits; no panic, no wrong index.
- PreClean copy semantics: `append([]Track(nil), tracks...)` copies the slice header; `out[i].Title = ...` mutates only the element copy, so the input slice is untouched (matches the documented contract). `notes` is preallocated to len(tracks); the inner `change` closure calls `notes[i]` synchronously inside the same loop iteration (not deferred), so `i` is correct — no stale-loop-variable bug.
- Path safety: `Clean` replaces `/` `\` and other rejected chars with spaces, so the `/`-joined target in `propose` never contains a separator, and `path.Join`/`path.Dir` are used for the keepFolder case.
- Collision/exists logic verified against callers: `own` maps lowercased source paths, `targets` lowercases proposed names (case-insensitive FS), and the exists check is `!own[key] && exists(target)`. Existing tests cover the proposal flow and pass.

## Proposed diff
None.

## Why it is safe
Both files are free of the target bug classes (race, leak, unchecked error, nil-deref, off-by-one, early unlock). Behavior is defensive throughout (empty tags fall back to the original value; over-long paths are flagged, not truncated mid-write). No change proposed.
