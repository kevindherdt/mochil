// Package safely keeps a failure in one piece of background work from taking the whole server down.
package safely

import (
	"log/slog"
	"runtime/debug"
)

// Recover is for "defer safely.Recover(...)" at the top of a goroutine: a panic is logged and ends only that goroutine.
func Recover(what string) {
	if recovered := recover(); recovered != nil {
		slog.Error("background work panicked", "work", what, "panic", recovered, "stack", string(debug.Stack()))
	}
}

// Run does work that no request is waiting on, containing a panic the same way.
func Run(what string, work func()) {
	defer Recover(what)
	work()
}
