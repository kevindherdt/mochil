# Bough hunt 2026-11-12

## Files read
- internal/narration/transcribe.go (all 107 lines)
- internal/narration/voices.go (all 196 lines)
- Also read supporting internal files to confirm intended behavior: transcribe_test.go, voices_test.go.
- `go vet ./internal/narration/`: clean. `go test ./internal/narration/`: ok (cached).

## Functions checked
transcribe.go: CanTranscribe, Transcribe.
voices.go: NewVoices, ValidLanguage, path, read, List, Get, StatePath, SamplePath, cleanName, Rename, Delete, writeVoice, newVoiceID.

## Finding
No bug found.

## What I ruled out (each with a real triggering sequence or a "cannot trigger")
- Transcribe temp-file leak (transcribe.go 53-57): `os.CreateTemp` is followed by `defer os.Remove(file.Name())`, which fires on every path including both error returns. The success path writes then closes; the defer still removes it. No leak, no orphan.
- Marshalling error swallowed (transcribe.go 66): `input, _ := json.Marshal(...)`. If it ever failed, `input` is nil and `bytes.NewReader(nil)` yields an empty stdin, so the worker reads nothing and emits an error code the switch maps to ErrFailed / ErrRecognitionUnavailable. No panic. The error-path tests (TestTranscribeReadsTheWorkersAnswer: "noise only", empty recording) confirm this handling.
- cmd.Run() error ignored (transcribe.go 77): by design — the worker prints the structured `NARRATION_TRANSCRIPT:` line and output parsing decides the result; a failing worker still prints why. exec.CommandContext kills the child on the 90s context timeout (line 71-72), so there is no zombie process and no leak. The timeout branch is exercised by the trailing `if ctx.Err() != nil` returning "took too long".
- Recording size bounds (transcribe.go 50-51): len(recording) is checked against 0 and MaxTranscribeBytes (12 << 20) before any allocation; no slice arithmetic can go out of range.
- First-marked-line semantics (transcribe.go 78-101): only the first line carrying the mark is parsed, then the loop breaks. Verified against the test's single-line cases; matches the "one spoken turn" design comment.
- voices.go encoding/hex import (line 5): vet passed, so `encoding/hex` resolves and `hex.EncodeToString` is used correctly. Not a concern.
- newVoiceID randomness (voices.go 192-196): `crypto/rand.Read` fills 16 bytes → 32 hex chars, satisfying the `^[0-9a-f]{32}$` regex. crypto/rand never returns a partial fill on success, so the discarded error can't produce a short/invalid id. The id is only ever used as a subfolder name. Not a bug.
- writeVoice atomicity + leak (voices.go 171-190): writes to a temp file in the same dir then `os.Rename` (atomic on one filesystem). On write/close error it closes and returns, and the deferred `os.Remove(tmp.Name())` cleans the orphan. On success the temp is renamed away and the deferred Remove is a harmless no-op against the now-absent path. No leak, no torn write.
- read()/path() traversal (voices.go 59-86): `path()` guards `v == nil` and validates the id regex before any Join, so `..` / empty / non-hex ids cannot escape the folder. `read()` also rejects `voice.ID != id` and returns `Voice{}` on any stat/read/parse failure — no nil-deref, no fabricated entry. TestRenameDeleteAndIDsAreChecked drives `../../etc`, ``, `ABCDEF`, and 32x'g' through StatePath/Delete and confirms all reject.
- Lock coverage (voices.go): `mu` is held in Rename and Delete across read+write/remove. List/Get/StatePath/SamplePath are read-only and lock-free by design.
- List() vs Delete()/Rename() concurrency (List 89-108 vs Delete 158-169): the only plausible race. But List re-derives each voice's directory from the validated id via read(), which re-checks the state file exists. Under a concurrent Delete, List observes either the pre-removal voice (lists a real voice) or the post-removal state (read() returns false, omits it). Both outcomes are valid subsets of existing voices — there is no sequence that yields a crash, a duplicate, or a fabricated voice. No wrong-output triggering sequence exists, so not a bug.

## Proposed diff
None.

## Why it is safe
Both files hold real guards on every external input (recording size, id regex, state-file existence), use deferred cleanup on every error path, write voice files atomically via temp+rename, and the full narration test suite passes with `go vet` clean. `List` being lock-free is intentional and provably produces only valid snapshots even against concurrent deletes/renames. No change warranted.
