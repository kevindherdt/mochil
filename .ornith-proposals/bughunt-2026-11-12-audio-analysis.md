# Bug hunt: internal/audio/analysis.go, internal/audio/analysis_queue.go

## Files read
- /mnt/data/DEV/opds/internal/audio/analysis.go (93 lines, full)
- /mnt/data/DEV/opds/internal/audio/analysis_queue.go (78 lines, full)
- Related (context): internal/audio/analysis_store.go, internal/audio/store.go (Open), internal/jobs/pool.go, internal/jobs/progress.go, existing tests analysis_test.go & analysis_queue_test.go.
- Go stdlib source: /root/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.0.linux-amd64/src/os/exec/exec.go

## Commands run
- `go vet ./internal/audio/` -> clean
- `go test ./internal/audio/` -> ok (cached)

## Functions checked
analysis.go: NewFFAnalyzer, FFAnalyzer.Analyze, parseAnalysis, tailBuffer.Write/String.
analysis_queue.go: NewAnalysisQueue, AnalysisQueue.Submit, Jobs, Close.
analysis_store.go: Store.ApplyAnalysis, Store.MissingAnalysis.
store.go: Store.Open.

## Finding
No bug found.

### Candidate considered and ruled out (data race on tailBuffer)
analysis.go assigns the same *tailBuffer to both command.Stdout and command.Stderr:
    stderr := &tailBuffer{maximum: 256 << 10}
    command.Stdout = stderr
    command.Stderr = stderr
Naively this looks like a concurrent-write race (two goroutines calling tailBuffer.Write -> append). But Go 1.26's os/exec serializes this exact case:
- writerDescriptor (exec.go:580-607) spawns one copy goroutine per distinct non-*os.File writer.
- childStderr (exec.go:569-573):
    func (c *Cmd) childStderr(childStdout *os.File) (*os.File, error) {
        if c.Stderr != nil && interfaceEqual(c.Stderr, c.Stdout) {
            return childStdout, nil   // reuse stdout fd -> single pipe, single copy goroutine
        }
        return c.writerDescriptor(c.Stderr)
    }
- Cmd field comment (exec.go:222-224): "If Stdout and Stderr are the same writer, and have a type that can be compared with ==, at most one goroutine at a time will call Write."
Since *tailBuffer is a pointer (interfaceEqual == true), only ONE copy goroutine ever calls tailBuffer.Write. Not a race. This also matches the existing passing test TestParseAnalysisUsesFinalSummary.

## Why it is safe (other things verified)
- ffmpeg fd wiring: ExtraFiles[0] -> child fd 3, input "/proc/self/fd/3" -> correct.
- file.Close via defer after Run; ExtraFiles keeps child fd open only for lifetime of child.
- parseAnalysis takes the LAST loudness/peak match (summary block), validates ranges, clamps gain to [-60,30]; math verified against test.
- tailBuffer keeps the last `maximum` bytes, so trailing summary is retained even if output > 256KB.
- Queue: Analyze wrapped in context.WithTimeout(...,30m) with cancel() called unconditionally after Analyze returns -> no context leak.
- store.Open returns non-nil Item only when err == nil; queue reads opened.Reversion only on err==nil -> no nil deref.
- ApplyAnalysis early-returns (0,nil) when results is empty, so the zero-missing-items path has no side effects.
- jobs.Report return bool is ignored, but loop cancellation is gated by ctx.Err() at the top of each iteration.
