package web

import (
	"testing"
	"time"
)

// Login checks the credential generation and issues its session while holding transitionMu. The bump that revokes an
// account has to queue behind that, or both the bump and the sweep can land between the check and the issue and the
// sign-in ends with a session for credentials that were just revoked.
func TestRevokingWaitsForASignInThatIsIssuingASession(t *testing.T) {
	t.Parallel()
	auth := newSessionAuth("reader", "secret")
	for name, revoke := range map[string]func(){
		"revokeAccount":     func() { _ = auth.revokeAccount("someone") },
		"forgetCredentials": func() { auth.forgetCredentials() },
	} {
		auth.transitionMu.Lock() // a sign-in is between its generation check and its session
		before := auth.credentialGeneration.Load()
		done := make(chan struct{})
		go func() { revoke(); close(done) }()
		// Deliberate observation window: revoke must stay blocked while the sign-in
		// holds transitionMu. A slow host only makes this pass too early, not fail.
		select {
		case <-done:
			auth.transitionMu.Unlock()
			t.Fatalf("%s ran while a sign-in held the transition lock", name)
		case <-time.After(60 * time.Millisecond):
		}
		if auth.credentialGeneration.Load() != before {
			auth.transitionMu.Unlock()
			t.Fatalf("%s changed the generation under the sign-in's feet", name)
		}
		auth.transitionMu.Unlock()
		select {
		case <-done:
		case <-time.After(testWaitLimit):
			t.Fatalf("%s never finished once the sign-in released the lock", name)
		}
	}
}
