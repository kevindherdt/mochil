package web

import "testing"

// Once an account approves a code the pairing is spent. approvalToken ignored that, so a second signed-in account could
// fetch a fresh token for the same code and approve it again, replacing the account the TV was about to receive.
func TestAnApprovedPairingCannotBeApprovedAgain(t *testing.T) {
	t.Parallel()
	store := newAndroidPairingStore()
	_, code, _, ok := store.create("Living room TV")
	if !ok {
		t.Fatal("could not start a pairing")
	}
	token, ok := store.approvalToken(code)
	if !ok {
		t.Fatal("no approval token for a pending code")
	}
	if _, ok := store.approve(code, token, "alice"); !ok {
		t.Fatal("the first approval failed")
	}
	if _, ok := store.approvalToken(code); ok {
		t.Fatal("an approved pairing handed out another approval token")
	}
	if _, ok := store.approve(code, token, "mallory"); ok {
		t.Fatal("an approved pairing was approved a second time")
	}
	for _, pairing := range store.pending {
		if pairing.Account != "alice" {
			t.Fatalf("the pairing now belongs to %q, want alice", pairing.Account)
		}
	}
}
