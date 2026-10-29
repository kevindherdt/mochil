package web

import (
	"log/slog"
	"runtime/debug"
)

// contained runs work that no request is waiting on. A panic there would end the whole process, and with it every
// stream and library, so it is logged and ends only that piece of work.
func contained(what string, work func()) {
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("background work panicked", "work", what, "panic", recovered, "stack", string(debug.Stack()))
		}
	}()
	work()
}
