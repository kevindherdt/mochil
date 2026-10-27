package jobs

import "context"

type progressReporter func(current, total int64, message string)
type progressContextKey struct{}

// Report updates bounded, public-safe progress for the running job associated
// with ctx. It returns false outside a Pool worker or after cancellation.
func Report(ctx context.Context, current, total int64, message string) bool {
	if ctx == nil || current < 0 || total < 0 || (total > 0 && current > total) {
		return false
	}
	reporter, ok := ctx.Value(progressContextKey{}).(progressReporter)
	if !ok {
		return false
	}
	if len(message) > 120 {
		message = message[:120]
	}
	reporter(current, total, message)
	return true
}
