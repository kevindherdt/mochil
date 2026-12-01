package web

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

// Open registration answered 201 for any free name, including the name of a Mochil account that had not yet signed in
// from KOReader: whoever registered first held the sync key for that person's positions.
func TestOpenRegistrationCannotClaimAMochilUsername(t *testing.T) {
	store, err := newKoSyncStore(filepath.Join(t.TempDir(), "kosync.json"), true)
	if err != nil {
		t.Fatal(err)
	}
	store.reserved = func(name string) bool { return name == "Alice" }
	claim := httptest.NewRecorder()
	store.serveHTTP(claim, koSyncRequest(http.MethodPost, "/users/create", "", "", `{"username":"Alice","password":"key"}`))
	if claim.Code != http.StatusPaymentRequired {
		t.Fatalf("registering a Mochil username = %d, want 402", claim.Code)
	}
	free := httptest.NewRecorder()
	store.serveHTTP(free, koSyncRequest(http.MethodPost, "/users/create", "", "", `{"username":"stranger","password":"key"}`))
	if free.Code != http.StatusCreated {
		t.Fatalf("registering a free name = %d, want 201", free.Code)
	}
}

// Deleting an account left its KOSync key and reading history behind, so the old credential kept working.
func TestDeletingAKoSyncUserRemovesItsKeyAndPositions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kosync.json")
	store, err := newKoSyncStore(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ensureUser("alice", "secret"); err != nil {
		t.Fatal(err)
	}
	if err := store.deleteUser("alice"); err != nil {
		t.Fatal(err)
	}
	reloaded, err := newKoSyncStore(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.data.Users["alice"] != nil {
		t.Fatal("the user survived deletion and a reload")
	}
}

// A password reset has to end the old password's derived key, without throwing the positions away.
func TestRevokingTheKeyStopsTheOldPasswordButKeepsProgress(t *testing.T) {
	store, err := newKoSyncStore(filepath.Join(t.TempDir(), "kosync.json"), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ensureUser("alice", "secret"); err != nil {
		t.Fatal(err)
	}
	store.data.Users["alice"].Progress["doc"] = koSyncProgress{Document: "doc", Percentage: 0.5}
	if err := store.revokeKey("alice"); err != nil {
		t.Fatal(err)
	}
	user := store.data.Users["alice"]
	if user == nil || len(user.Progress) != 1 {
		t.Fatal("the reader's progress was lost")
	}
	if authenticateKoSyncUser(user, "5ebe2294ecd0e0f08eab7690d2a6ee69") { // md5("secret")
		t.Fatal("the old password still authenticates")
	}
}
