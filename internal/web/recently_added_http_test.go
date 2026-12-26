package web

import (
	"archive/zip"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mochil/internal/added"
	"mochil/internal/audio"
	"mochil/internal/catalog"
	"mochil/internal/video"
)

type recentAddedTestView struct {
	ID          string `json:"id"`
	LibraryID   string `json:"library_id"`
	LibraryName string `json:"library_name"`
	Kind        string `json:"kind"`
	EntryKind   string `json:"entry_kind"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle"`
	ArtworkURL  string `json:"artwork_url"`
	AddedAt     int64  `json:"added_at"`
	Count       int    `json:"count"`
	ItemID      string `json:"item_id"`
}

func openRecentTestAdded(t *testing.T) (*added.Store, string, *time.Time) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "added.json")
	store, err := added.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	store.SetClock(func() time.Time { return clock })
	return store, path, &clock
}

func newRecentTestHandler(t *testing.T, addedStore *added.Store, libraries []Library) http.Handler {
	t.Helper()
	handler, err := NewMulti(MultiConfig{AllowOpen: true, Added: addedStore}, libraries, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if closer, ok := handler.(interface{ Close() }); ok {
		t.Cleanup(closer.Close)
	}
	return handler
}

func getRecentTestAdded(t *testing.T, handler http.Handler, cookies ...*http.Cookie) []recentAddedTestView {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/api/recently-added", nil)
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("GET /api/recently-added = %d %s", response.Code, response.Body.String())
	}
	var items []recentAddedTestView
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode recently-added: %v (%s)", err, response.Body.String())
	}
	return items
}

func recentTestLogin(t *testing.T, handler http.Handler, username, password string) *http.Cookie {
	t.Helper()
	login := httptest.NewRecorder()
	handler.ServeHTTP(login, loginPOST(t, handler, url.Values{"username": {username}, "password": {password}}))
	if login.Code != http.StatusSeeOther {
		t.Fatalf("login = %d %s", login.Code, login.Body.String())
	}
	for _, cookie := range login.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie
		}
	}
	t.Fatalf("login set no session cookie")
	return nil
}

func TestRecentlyAddedReturnsOnlyItemsFoundInLastThirtyDays(t *testing.T) {
	addedStore, _, clock := openRecentTestAdded(t)
	now := *clock
	root := t.TempDir()
	store := catalog.NewStore(root, filepath.Join(t.TempDir(), "books.json"))
	store.SetAddedRecorder("books", addedStore)
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}

	*clock = now.Add(-31 * 24 * time.Hour)
	writeWebTestEPUB(t, filepath.Join(root, "Old Found.epub"), "Old Found")
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	*clock = now.Add(-29 * 24 * time.Hour)
	writeWebTestEPUB(t, filepath.Join(root, "Recent Found.epub"), "Recent Found")
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	*clock = now

	handler := newRecentTestHandler(t, addedStore, []Library{{ID: "books", Name: "Books", Kind: "books", Store: store}})
	items := getRecentTestAdded(t, handler)
	if len(items) != 1 {
		t.Fatalf("recently added = %#v, want only the item found 29 days ago", items)
	}
	if items[0].Title != "Recent Found" || items[0].LibraryID != "books" || items[0].Kind != "books" {
		t.Fatalf("entry = %#v", items[0])
	}
	if items[0].AddedAt != now.Add(-29*24*time.Hour).UnixMilli() {
		t.Fatalf("added_at = %d, want %d", items[0].AddedAt, now.Add(-29*24*time.Hour).UnixMilli())
	}
}

func TestRecentlyAddedFirstRunSeedsExistingLibraryFromFileDates(t *testing.T) {
	addedStore, _, clock := openRecentTestAdded(t)
	now := *clock
	oldFileDate := now.AddDate(0, 0, -40)
	root := t.TempDir()
	bookPath := filepath.Join(root, "Old.epub")
	writeWebTestEPUB(t, bookPath, "Old")
	if err := os.Chtimes(bookPath, oldFileDate, oldFileDate); err != nil {
		t.Fatal(err)
	}
	store := catalog.NewStore(root, filepath.Join(t.TempDir(), "books.json"))
	store.SetAddedRecorder("books", addedStore)
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	got, ok := addedStore.AddedAt("books", "Old.epub")
	if !ok || !got.Equal(oldFileDate) {
		t.Fatalf("seeded date = %v, %v; want file date %v (nothing may look new on first run)", got, ok, oldFileDate)
	}
	handler := newRecentTestHandler(t, addedStore, []Library{{ID: "books", Name: "Books", Kind: "books", Store: store}})
	if items := getRecentTestAdded(t, handler); len(items) != 0 {
		t.Fatalf("first run after update made old items look new: %#v", items)
	}
}

func TestRecentlyAddedAcceptsOldFileCopiedInToday(t *testing.T) {
	addedStore, _, clock := openRecentTestAdded(t)
	now := *clock
	oldFileDate := now.AddDate(0, 0, -40)
	root := t.TempDir()
	existing := filepath.Join(root, "Existing.epub")
	writeWebTestEPUB(t, existing, "Shared Title")
	if err := os.Chtimes(existing, oldFileDate, oldFileDate); err != nil {
		t.Fatal(err)
	}
	store := catalog.NewStore(root, filepath.Join(t.TempDir(), "books.json"))
	store.SetAddedRecorder("books", addedStore)
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(root, "Copied Today.epub")
	writeWebTestEPUB(t, copied, "Shared Title")
	if err := os.Chtimes(copied, oldFileDate, oldFileDate); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	handler := newRecentTestHandler(t, addedStore, []Library{{ID: "books", Name: "Books", Kind: "books", Store: store}})
	items := getRecentTestAdded(t, handler)
	if len(items) != 1 || items[0].Title != "Shared Title" {
		t.Fatalf("recently added = %#v, want the old file copied in today", items)
	}
	if items[0].AddedAt != now.UnixMilli() {
		t.Fatalf("added_at = %d, want %d", items[0].AddedAt, now.UnixMilli())
	}
}

func TestRecentlyAddedMetadataRewriteDoesNotBringOldBookBack(t *testing.T) {
	addedStore, _, clock := openRecentTestAdded(t)
	now := *clock
	oldFileDate := now.AddDate(0, 0, -40)
	root := t.TempDir()
	bookPath := filepath.Join(root, "Old.epub")
	writeWebTestEPUB(t, bookPath, "Original")
	if err := os.Chtimes(bookPath, oldFileDate, oldFileDate); err != nil {
		t.Fatal(err)
	}
	store := catalog.NewStore(root, filepath.Join(t.TempDir(), "books.json"))
	store.SetAddedRecorder("books", addedStore)
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	*clock = now.Add(2 * time.Hour)
	writeWebTestEPUB(t, bookPath, "Rewritten Metadata")
	if err := os.Chtimes(bookPath, *clock, *clock); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	if got, ok := addedStore.AddedAt("books", "Old.epub"); !ok || !got.Equal(oldFileDate) {
		t.Fatalf("added date after rewrite = %v, %v; want %v", got, ok, oldFileDate)
	}
	handler := newRecentTestHandler(t, addedStore, []Library{{ID: "books", Name: "Books", Kind: "books", Store: store}})
	if items := getRecentTestAdded(t, handler); len(items) != 0 {
		t.Fatalf("metadata rewrite brought an old book back: %#v", items)
	}
}

func TestRecentlyAddedRenameWithSameSizeAndDateKeepsDate(t *testing.T) {
	addedStore, _, clock := openRecentTestAdded(t)
	now := *clock
	oldFileDate := now.AddDate(0, 0, -40)
	root := t.TempDir()
	seed := filepath.Join(root, "Seed.epub")
	writeWebTestEPUB(t, seed, "Seed")
	if err := os.Chtimes(seed, oldFileDate, oldFileDate); err != nil {
		t.Fatal(err)
	}
	store := catalog.NewStore(root, filepath.Join(t.TempDir(), "books.json"))
	store.SetAddedRecorder("books", addedStore)
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}

	newPath := filepath.Join(root, "New.epub")
	writeWebTestEPUB(t, newPath, "New")
	if err := os.Chtimes(newPath, oldFileDate, oldFileDate); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	foundAt := now
	if got, ok := addedStore.AddedAt("books", "New.epub"); !ok || !got.Equal(foundAt) {
		t.Fatalf("new item date = %v, %v; want %v", got, ok, foundAt)
	}

	*clock = now.Add(2 * time.Hour)
	moved := filepath.Join(root, "Moved", "Renamed.epub")
	if err := os.MkdirAll(filepath.Dir(moved), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(newPath, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	if got, ok := addedStore.AddedAt("books", "Moved/Renamed.epub"); !ok || !got.Equal(foundAt) {
		t.Fatalf("renamed item date = %v, %v; want %v", got, ok, foundAt)
	}
	handler := newRecentTestHandler(t, addedStore, []Library{{ID: "books", Name: "Books", Kind: "books", Store: store}})
	items := getRecentTestAdded(t, handler)
	if len(items) != 1 || items[0].Title != "New" || items[0].AddedAt != foundAt.UnixMilli() {
		t.Fatalf("recently added after rename = %#v", items)
	}
}

func TestRecentlyAddedBrieflyUnavailableLibraryKeepsDates(t *testing.T) {
	addedStore, _, clock := openRecentTestAdded(t)
	now := *clock
	parent := t.TempDir()
	root := filepath.Join(parent, "audiobooks")
	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}
	store := audio.NewStore("audiobooks", root, filepath.Join(t.TempDir(), "audio.json"))
	store.SetAddedRecorder("audiobooks", addedStore)
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	*clock = now.Add(-29 * 24 * time.Hour)
	book := filepath.Join(root, "Book", "Chapter 1.mp3")
	if err := os.MkdirAll(filepath.Dir(book), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(book, []byte("chapter"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	foundAt := *clock

	offline := root + ".offline"
	if err := os.Rename(root, offline); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Scan(); err == nil {
		t.Fatal("scan of an unavailable library unexpectedly succeeded")
	}
	if err := os.Rename(offline, root); err != nil {
		t.Fatal(err)
	}
	*clock = now
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	if got, ok := addedStore.AddedAt("audiobooks", "Book/Chapter 1.mp3"); !ok || !got.Equal(foundAt) {
		t.Fatalf("date after outage = %v, %v; want %v", got, ok, foundAt)
	}
	handler := newRecentTestHandler(t, addedStore, []Library{{ID: "audiobooks", Name: "Audiobooks", Kind: "audiobooks", Audio: store}})
	items := getRecentTestAdded(t, handler)
	if len(items) != 1 || items[0].Title != "Book" || items[0].AddedAt != foundAt.UnixMilli() {
		t.Fatalf("recently added after outage = %#v", items)
	}
}

func TestRecentlyAddedGroupsTwelveEpisodesOfOneShow(t *testing.T) {
	addedStore, _, clock := openRecentTestAdded(t)
	now := *clock
	root := t.TempDir()
	store := video.NewStore("tv", root, filepath.Join(t.TempDir(), "tv.json"))
	store.SetAddedRecorder("tv", addedStore)
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	season := filepath.Join(root, "Signal", "Season 01")
	if err := os.MkdirAll(season, 0o750); err != nil {
		t.Fatal(err)
	}
	oldFileDate := now.AddDate(0, 0, -40)
	for episode := 1; episode <= 12; episode++ {
		name := filepath.Join(season, "Signal - S01E"+twoDigits(episode)+".mp4")
		if err := os.WriteFile(name, []byte("episode "+twoDigits(episode)), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(name, oldFileDate, oldFileDate); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	handler := newRecentTestHandler(t, addedStore, []Library{{ID: "tv", Name: "TV", Kind: "tv", Video: store}})
	items := getRecentTestAdded(t, handler)
	if len(items) != 1 {
		t.Fatalf("recently added = %#v, want one grouped show entry", items)
	}
	entry := items[0]
	if entry.Title != "Signal" || entry.Count != 12 || entry.Kind != "tv" || entry.EntryKind != "show" {
		t.Fatalf("show entry = %#v", entry)
	}
	if entry.ItemID == "" || entry.ArtworkURL == "" || entry.AddedAt != now.UnixMilli() {
		t.Fatalf("show entry metadata = %#v", entry)
	}
}

func twoDigits(value int) string {
	if value < 10 {
		return "0" + string(rune('0'+value))
	}
	return string(rune('0'+value/10)) + string(rune('0'+value%10))
}

func TestRecentlyAddedGroupsTracksOfOneAlbum(t *testing.T) {
	addedStore, _, clock := openRecentTestAdded(t)
	now := *clock
	root := t.TempDir()
	store := audio.NewStore("music", root, filepath.Join(t.TempDir(), "music.json"))
	store.SetAddedRecorder("music", addedStore)
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	album := filepath.Join(root, "Albums", "Nova - Night Drive")
	if err := os.MkdirAll(album, 0o750); err != nil {
		t.Fatal(err)
	}
	oldFileDate := now.AddDate(0, 0, -40)
	for track := 1; track <= 12; track++ {
		name := filepath.Join(album, "Nova - Night Drive - 01-"+twoDigits(track)+" Track "+twoDigits(track)+".mp3")
		if err := os.WriteFile(name, []byte("track "+twoDigits(track)), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(name, oldFileDate, oldFileDate); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	handler := newRecentTestHandler(t, addedStore, []Library{{ID: "music", Name: "Music", Kind: "music", Audio: store}})
	items := getRecentTestAdded(t, handler)
	if len(items) != 1 {
		t.Fatalf("recently added = %#v, want one grouped album entry", items)
	}
	entry := items[0]
	if entry.Title != "Night Drive" || entry.Subtitle != "Nova" || entry.Count != 12 || entry.EntryKind != "album" {
		t.Fatalf("album entry = %#v", entry)
	}
}

func writeRecentTestSeriesEPUB(t *testing.T, path, title, series, author string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entries := map[string]string{
		"mimetype":               "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0"?><container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OPS/package.opf"/></rootfiles></container>`,
		"OPS/package.opf":        `<?xml version="1.0" encoding="utf-8"?><package xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>` + title + `</dc:title><dc:creator file-as="` + author + `">` + author + `</dc:creator><dc:language>en</dc:language><meta property="belongs-to-collection" id="series">` + series + `</meta><meta refines="#series" property="collection-type">series</meta></metadata></package>`,
	}
	for _, name := range []string{"mimetype", "META-INF/container.xml", "OPS/package.opf"} {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(entries[name])); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRecentlyAddedGroupsBooksOfOneSeries(t *testing.T) {
	addedStore, _, clock := openRecentTestAdded(t)
	now := *clock
	root := t.TempDir()
	store := catalog.NewStore(root, filepath.Join(t.TempDir(), "books.json"))
	store.SetAddedRecorder("books", addedStore)
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	oldFileDate := now.AddDate(0, 0, -40)
	for volume := 1; volume <= 3; volume++ {
		path := filepath.Join(root, "Chronicle "+twoDigits(volume)+".epub")
		writeRecentTestSeriesEPUB(t, path, "Chronicle "+twoDigits(volume), "The Long Chronicle", "Ada Writer")
		if err := os.Chtimes(path, oldFileDate, oldFileDate); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	handler := newRecentTestHandler(t, addedStore, []Library{{ID: "books", Name: "Books", Kind: "books", Store: store}})
	items := getRecentTestAdded(t, handler)
	if len(items) != 1 {
		t.Fatalf("recently added = %#v, want one grouped series entry", items)
	}
	entry := items[0]
	if entry.Title != "The Long Chronicle" || entry.Subtitle != "Ada Writer" || entry.Count != 3 || entry.EntryKind != "series" {
		t.Fatalf("series entry = %#v", entry)
	}
}

func TestRecentlyAddedOnlyListsLibrariesTheAccountCanOpen(t *testing.T) {
	addedStore, _, clock := openRecentTestAdded(t)
	now := *clock
	root := t.TempDir()
	store := catalog.NewStore(root, filepath.Join(t.TempDir(), "books.json"))
	store.SetAddedRecorder("books", addedStore)
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	writeWebTestEPUB(t, filepath.Join(root, "Visible.epub"), "Visible Book")
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	// A stale entry for a library this server does not expose must never leak to the account.
	if err := addedStore.Observe("hidden", []added.Observation{{Path: "Secret.epub", Size: 10, Modified: now}}); err != nil {
		t.Fatal(err)
	}
	accountsPath := filepath.Join(t.TempDir(), "accounts.json")
	handler, err := NewMulti(MultiConfig{
		Username:      "owner",
		Password:      "owner password",
		AccountsState: accountsPath,
		Added:         addedStore,
	}, []Library{{ID: "books", Name: "Books", Kind: "books", Store: store}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closer, ok := handler.(interface{ Close() }); ok {
			closer.Close()
		}
	})
	cookie := recentTestLogin(t, handler, "owner", "owner password")
	items := getRecentTestAdded(t, handler, cookie)
	if len(items) != 1 || items[0].LibraryID != "books" || items[0].Title != "Visible Book" {
		t.Fatalf("authenticated account saw = %#v, want only the library it can open", items)
	}
}

func TestRecentlyAddedExcludesJellyfinLibraries(t *testing.T) {
	addedStore, _, _ := openRecentTestAdded(t)
	root := t.TempDir()
	libraryID := "jellyfin-srv:connection:view"
	store := video.NewStore(libraryID, root, filepath.Join(t.TempDir(), "jellyfin.json"))
	store.SetAddedRecorder(libraryID, addedStore)
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Jellyfin Movie.mp4"), []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	m := &multiServer{
		added: addedStore,
		libraries: []Library{{
			ID: libraryID, Name: "Jellyfin Movies", Kind: "movies", Video: store,
		}},
	}
	response := httptest.NewRecorder()
	m.apiRecentlyAdded(response, httptest.NewRequest(http.MethodGet, "/api/recently-added", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("GET /api/recently-added = %d %s", response.Code, response.Body.String())
	}
	var items []recentAddedTestView
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("Jellyfin library items were included: %#v", items)
	}
}

func TestRecentlyAddedStateFileNotRewrittenWhenScanFindsNothingNew(t *testing.T) {
	addedStore, statePath, _ := openRecentTestAdded(t)
	root := t.TempDir()
	store := catalog.NewStore(root, filepath.Join(t.TempDir(), "books.json"))
	store.SetAddedRecorder("books", addedStore)
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(statePath); !os.IsNotExist(err) {
		t.Fatalf("empty scan wrote state file: %v", err)
	}
	writeWebTestEPUB(t, filepath.Join(root, "One.epub"), "One")
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(statePath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("unchanged scan rewrote added state: %v -> %v", before.ModTime(), after.ModTime())
	}
}

func TestRecentlyAddedStateSurvivesCacheRebuildAndRestart(t *testing.T) {
	addedStore, statePath, clock := openRecentTestAdded(t)
	now := *clock
	oldFileDate := now.AddDate(0, 0, -40)
	root := t.TempDir()
	cache := filepath.Join(t.TempDir(), "books.json")
	oldPath := filepath.Join(root, "Old.epub")
	writeWebTestEPUB(t, oldPath, "Old")
	if err := os.Chtimes(oldPath, oldFileDate, oldFileDate); err != nil {
		t.Fatal(err)
	}
	first := catalog.NewStore(root, cache)
	first.SetAddedRecorder("books", addedStore)
	if _, err := first.Scan(); err != nil {
		t.Fatal(err)
	}
	newPath := filepath.Join(root, "New.epub")
	writeWebTestEPUB(t, newPath, "New")
	if err := os.Chtimes(newPath, oldFileDate, oldFileDate); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Scan(); err != nil {
		t.Fatal(err)
	}

	reloaded, err := added.Open(statePath)
	if err != nil {
		t.Fatal(err)
	}
	later := now.Add(3 * time.Hour)
	reloaded.SetClock(func() time.Time { return later })
	if err := os.Remove(cache); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	second := catalog.NewStore(root, cache)
	second.SetAddedRecorder("books", reloaded)
	if _, err := second.Scan(); err != nil {
		t.Fatal(err)
	}
	if got, ok := reloaded.AddedAt("books", "Old.epub"); !ok || !got.Equal(oldFileDate) {
		t.Fatalf("old date after rebuild = %v, %v; want %v", got, ok, oldFileDate)
	}
	if got, ok := reloaded.AddedAt("books", "New.epub"); !ok || !got.Equal(now) {
		t.Fatalf("new date after rebuild/restart = %v, %v; want %v", got, ok, now)
	}
	handler := newRecentTestHandler(t, reloaded, []Library{{ID: "books", Name: "Books", Kind: "books", Store: second}})
	items := getRecentTestAdded(t, handler)
	if len(items) != 1 || items[0].Title != "New" || items[0].AddedAt != now.UnixMilli() {
		t.Fatalf("recently added after rebuild/restart = %#v", items)
	}
}

func TestRecentlyAddedIncludesStoredPodcastEpisodesGroupedByShow(t *testing.T) {
	addedStore, _, clock := openRecentTestAdded(t)
	now := *clock
	root := t.TempDir()
	audioStore := audio.NewStore("podcasts", root, filepath.Join(t.TempDir(), "podcasts-audio.json"))
	state := filepath.Join(t.TempDir(), "podcasts.json")
	published := now.Add(-2 * time.Hour).Format(time.RFC3339)
	stateBody := `{"version":1,"feeds":[{"id":"feed1","url":"https://example.com/feed.xml","title":"Night Signals","artwork_url":"https://example.com/art.jpg","updated":"` + now.Format(time.RFC3339) + `","episodes":[` +
		`{"id":"ep1","feed_id":"feed1","feed_title":"Night Signals","title":"Episode One","media_url":"https://example.com/one.mp3","published":"` + published + `"},` +
		`{"id":"ep2","feed_id":"feed1","feed_title":"Night Signals","title":"Episode Two","media_url":"https://example.com/two.mp3","published":"` + published + `"}` +
		`]}]}`
	if err := os.WriteFile(state, []byte(stateBody), 0o600); err != nil {
		t.Fatal(err)
	}
	handler, err := NewMulti(MultiConfig{
		AllowOpen:        true,
		Added:            addedStore,
		PodcastState:     state,
		PodcastDownloads: filepath.Join(t.TempDir(), "podcast-downloads"),
	}, []Library{{ID: "podcasts", Name: "Podcasts", Kind: "podcasts", Audio: audioStore}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closer, ok := handler.(interface{ Close() }); ok {
			closer.Close()
		}
	})
	items := getRecentTestAdded(t, handler)
	if len(items) != 1 {
		t.Fatalf("recently added = %#v, want one grouped podcast show", items)
	}
	entry := items[0]
	if entry.Title != "Night Signals" || entry.Count != 2 || entry.Kind != "podcasts" || entry.EntryKind != "podcast" {
		t.Fatalf("podcast entry = %#v", entry)
	}
	if !strings.HasPrefix(entry.ArtworkURL, "/api/podcast-artwork/") {
		t.Fatalf("podcast artwork = %q", entry.ArtworkURL)
	}
}

func TestRecentlyAddedResponseIsCappedAtTwenty(t *testing.T) {
	addedStore, _, clock := openRecentTestAdded(t)
	now := *clock
	root := t.TempDir()
	store := catalog.NewStore(root, filepath.Join(t.TempDir(), "books.json"))
	store.SetAddedRecorder("books", addedStore)
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	for index := 1; index <= 25; index++ {
		*clock = now.Add(time.Duration(index) * time.Second)
		writeWebTestEPUB(t, filepath.Join(root, "Book "+twoDigits(index)+".epub"), "Book "+twoDigits(index))
		if _, err := store.Scan(); err != nil {
			t.Fatal(err)
		}
	}
	handler := newRecentTestHandler(t, addedStore, []Library{{ID: "books", Name: "Books", Kind: "books", Store: store}})
	items := getRecentTestAdded(t, handler)
	if len(items) != 20 {
		t.Fatalf("recently added returned %d entries, want limit 20", len(items))
	}
	if items[0].Title != "Book 25" || items[19].Title != "Book 06" {
		t.Fatalf("order not newest first: first=%q last=%q", items[0].Title, items[19].Title)
	}
	if items[0].AddedAt != now.Add(25*time.Second).UnixMilli() {
		t.Fatalf("newest added_at = %d, want %d", items[0].AddedAt, now.Add(25*time.Second).UnixMilli())
	}
}
