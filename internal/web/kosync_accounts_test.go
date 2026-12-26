package web

import (
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

// Open registration answered 201 for any free name, including the name of a Mochil account that had not yet signed in
// from KOReader: whoever registered first held the sync key for that person's positions.
func TestOpenRegistrationCannotClaimAMochilUsername(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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

// A password reset has to end the old password's derived key, without throwing the positions away and without
// leaving the account unable to sync again. Its name is reserved to it, so a cleared key could never be re-issued.
func TestAResetReKeysToTheNewPasswordAndKeepsProgress(t *testing.T) {
	t.Parallel()
	store, err := newKoSyncStore(filepath.Join(t.TempDir(), "kosync.json"), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ensureUser("alice", "secret"); err != nil {
		t.Fatal(err)
	}
	store.data.Users["alice"].Progress["doc"] = koSyncProgress{Document: "doc", Percentage: 0.5}
	// What the reset handler does: the new password's key replaces the old one.
	if err := store.ensureUser("alice", "a newer secret"); err != nil {
		t.Fatal(err)
	}
	user := store.data.Users["alice"]
	if user == nil || len(user.Progress) != 1 {
		t.Fatal("the reader's progress was lost")
	}
	if authenticateKoSyncUser(user, "5ebe2294ecd0e0f08eab7690d2a6ee69") { // md5("secret")
		t.Fatal("the old password still authenticates")
	}
	if !authenticateKoSyncUser(user, md5Hex(t, "a newer secret")) {
		t.Fatal("the new password does not authenticate: the account would be locked out of its own sync")
	}
}

// md5Hex is the key a KOReader sends: the md5 of the password.
func md5Hex(t *testing.T, password string) string {
	t.Helper()
	sum := md5.Sum([]byte(password))
	return hex.EncodeToString(sum[:])
}

// This store authorises on its own key hash, so a disabled Mochil account kept reading and writing its positions with
// the key it already held. An administrator's disable has to reach the device.
func TestADisabledAccountCannotSyncWithAKeyThatStillMatches(t *testing.T) {
	t.Parallel()
	store, err := newKoSyncStore(filepath.Join(t.TempDir(), "kosync.json"), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ensureUser("alice", "secret"); err != nil {
		t.Fatal(err)
	}
	for _, attempt := range []struct {
		active bool
		want   int
	}{{true, http.StatusOK}, {false, http.StatusUnauthorized}} {
		active := attempt.active
		store.accountActive = func(name string) (bool, bool) { return name == "alice", active }
		response := httptest.NewRecorder()
		store.serveHTTP(response, koSyncRequest(http.MethodGet, "/users/auth", "alice", md5Hex(t, "secret"), ""))
		if response.Code != attempt.want {
			t.Fatalf("account active=%v: auth = %d, want %d", active, response.Code, attempt.want)
		}
	}
}
