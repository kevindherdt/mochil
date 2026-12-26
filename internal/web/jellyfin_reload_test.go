package web

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mochil/internal/jellyfinsource"
)

func newReloadJellyfinHandler(t *testing.T, cfg MultiConfig, libraries []Library) http.Handler {
	t.Helper()
	handler, err := NewMulti(cfg, libraries, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func closeReloadHandler(handler http.Handler) {
	if closer, ok := handler.(interface{ Close() }); ok {
		closer.Close()
	}
}

func reloadJellyfinConfig(directory string, stores *StoreSet) MultiConfig {
	return MultiConfig{
		Username:             "owner",
		Password:             "owner password",
		ReadingState:         filepath.Join(directory, "reading-state.json"),
		Stores:               stores,
		jellyfinQuickConnect: jellyfinsource.Options{PollInterval: 5 * time.Millisecond, PendingTTL: 2 * time.Second, MaxUnreachablePolls: 2},
	}
}

func jellyfinSummaryID(t *testing.T, responseBody string) string {
	t.Helper()
	var summary struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(responseBody), &summary); err != nil || summary.ID == "" {
		t.Fatalf("connection response %q: %v", responseBody, err)
	}
	return summary.ID
}

func addJellyfinWebConnection(t *testing.T, handler http.Handler, serverURL string, cookie *http.Cookie) string {
	t.Helper()
	created := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections",
		fmt.Sprintf(`{"server_url":%q,"username":"alice","password":"jellyfin-password"}`, serverURL), cookie)
	if created.Code != http.StatusCreated {
		t.Fatalf("add connection = %d %s", created.Code, created.Body.String())
	}
	return jellyfinSummaryID(t, created.Body.String())
}

// A live settings reload builds a second handler while the first is still
// serving. Both generations must mutate one connection store: a connection
// saved through the old generation after the replacement opened its state
// would otherwise be erased by the next change through the new generation.
func TestJellyfinLiveReloadSharesOneConnectionStore(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	firstFake := newWebFakeJellyfin(t)
	secondFake := newWebFakeJellyfin(t)
	directory := t.TempDir()
	stores := NewStoreSet()
	cfg := reloadJellyfinConfig(directory, stores)
	libraries := []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{}}}

	first := newReloadJellyfinHandler(t, cfg, libraries)
	firstClosed := false
	t.Cleanup(func() {
		if !firstClosed {
			closeReloadHandler(first)
		}
	})
	firstCookie := jellyfinSourceLogin(t, first, "owner", "owner password")
	connectionA := addJellyfinWebConnection(t, first, firstFake.server.URL, firstCookie)

	// The reload publishes a replacement while the old handler is still live.
	second := newReloadJellyfinHandler(t, cfg, libraries)
	t.Cleanup(func() { closeReloadHandler(second) })
	secondCookie := jellyfinSourceLogin(t, second, "owner", "owner password")

	// During the reload the old generation saves another connection.
	connectionB := addJellyfinWebConnection(t, first, secondFake.server.URL, firstCookie)

	// Closing the old generation stops its service but must leave the shared
	// store usable under the new handler.
	closeReloadHandler(first)
	firstClosed = true

	renamed := jellyfinAPIRequest(second, http.MethodPatch, "/api/jellyfin/connections/"+connectionA, `{"name":"Living room"}`, secondCookie)
	if renamed.Code != http.StatusOK || !strings.Contains(renamed.Body.String(), `"name":"Living room"`) {
		t.Fatalf("rename through replacement = %d %s", renamed.Code, renamed.Body.String())
	}

	stored, _ := readStoredJellyfin(t, directory)
	byID := map[string]struct {
		name      string
		serverURL string
	}{}
	for _, connections := range stored.Accounts {
		for _, connection := range connections {
			byID[connection.ID] = struct {
				name      string
				serverURL string
			}{connection.Name, connection.ServerURL}
		}
	}
	if len(byID) != 2 {
		t.Fatalf("stored connections = %#v, want both %s and %s", stored, connectionA, connectionB)
	}
	if byID[connectionA].name != "Living room" || byID[connectionA].serverURL != firstFake.server.URL {
		t.Fatalf("connection A after rename = %#v", byID[connectionA])
	}
	if byID[connectionB].serverURL != secondFake.server.URL {
		t.Fatalf("connection saved by the old generation was lost: %#v", byID)
	}
	listed := jellyfinAPIRequest(second, http.MethodGet, "/api/jellyfin/connections", "", secondCookie)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), connectionB) {
		t.Fatalf("replacement list = %d %s", listed.Code, listed.Body.String())
	}
}

// A reload that cannot publish its replacement leaves the running handler and
// its connection store untouched, even though the failed build wrapped the
// live store before failing.
func TestJellyfinFailedReloadKeepsRunningConnectionStore(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebFakeJellyfin(t)
	otherFake := newWebFakeJellyfin(t)
	directory := t.TempDir()
	stores := NewStoreSet()
	cfg := reloadJellyfinConfig(directory, stores)
	libraries := []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{}}}

	first := newReloadJellyfinHandler(t, cfg, libraries)
	t.Cleanup(func() { closeReloadHandler(first) })
	cookie := jellyfinSourceLogin(t, first, "owner", "owner password")
	connectionA := addJellyfinWebConnection(t, first, fake.server.URL, cookie)

	// This replacement reaches persistent-store setup (adopting the live
	// Jellyfin store) and then fails while configuring duplicate libraries.
	failed, err := NewMulti(cfg, []Library{
		{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{}},
		{ID: "books", Name: "Duplicate", Kind: "books", Store: staticBackend{}},
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil {
		t.Fatal("duplicate library configuration was accepted")
	}
	if failed != nil {
		closeReloadHandler(failed)
	}

	connectionB := addJellyfinWebConnection(t, first, otherFake.server.URL, cookie)
	renamed := jellyfinAPIRequest(first, http.MethodPatch, "/api/jellyfin/connections/"+connectionA, `{"name":"Still running"}`, cookie)
	if renamed.Code != http.StatusOK || !strings.Contains(renamed.Body.String(), `"name":"Still running"`) {
		t.Fatalf("rename after failed reload = %d %s", renamed.Code, renamed.Body.String())
	}
	stored, _ := readStoredJellyfin(t, directory)
	total := 0
	for _, connections := range stored.Accounts {
		total += len(connections)
	}
	if total != 2 {
		t.Fatalf("stored connections after failed reload = %#v, want 2", stored)
	}
	listed := jellyfinAPIRequest(first, http.MethodGet, "/api/jellyfin/connections", "", cookie)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), connectionA) || !strings.Contains(listed.Body.String(), connectionB) {
		t.Fatalf("running list after failed reload = %d %s", listed.Code, listed.Body.String())
	}
}

// Closing the old generation ends its Quick Connect pollers; the replacement
// inherits the connection store and reports the old pending attempt expired.
func TestJellyfinReloadCloseStopsOldQuickConnect(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebFakeJellyfin(t)
	directory := t.TempDir()
	stores := NewStoreSet()
	cfg := reloadJellyfinConfig(directory, stores)
	libraries := []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{}}}

	first := newReloadJellyfinHandler(t, cfg, libraries)
	firstClosed := false
	t.Cleanup(func() {
		if !firstClosed {
			closeReloadHandler(first)
		}
	})
	cookie := jellyfinSourceLogin(t, first, "owner", "owner password")
	connectionID := addJellyfinWebConnection(t, first, fake.server.URL, cookie)

	started := jellyfinAPIRequest(first, http.MethodPost, "/api/jellyfin/connections/quick-connect",
		fmt.Sprintf(`{"server_url":%q}`, fake.server.URL), cookie)
	if started.Code != http.StatusCreated {
		t.Fatalf("quick connect start = %d %s", started.Code, started.Body.String())
	}
	var pending struct {
		PendingID string `json:"pending_id"`
	}
	if err := json.Unmarshal(started.Body.Bytes(), &pending); err != nil || pending.PendingID == "" {
		t.Fatalf("quick connect start body = %s: %v", started.Body.String(), err)
	}
	waitForQuickConnectPolls(t, fake, 1)

	second := newReloadJellyfinHandler(t, cfg, libraries)
	t.Cleanup(func() { closeReloadHandler(second) })
	secondCookie := jellyfinSourceLogin(t, second, "owner", "owner password")

	closeReloadHandler(first)
	firstClosed = true
	// Observation window, not a wait for work to finish: a poller that outlived the
	// old generation would poll again every 5ms. A busy host only risks passing this
	// too early, never failing it.
	time.Sleep(20 * time.Millisecond)
	_, pollsAfterClose, _ := fake.quickConnectCounts()
	time.Sleep(40 * time.Millisecond)
	if _, pollsLater, _ := fake.quickConnectCounts(); pollsLater != pollsAfterClose {
		t.Fatalf("old generation's Quick Connect poller kept running: %d -> %d", pollsAfterClose, pollsLater)
	}
	status := jellyfinAPIRequest(second, http.MethodGet, "/api/jellyfin/connections/quick-connect/"+pending.PendingID, "", secondCookie)
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"status":"expired"`) {
		t.Fatalf("old pending Quick Connect through replacement = %d %s", status.Code, status.Body.String())
	}
	renamed := jellyfinAPIRequest(second, http.MethodPatch, "/api/jellyfin/connections/"+connectionID, `{"name":"After reload"}`, secondCookie)
	if renamed.Code != http.StatusOK {
		t.Fatalf("replacement store unusable after old close = %d %s", renamed.Code, renamed.Body.String())
	}
}

// Closing the old generation drops its running playbacks, asks Jellyfin to
// stop the active encoding, and leaves the shared store usable under the
// replacement.
func TestJellyfinReloadCloseEndsOldPlayback(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	directory := t.TempDir()
	stores := NewStoreSet()
	cfg := MultiConfig{
		AllowOpen:    true,
		ReadingState: filepath.Join(directory, "reading-state.json"),
		Stores:       stores,
		jellyfinQuickConnect: jellyfinsource.Options{
			PlaybackIdleTTL:       time.Minute,
			PlaybackSweepInterval: time.Minute,
		},
	}
	libraries := []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{}}}

	first := newReloadJellyfinHandler(t, cfg, libraries)
	firstClosed := false
	t.Cleanup(func() {
		if !firstClosed {
			closeReloadHandler(first)
		}
	})
	created := webPlaybackDo(first, http.MethodPost, "/api/jellyfin/connections",
		fmt.Sprintf(`{"server_url":%q,"username":"alice","password":"jellyfin-password"}`, fake.server.URL), nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("add connection = %d %s", created.Code, created.Body.String())
	}
	connectionID := jellyfinSummaryID(t, created.Body.String())

	second := newReloadJellyfinHandler(t, cfg, libraries)
	t.Cleanup(func() { closeReloadHandler(second) })

	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	indexPath := "/api/video-hls/" + url.PathEscape(moviesLibrary) + "/movie-1/1/index.m3u8"
	master := webPlaybackDo(first, http.MethodGet, indexPath, "", nil)
	if master.Code != http.StatusOK {
		t.Fatalf("old generation playback start = %d %s", master.Code, master.Body.String())
	}
	routes := jellyfinPlaylistRoutePattern.FindAllString(master.Body.String(), -1)
	playbackRoute := ""
	for _, route := range routes {
		if strings.HasSuffix(route, ".m3u8") {
			playbackRoute = route
			break
		}
	}
	if playbackRoute == "" {
		t.Fatalf("master playlist had no playback route: %s", master.Body.String())
	}

	closeReloadHandler(first)
	firstClosed = true
	if fake.encodingCount() < 1 {
		t.Fatal("closing the old generation did not stop its active Jellyfin encoding")
	}
	stale := webPlaybackDo(second, http.MethodGet, playbackRoute, "", nil)
	if stale.Code != http.StatusNotFound {
		t.Fatalf("replacement served old generation playback = %d %s, want 404", stale.Code, stale.Body.String())
	}
	renamed := webPlaybackDo(second, http.MethodPatch, "/api/jellyfin/connections/"+connectionID, `{"name":"After reload"}`, nil)
	if renamed.Code != http.StatusOK || !strings.Contains(renamed.Body.String(), `"name":"After reload"`) {
		t.Fatalf("replacement store unusable after old close = %d %s", renamed.Code, renamed.Body.String())
	}
}
