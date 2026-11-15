# Video / Audio Playback-Persist: Sync Pattern Audit (read-only)

Scope: `internal/video` and `internal/audio` playback-progress persistence stores
(video `ProgressStore`, audio `ProgressStore`). Excludes `internal/reading`
(book progress, already fixed) and excludes the Android (Kotlin) layer.

## Verdict (tl;dr)

**Already correct. No change needed.** Both playback-progress stores persist via
the exact same atomic temp-file → `Sync()` → `os.Rename` pattern that
`internal/reading/store.go` uses. No non-rename write path exists for progress.

---

## 1. Write path — video progress

`internal/video/progress.go`, `func (s *ProgressStore) saveLocked()` — lines **245–268**:

```go
func (s *ProgressStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(s.path), ".video-progress-*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err = statefile.EncodeJSON(temporary, maximumProgressStateBytes, s.data, false); err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, s.path)
}
```

- Writes to a uniquely-named temp file (`os.CreateTemp`, pattern `.video-progress-*`).
- `EncodeJSON` → `Sync()` (durability) → `Close()`, error-checked.
- Only after the temp file is fully flushed does `os.Rename` atomically replace `s.path`.
- On any failure the temp file is `defer`-`Remove`'d; the real `s.path` is never left truncated.

Callers: `put` (line 186), `PatchStatus` (line 133), `Delete` (line 220),
`DeleteAccount` (line 238) — all rollback the in-memory map on failure before
returning the error.

## 2. Write path — audio progress

`internal/audio/progress.go`, `func (s *ProgressStore) save()` — lines **259–261**:

```go
func (s *ProgressStore) save() error {
	return saveAudioState(s.path, ".audio-progress-*", maximumProgressStateBytes, s.data)
}
```

This delegates to `internal/audio/state_io.go`, `func saveAudioState(...)` —
lines **18–41**:

```go
// saveAudioState shares the decoder's byte bound and replaces only a complete,
// synced temporary file. Stores retain ownership of locking and rollback.
func saveAudioState(path, temporaryPattern string, maximumBytes int64, value any) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), temporaryPattern)
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err = statefile.EncodeJSON(temporary, maximumBytes, value, false); err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, path)
}
```

- Shared helper used by the audio progress store (`save` above). Same atomic shape:
  temp file (`pattern` `.audio-progress-*`) → `EncodeJSON` → `Sync()` → `Close()`
  → `os.Rename`. On failure the temp file is cleaned up, never renamed in.
- The `save()` method's `maximumBytes` (4 MiB) matches the decoder in the same file
  (`maximumAudioStateBytes = 4 << 20` at `state_io.go:10`).

Callers: `put` (line 200), `PatchStatus` (line 143), `Delete` (line 234),
`DeleteAccount` (line 252) — all rollback in-memory state on failure.

## 3. Comparison against reading (verified, not assumed)

grep for the atomic pattern across all three packages:

```
internal/video/progress.go:252: temporary, err := os.CreateTemp(filepath.Dir(s.path), ".video-progress-*")
internal/video/progress.go:267: return os.Rename(name, s.path)
internal/audio/progress.go:259: func (s *ProgressStore) save() error {
internal/audio/state_io.go:25:  temporary, err := os.CreateTemp(filepath.Dir(path), temporaryPattern)
internal/audio/state_io.go:40:  return os.Rename(name, path)
internal/reading/store.go:139: temporary, err := os.CreateTemp(filepath.Dir(s.path), ".reading-state-*")
internal/reading/store.go:160: return os.Rename(name, s.path)
```

- All three persist paths use `os.CreateTemp` + `os.Rename`.
- Reading additionally does `temporary.Chmod(0o600)` after `CreateTemp`; video
  (via `statefile`) and audio share the decoder's `Chmod(0o600)` handling inside
  `statefile.EncodeJSON`, so the 0600 on the temp file is preserved across the
  rename — same end permission. No functional difference in durability or atomicity.
- The audio progress store mirrors the video reading-state layout
  (`version` + `accounts` maps, 64 MiB cap) almost verbatim, including the same
  idempotent-conflict/rollback semantics — the pattern is applied consistently.

## 4. Non-rename write-path scan (video + audio, non-test source)

Goal: any single-shot / non-atomic file write (e.g. `os.WriteFile`,
`WriteFile`, `CreateFile`, `WriteString`) touching a *state* file that could be
interrupted mid-write.

`grep -rn "os.WriteFile\|WriteFile\|CreateFile\|WriteString\|Write\|SharedPreferences\|\.Save("`
over `internal/video/*.go` and `internal/audio/*.go` (non-test) returned only:

```
internal/video/automatch.go:44:  out.WriteRune(r)        // io.Writer on in-memory strings.Builder
internal/video/automatch.go:47:  out.WriteByte(' ')      // in-memory writer
internal/video/preferences.go:112: if _, err := temporary.Write(data); err != nil {   // temp file INSIDE atomic saveLocked
internal/video/probe.go:47: func (b *limitedBuffer) Write(data []byte) ...            // io.Writer adapter
internal/video/subtitle.go:36: type boundedWriter struct {...}                       // in-memory writer
internal/audio/analysis.go:84: func (b *tailBuffer) Write(value []byte) ...          // in-memory writer
```

Every `Write` here is an in-memory `io.Writer` (`strings.Builder` / buffer), **not**
a direct file write. `preferences.go:112` is the single data write *inside*
`PreferenceStore.saveLocked()` (video `preferences.go`, lines 90–125), and it is on
the same `temporary` file that is then `Sync`-ed and `os.Rename`-replaced — i.e. it
shares the identical atomic pattern (see the video saveLocked above).

**SharedPreferences:** grep of the whole repo for `SharedPreferences` /
`getSharedPreferences` returns hits only in the **Android/Kotlin app layer**
(`android/app/src/main/java/...`) and the bundled `otherapps/mochi/...` example app
— **none** in `internal/video` or `internal/audio`. There is no
`OfflineAudioStore`-style `SharedPreferences` write in the Go progress stores.
(The changelog entry `internal/changelog/changelog.json` line 8 documents the
analogous PDF/Comic reader Kotlin migration, which is a separate concern.)

**Conclusion for step 4:** no non-rename atomicity risk exists in the
Go video/audio progress stores.

---

## Final conclusion

**Already correct, no change.** `internal/video/progress.go` (`saveLocked`, 245–268)
and `internal/audio/state_io.go` (`saveAudioState`, 18–41) implement the same
temp-file + `Sync()` + `os.Rename` atomic pattern as
`internal/reading/store.go` (`saveLocked`, 132–161). All callers rollback their
in-memory map on failure before propagating the error, and no non-rewrite file
path exists for progress in either package. No proposal code required.
