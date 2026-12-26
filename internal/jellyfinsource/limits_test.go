package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestJellyfinCatalogueConcurrencyCapPerConnection(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	var mu sync.Mutex
	inFlight, maxInFlight := 0, 0
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if headerValue(r.Header.Get("X-Emby-Authorization"), "Token") != "token-one" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		inFlight++
		if inFlight > maxInFlight {
			maxInFlight = inFlight
		}
		mu.Unlock()
		<-release
		mu.Lock()
		inFlight--
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"Items": []any{}, "TotalRecordCount": 0})
	}))
	defer server.Close()

	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	connection := testConnection("0123456789abcdef0123", server.URL, "jf-user-1", "token-one")
	connection.Views = []View{{ID: "view-movies", Name: "Movies", CollectionType: "movies"}}
	connection.ViewsUpdatedAt = time.Now().UTC()
	if _, err := store.Upsert("acct", connection, time.Now()); err != nil {
		t.Fatal(err)
	}
	service := NewService(store)
	libraryID := LibraryID(connection.ID, "view-movies")

	const workers = 20
	var started sync.WaitGroup
	var finished sync.WaitGroup
	errs := make(chan error, workers)
	for index := 0; index < workers; index++ {
		started.Add(1)
		finished.Add(1)
		go func() {
			defer finished.Done()
			started.Done()
			_, callErr := service.Movies(context.Background(), "acct", libraryID, "", "", 10, 0)
			errs <- callErr
		}()
	}
	started.Wait()
	waitFor(t, 2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return inFlight == maximumCatalogueConcurrency
	})
	// Give any excess worker a chance to (wrongly) open another upstream call.
	time.Sleep(40 * time.Millisecond)
	mu.Lock()
	if inFlight != maximumCatalogueConcurrency || maxInFlight != maximumCatalogueConcurrency {
		mu.Unlock()
		t.Fatalf("catalogue concurrency = %d (max %d), want %d", inFlight, maxInFlight, maximumCatalogueConcurrency)
	}
	mu.Unlock()
	close(release)
	finished.Wait()
	close(errs)
	for callErr := range errs {
		if callErr != nil {
			t.Fatalf("Movies error: %v", callErr)
		}
	}
	mu.Lock()
	peak := maxInFlight
	mu.Unlock()
	if peak > maximumCatalogueConcurrency {
		t.Fatalf("peak catalogue concurrency = %d, cap %d", peak, maximumCatalogueConcurrency)
	}
}

func TestJellyfinArtworkConcurrencyCapPerConnection(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	var mu sync.Mutex
	inFlight, maxInFlight := 0, 0
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if headerValue(r.Header.Get("X-Emby-Authorization"), "Token") != "token-one" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		inFlight++
		if inFlight > maxInFlight {
			maxInFlight = inFlight
		}
		mu.Unlock()
		<-release
		mu.Lock()
		inFlight--
		mu.Unlock()
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("image"))
	}))
	defer server.Close()

	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	connection := testConnection("0123456789abcdef0123", server.URL, "jf-user-1", "token-one")
	connection.Views = []View{{ID: "view-movies", Name: "Movies", CollectionType: "movies"}}
	connection.ViewsUpdatedAt = time.Now().UTC()
	if _, err := store.Upsert("acct", connection, time.Now()); err != nil {
		t.Fatal(err)
	}
	service := NewService(store)
	libraryID := LibraryID(connection.ID, "view-movies")

	const workers = 20
	var finished sync.WaitGroup
	errs := make(chan error, workers)
	for index := 0; index < workers; index++ {
		finished.Add(1)
		go func() {
			defer finished.Done()
			_, callErr := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
			errs <- callErr
		}()
	}
	waitFor(t, 2*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return inFlight == maximumArtworkConcurrency
	})
	time.Sleep(40 * time.Millisecond)
	mu.Lock()
	if inFlight != maximumArtworkConcurrency || maxInFlight != maximumArtworkConcurrency {
		mu.Unlock()
		t.Fatalf("artwork concurrency = %d (max %d), want %d", inFlight, maxInFlight, maximumArtworkConcurrency)
	}
	mu.Unlock()
	close(release)
	finished.Wait()
	close(errs)
	for callErr := range errs {
		if callErr != nil {
			t.Fatalf("Artwork error: %v", callErr)
		}
	}
	mu.Lock()
	peak := maxInFlight
	mu.Unlock()
	if peak > maximumArtworkConcurrency {
		t.Fatalf("peak artwork concurrency = %d, cap %d", peak, maximumArtworkConcurrency)
	}
}

func TestJellyfinDirectStreamCapPerConnection(t *testing.T) {
	fake := newPlaybackFake(t)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
	var opened []*ProxiedResponse
	for index := 0; index < maximumDirectStreamsPerConnection; index++ {
		response, err := service.OpenDirectStream(context.Background(), "acct", libraryID, "movie-1", "", http.MethodHead, "", "")
		if err != nil {
			t.Fatalf("direct stream %d: %v", index, err)
		}
		opened = append(opened, response)
	}
	if _, err := service.OpenDirectStream(context.Background(), "acct", libraryID, "movie-1", "", http.MethodHead, "", ""); !errors.Is(err, ErrTooManyStreams) {
		t.Fatalf("fifth direct stream error = %v, want ErrTooManyStreams", err)
	}
	opened[0].Close()
	opened[0].Close()
	extra, err := service.OpenDirectStream(context.Background(), "acct", libraryID, "movie-1", "", http.MethodHead, "", "")
	if err != nil {
		t.Fatalf("direct stream after close: %v", err)
	}
	opened = append(opened, extra)
	for _, response := range opened[1:] {
		response.Close()
	}
}

func TestJellyfinRewrittenPlaylistSizeIsBounded(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.playlistBody = func(path string, query url.Values) (int, []byte) {
		var builder strings.Builder
		builder.WriteString("#EXTM3U\n")
		// The input stays well under 512 KiB, while every rewritten opaque
		// route is much longer than the short upstream line.
		for index := 0; index < 6000; index++ {
			builder.WriteString("s.ts\n")
		}
		return http.StatusOK, []byte(builder.String())
	}
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
	if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-1", 1, "high", "", false); !errors.Is(err, ErrBadResponse) {
		t.Fatalf("rewritten playlist size error = %v, want ErrBadResponse", err)
	}
}
