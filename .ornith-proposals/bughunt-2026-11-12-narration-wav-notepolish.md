# Bug hunt 2026-11-12

## Files read
- internal/narration/wav.go (full, 27 lines)
- internal/notepolish/notepolish.go (full, 110 lines)
- go vet ./internal/narration/ ./internal/notepolish/ -> clean
- go test ./internal/narration/ ./internal/notepolish/ -> ok (both)

## Functions checked
wav.go: (Audio).WAV
notepolish.go: SplitFrontMatter, Message, CleanReply, Assemble, Lost, short, Plausible

## Finding
No bug found.

internal/narration/wav.go:
- (Audio).WAV emits a valid mono 16-bit PCM WAV. Fields: RIFF + (36+size) + "WAVE" + "fmt " + 16 + PCM(1) + mono(1) + rate + rate*2 (byte rate = rate*1ch*2) + block-align 2 + bits-per-sample 16 + "data" + size + PCM. Total header is 44 bytes (test TestWAVHasAValidHeader asserts 44+size). binary.Write errors are ignored with `_ =`, which is safe because writing to a bytes.Buffer never fails for these numeric types. No leaks/races/nil-drefs.

internal/notepolish/notepolish.go:
- All functions pure, single-threaded, no I/O, no locks. SplitFrontMatter/CleanReply/Assemble/Lost/Plausible behavior is pinned by passing unit tests (TestSplitFrontMatterKeepsPropertiesOutOfTheText, TestCleanReplyRemovesAWrappingFenceOnly, TestAssembleRestoresFrontMatterAndTrailingNewline, TestLostReportsMissingLinksTokensAndCodeWithoutEchoingSecrets, TestPlausibleRejectsEmptyAndWildlyDifferentAnswers). No off-by-one, no unchecked errors matter (strings/regexp only), no nil-deref (m != nil guards before indexing).

## Proposed diff
None.

## Why it is safe
No change required. Both files compile, vet clean, and all existing tests pass.
