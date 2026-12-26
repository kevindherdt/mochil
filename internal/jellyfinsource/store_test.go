package jellyfinsource

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testConnection(id, serverURL, userID, token string) Connection {
	return Connection{
		ID:               id,
		Name:             "Home",
		ServerURL:        serverURL,
		JellyfinUserID:   userID,
		JellyfinUserName: "Alice",
		DeviceID:         "0123456789abcdef0123456789abcdef",
		AccessToken:      token,
		CreatedAt:        time.Unix(100, 0).UTC(),
		LastVerifiedAt:   time.Unix(100, 0).UTC(),
		Views:            []View{},
	}
}

func TestStoreHasConnectionsAcrossAllAccounts(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	if store.HasConnections() {
		t.Fatal("an empty store must not report a connection")
	}
	first := testConnection("id-0000000000000001", "http://one.example", "u1", "token-1")
	if _, err := store.Upsert("alice", first, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	if !store.HasConnections() {
		t.Fatal("a connection on one account must count for the server")
	}
	second := testConnection("id-0000000000000002", "http://two.example", "u2", "token-2")
	if _, err := store.Upsert("bob", second, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Remove("alice", first.ID); err != nil {
		t.Fatal(err)
	}
	if !store.HasConnections() {
		t.Fatal("a connection on any account keeps video needed")
	}
	if _, err := store.Remove("bob", second.ID); err != nil {
		t.Fatal(err)
	}
	if store.HasConnections() {
		t.Fatal("removing the last connection must clear the need")
	}
}

func TestNormalizeURL(t *testing.T) {
	valid := []struct{ raw, want string }{
		{" HTTP://Example.COM:8096/ ", "http://example.com:8096"},
		{"https://Example.com/jellyfin/", "https://example.com/jellyfin"},
		{"http://sub.Example.com:8096/Jelly///", "http://sub.example.com:8096/Jelly"},
		{"https://example.com/", "https://example.com"},
		{"https://[::1]:8096/jf/", "https://[::1]:8096/jf"},
	}
	for _, test := range valid {
		got, err := NormalizeURL(test.raw)
		if err != nil {
			t.Fatalf("NormalizeURL(%q): %v", test.raw, err)
		}
		if got != test.want {
			t.Fatalf("NormalizeURL(%q) = %q, want %q", test.raw, got, test.want)
		}
	}
	invalid := []string{
		"",
		"ftp://example.com",
		"http://",
		"http://user:pass@example.com",
		"http://example.com/?a=1",
		"http://example.com/?",
		"http://example.com/#frag",
		"http://example.com/#",
		"example.com",
	}
	for _, raw := range invalid {
		if got, err := NormalizeURL(raw); err == nil {
			t.Fatalf("NormalizeURL(%q) = %q, want error", raw, got)
		}
	}
}

func TestConnectionIDStableFormula(t *testing.T) {
	sum := sha256.Sum256([]byte("acct\x00http://media.example\x00jf-user"))
	want := hex.EncodeToString(sum[:10])
	got := ConnectionID("acct", "http://media.example", "jf-user")
	if got != want || len(got) != 20 {
		t.Fatalf("ConnectionID = %q (len %d), want %q", got, len(got), want)
	}
	if ConnectionID("other", "http://media.example", "jf-user") == got {
		t.Fatal("connection id did not depend on account id")
	}
	if ConnectionID("acct", "http://media.example/", "jf-user") == got {
		// The caller passes normalized URLs, so only the normalized form is stable.
		t.Fatal("connection id unexpectedly normalized the URL itself")
	}
	if ConnectionID("acct", "http://media.example", "other-user") == got {
		t.Fatal("connection id did not depend on Jellyfin user id")
	}
}

func TestStorePersists0600AndSummariesHideSecrets(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "jellyfin-connections.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	connection := testConnection("0123456789abcdef0123", "http://media.example", "jf-user", "secret-token-value")
	summary, err := store.Upsert("acct", connection, time.Unix(200, 0))
	if err != nil {
		t.Fatal(err)
	}
	if summary.Status != StatusConnected || summary.LastVerifiedAt.Unix() != 100 {
		t.Fatalf("unexpected summary: %#v", summary)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("store file mode = %o, want 600", info.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "secret-token-value") {
		t.Fatal("store file does not persist the token for later requests")
	}
	encodedSummary, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret-token-value", connection.DeviceID, connection.JellyfinUserID} {
		if strings.Contains(string(encodedSummary), secret) {
			t.Fatalf("summary JSON leaked %q: %s", secret, encodedSummary)
		}
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	loaded, found := reopened.Get("acct", connection.ID)
	if !found || loaded.AccessToken != "secret-token-value" || loaded.DeviceID != connection.DeviceID || len(loaded.Views) != 0 {
		t.Fatalf("reopened connection = %#v, found=%v", loaded, found)
	}
	if list := reopened.ListSummaries("acct"); len(list) != 1 || list[0].ID != connection.ID || list[0].Name != "Home" {
		t.Fatalf("reopened list = %#v", list)
	}
}

func TestStoreUpsertDedupesMaxEightAndKeepsStableFields(t *testing.T) {
	store, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	first := testConnection("id-0000000000000001", "http://one.example", "u1", "token-1")
	first.Name = "Living room"
	if _, err := store.Upsert("acct", first, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	updated := first
	updated.Name = "ignored replacement"
	updated.AccessToken = "token-2"
	updated.DeviceID = "fedcba9876543210fedcba9876543210"
	updated.NeedsReauth = true
	updated.LastVerifiedAt = time.Unix(300, 0)
	summary, err := store.Upsert("acct", updated, time.Unix(300, 0))
	if err != nil {
		t.Fatal(err)
	}
	loaded, _ := store.Get("acct", first.ID)
	if loaded.Name != "Living room" || loaded.DeviceID != first.DeviceID || loaded.AccessToken != "token-2" || loaded.NeedsReauth || summary.LastVerifiedAt.Unix() != 300 {
		t.Fatalf("update did not preserve stable fields: %#v summary=%#v", loaded, summary)
	}
	for index := 2; index <= MaximumConnectionsPerAccount; index++ {
		id := "id-" + strings.Repeat("0", 16) + string(rune('0'+index))
		if len(id) > 20 {
			id = id[:20]
		}
		connection := testConnection(id, "http://server.example", "u"+id, "token")
		if _, err := store.Upsert("acct", connection, time.Unix(100, 0)); err != nil {
			t.Fatalf("connection %d: %v", index, err)
		}
	}
	extra := testConnection("id-9999999999999999", "http://extra.example", "ux", "token")
	if _, err := store.Upsert("acct", extra, time.Unix(100, 0)); !errors.Is(err, ErrLimit) {
		t.Fatalf("ninth connection error = %v, want ErrLimit", err)
	}
	if len(store.ListSummaries("acct")) != MaximumConnectionsPerAccount {
		t.Fatalf("connection count = %d, want %d", len(store.ListSummaries("acct")), MaximumConnectionsPerAccount)
	}
}

func TestStoreRenameRemoveAndDeleteAccount(t *testing.T) {
	store, _ := Open("")
	one := testConnection("id-0000000000000001", "http://one.example", "u1", "token-one")
	two := testConnection("id-0000000000000002", "http://two.example", "u2", "token-two")
	if _, err := store.Upsert("acct", one, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Upsert("other", two, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Rename("acct", one.ID, "  Den  "); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Rename("acct", one.ID, "   "); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("blank rename error = %v", err)
	}
	if _, err := store.Rename("acct", "missing", "Den"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing rename error = %v", err)
	}
	if loaded, _ := store.Get("acct", one.ID); loaded.Name != "Den" {
		t.Fatalf("renamed name = %q", loaded.Name)
	}
	removed, err := store.Remove("acct", one.ID)
	if err != nil || removed.AccessToken != "token-one" {
		t.Fatalf("remove = %#v, %v", removed, err)
	}
	if _, found := store.Get("acct", one.ID); found {
		t.Fatal("removed connection still present")
	}
	if _, err := store.Remove("acct", one.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second remove error = %v", err)
	}
	if _, err := store.Upsert("acct", one, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	deleted, err := store.DeleteAccount("acct")
	if err != nil || len(deleted) != 1 || deleted[0].ID != one.ID {
		t.Fatalf("delete account = %#v, %v", deleted, err)
	}
	if len(store.ListSummaries("acct")) != 0 {
		t.Fatal("account connections remained after delete")
	}
	if len(store.ListSummaries("other")) != 1 {
		t.Fatal("another account's connection was removed")
	}
}

func TestStoreStatusTracksReauthAndUnreachable(t *testing.T) {
	store, _ := Open("")
	connection := testConnection("id-0000000000000001", "http://one.example", "u1", "token")
	if _, err := store.Upsert("acct", connection, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	store.SetUnreachable("acct", connection.ID, true)
	if list := store.ListSummaries("acct"); list[0].Status != StatusUnreachable {
		t.Fatalf("status = %q, want unreachable", list[0].Status)
	}
	if err := store.SetNeedsReauth("acct", connection.ID, true); err != nil {
		t.Fatal(err)
	}
	if list := store.ListSummaries("acct"); list[0].Status != StatusReauth {
		t.Fatalf("status = %q, want reauth", list[0].Status)
	}
	summary, err := store.MarkVerified("acct", connection.ID, time.Unix(500, 0), "Alice Updated")
	if err != nil {
		t.Fatal(err)
	}
	if summary.Status != StatusConnected || summary.JellyfinUserName != "Alice Updated" || summary.LastVerifiedAt.Unix() != 500 {
		t.Fatalf("verified summary = %#v", summary)
	}
}

func TestOpenRejectsDamagedOrOversizedState(t *testing.T) {
	directory := t.TempDir()
	bad := filepath.Join(directory, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"version":1,"accounts":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(bad); err == nil {
		t.Fatal("damaged JSON opened")
	}
	oversized := filepath.Join(directory, "large.json")
	if err := os.WriteFile(oversized, []byte(strings.Repeat(" ", maximumStateBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(oversized); err == nil {
		t.Fatal("oversized state opened")
	}
	wrongVersion := filepath.Join(directory, "version.json")
	if err := os.WriteFile(wrongVersion, []byte(`{"version":2,"accounts":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(wrongVersion); err == nil {
		t.Fatal("unsupported version opened")
	}
}

func TestStoreReadsLegacyViewWithoutInferredKind(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "legacy.json")
	legacy := `{"version":1,"accounts":{"acct":[{"id":"0123456789abcdef0123","name":"Home","server_url":"http://media.example","jellyfin_user_id":"jf-user","jellyfin_user_name":"Alice","device_id":"0123456789abcdef0123456789abcdef","access_token":"token","needs_reauth":false,"created_at":"1970-01-01T00:00:00Z","last_verified_at":"1970-01-01T00:00:00Z","views":[{"id":"view-torbox","name":"TorBox","collection_type":"","count":105}]}]}}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatalf("open legacy store: %v", err)
	}
	record, found := store.Get("acct", "0123456789abcdef0123")
	if !found || len(record.Views) != 1 {
		t.Fatalf("legacy record = %#v, found=%v", record, found)
	}
	view := record.Views[0]
	if view.ID != "view-torbox" || view.Name != "TorBox" || view.CollectionType != "" || view.InferredKind != "" || view.Count != 105 {
		t.Fatalf("legacy view = %#v", view)
	}
}
