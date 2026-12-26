package web

import (
	"testing"
	"time"
)

// testWaitLimit is deliberately generous: these waits only guard against a
// hang, so a busy machine must never make them expire before the condition
// under test has had time to happen. It is not a deadline for the behaviour
// itself.
const testWaitLimit = 30 * time.Second

// waitForCondition polls condition until it is true, failing the test only
// once testWaitLimit has elapsed. The short sleep is the poll interval, not a
// fixed wait for work to finish.
func waitForCondition(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(testWaitLimit)
	for {
		if condition() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s (waited %s)", what, testWaitLimit)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
