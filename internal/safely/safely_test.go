package safely

import "testing"

func TestRunContainsAPanicAndReturns(t *testing.T) {
	ran := false
	Run("test", func() { panic("boom") })
	Run("test", func() { ran = true })
	if !ran {
		t.Fatal("work after a panic did not run")
	}
}

func TestRecoverEndsOnlyTheGoroutineItGuards(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer Recover("test")
		panic("boom")
	}()
	<-done
}
