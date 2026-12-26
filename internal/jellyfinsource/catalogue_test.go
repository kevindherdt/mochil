package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type recordedRequest struct {
	Method string
	Path   string
	Query  url.Values
	Header http.Header
}

type catalogueFake struct {
	mu     sync.Mutex
	server *httptest.Server
	userID string
	token  string

	views       []any
	viewsStatus int
	viewsHits   int

	itemHandler     func(query url.Values) (int, any)
	detailHandler   func(itemID string, query url.Values) (int, any)
	seasonsHandler  func(query url.Values) (int, any)
	episodesHandler func(seriesID string, query url.Values) (int, any)
	seasonsHits     int
	favoriteMovies  int
	favoriteShows   int
	favoriteStatus  int
	// favoriteChange runs under the fake lock after a successful favorite
	// write so tests can update the probed favorite counts.
	favoriteChange func(method, itemID string)

	artworkStatus         int
	artworkContentType    string
	artworkBody           []byte
	artworkLocation       string
	artworkBeforeRedirect func()
	artworkRequests       []recordedRequest

	requests  []recordedRequest
	onRequest chan struct{}
}

func newCatalogueFake(t *testing.T) *catalogueFake {
	t.Helper()
	fake := &catalogueFake{
		userID:    "jf-user-1",
		token:     "jellyfin-secret-token",
		views:     []any{},
		onRequest: make(chan struct{}, 32),
	}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		record := recordedRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone()}
		fake.requests = append(fake.requests, record)
		select {
		case fake.onRequest <- struct{}{}:
		default:
		}
		if r.URL.Path == "/Users/AuthenticateByName" && r.Method == http.MethodPost {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"AccessToken": fake.token,
				"User":        map[string]string{"Id": fake.userID, "Name": "Alice"},
			})
			return
		}
		if r.URL.Path == "/Users/Me" {
			if headerValue(r.Header.Get("X-Emby-Authorization"), "Token") != fake.token {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"Id": fake.userID, "Name": "Alice"})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/cdn/") {
			// Simulates a public CDN path reached by a relative artwork redirect.
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("cdn-relative-image"))
			return
		}
		if headerValue(r.Header.Get("X-Emby-Authorization"), "Token") != fake.token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/Sessions/Logout" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/Users/"+fake.userID+"/FavoriteItems/") {
			if r.Method != http.MethodPost && r.Method != http.MethodDelete {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			if fake.favoriteStatus != 0 {
				w.WriteHeader(fake.favoriteStatus)
				return
			}
			if fake.favoriteChange != nil {
				fake.favoriteChange(r.Method, strings.TrimPrefix(r.URL.Path, "/Users/"+fake.userID+"/FavoriteItems/"))
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
			return
		}
		if r.URL.Path == "/Users/"+fake.userID+"/Views" {
			fake.viewsHits++
			if fake.viewsStatus != 0 {
				w.WriteHeader(fake.viewsStatus)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Items": fake.views})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/Users/"+fake.userID+"/Items/") {
			itemID := strings.TrimPrefix(r.URL.Path, "/Users/"+fake.userID+"/Items/")
			status, body := http.StatusNotFound, any(nil)
			if fake.detailHandler != nil {
				status, body = fake.detailHandler(itemID, r.URL.Query())
			}
			if status != http.StatusOK {
				w.WriteHeader(status)
				return
			}
			_ = json.NewEncoder(w).Encode(body)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/Users/"+fake.userID+"/Items") {
			query := r.URL.Query()
			// The views refresh probes favorite counts with Limit=1 and no
			// Fields; item pages always request Fields.
			if strings.Contains(query.Get("Filters"), "IsFavorite") && query.Get("Fields") == "" {
				total := fake.favoriteMovies
				if query.Get("IncludeItemTypes") == "Series" {
					total = fake.favoriteShows
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"Items": []any{}, "TotalRecordCount": total})
				return
			}
			if query.Get("IncludeItemTypes") == "Season" {
				fake.seasonsHits++
				status, body := 200, any(map[string]any{"Items": []any{}})
				if fake.seasonsHandler != nil {
					status, body = fake.seasonsHandler(query)
				}
				if status != 200 {
					w.WriteHeader(status)
					return
				}
				_ = json.NewEncoder(w).Encode(body)
				return
			}
			status, body := 200, any(map[string]any{"Items": []any{}, "TotalRecordCount": 0})
			if fake.itemHandler != nil {
				status, body = fake.itemHandler(query)
			}
			if status != 200 {
				w.WriteHeader(status)
				return
			}
			_ = json.NewEncoder(w).Encode(body)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/Shows/") && strings.HasSuffix(r.URL.Path, "/Episodes") {
			seriesID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/Shows/"), "/Episodes")
			status, body := 200, any(map[string]any{"Items": []any{}, "TotalRecordCount": 0})
			if fake.episodesHandler != nil {
				status, body = fake.episodesHandler(seriesID, r.URL.Query())
			}
			if status != 200 {
				w.WriteHeader(status)
				return
			}
			_ = json.NewEncoder(w).Encode(body)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/Items/") && strings.Contains(r.URL.Path, "/Images/") {
			fake.artworkRequests = append(fake.artworkRequests, record)
			if fake.artworkLocation != "" {
				if fake.artworkBeforeRedirect != nil {
					fake.artworkBeforeRedirect()
				}
				w.Header().Set("Location", fake.artworkLocation)
				http.SetCookie(w, &http.Cookie{Name: "jellyfin-session", Value: "upstream-cookie", Path: "/"})
				status := fake.artworkStatus
				if status == 0 {
					status = http.StatusFound
				}
				w.WriteHeader(status)
				return
			}
			if fake.artworkStatus != 0 {
				w.WriteHeader(fake.artworkStatus)
				return
			}
			contentType := fake.artworkContentType
			if contentType == "" {
				contentType = "image/jpeg"
			}
			body := fake.artworkBody
			if body == nil {
				body = []byte("fake-image-bytes")
			}
			w.Header().Set("Content-Type", contentType)
			_, _ = w.Write(body)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func seedCatalogueService(t *testing.T, fake *catalogueFake, views []View, updatedAt time.Time) (*Service, *Store, string) {
	t.Helper()
	directory := t.TempDir()
	store, err := Open(filepath.Join(directory, "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	connection := Connection{
		ID:               "0123456789abcdef0123",
		Name:             "Home",
		ServerURL:        fake.server.URL,
		JellyfinUserID:   fake.userID,
		JellyfinUserName: "Alice",
		DeviceID:         "0123456789abcdef0123456789abcdef",
		AccessToken:      fake.token,
		CreatedAt:        time.Unix(100, 0).UTC(),
		LastVerifiedAt:   time.Unix(100, 0).UTC(),
		Views:            views,
		ViewsUpdatedAt:   updatedAt,
	}
	if _, err := store.Upsert("acct", connection, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	return NewService(store), store, connection.ID
}

func waitFor(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}

func TestLibrariesCarryConnectionNameWithBlankFallback(t *testing.T) {
	fake := newCatalogueFake(t)
	views := []View{{ID: "view-movies", Name: "Movies", CollectionType: "movies", Count: 2}}
	service, _, _ := seedCatalogueService(t, fake, views, time.Now())
	libraries := service.Libraries("acct")
	if len(libraries) != 1 || libraries[0].ConnectionName != "Home" {
		t.Fatalf("named connection libraries = %#v, want ConnectionName %q", libraries, "Home")
	}
	resolved, ok := service.ResolveLibrary("acct", libraries[0].ID)
	if !ok || resolved.ConnectionName != "Home" {
		t.Fatalf("resolved library = %#v ok=%v, want ConnectionName %q", resolved, ok, "Home")
	}

	// A connection record created without a name still labels its group.
	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	unnamed := Connection{
		ID:               "abcdef0123456789abcd",
		ServerURL:        fake.server.URL,
		JellyfinUserID:   fake.userID,
		JellyfinUserName: "Alice",
		DeviceID:         "fedcba9876543210fedcba9876543210",
		AccessToken:      fake.token,
		Views:            views,
		ViewsUpdatedAt:   time.Now(),
	}
	if _, err := store.Upsert("acct", unnamed, time.Now()); err != nil {
		t.Fatal(err)
	}
	fallbackService := NewService(store)
	fallback := fallbackService.Libraries("acct")
	if len(fallback) != 1 || fallback[0].ConnectionName != "Jellyfin" {
		t.Fatalf("blank connection libraries = %#v, want ConnectionName %q", fallback, "Jellyfin")
	}
	resolvedFallback, ok := fallbackService.ResolveLibrary("acct", fallback[0].ID)
	if !ok || resolvedFallback.ConnectionName != "Jellyfin" {
		t.Fatalf("resolved blank library = %#v ok=%v, want ConnectionName %q", resolvedFallback, ok, "Jellyfin")
	}
}

func TestLibrariesCarryInferredKindOnlyForUntypedViews(t *testing.T) {
	fake := newCatalogueFake(t)
	views := []View{
		{ID: "view-torbox", Name: "TorBox", CollectionType: "", InferredKind: "tv", Count: 105},
		{ID: "view-typed", Name: "TV", CollectionType: "tvshows", Count: 4},
	}
	service, _, _ := seedCatalogueService(t, fake, views, time.Now())
	libraries := service.Libraries("acct")
	if len(libraries) != 2 {
		t.Fatalf("libraries = %#v, want 2 entries", libraries)
	}
	if libraries[0].Kind != "tv" || !libraries[0].Inferred {
		t.Fatalf("inferred library = %#v, want kind tv and Inferred true", libraries[0])
	}
	if libraries[1].Kind != "tv" || libraries[1].Inferred {
		t.Fatalf("typed library = %#v, want kind tv and Inferred false", libraries[1])
	}
	resolvedInferred, ok := service.ResolveLibrary("acct", libraries[0].ID)
	if !ok || !resolvedInferred.Inferred || resolvedInferred.Kind != "tv" {
		t.Fatalf("resolved inferred library = %#v ok=%v", resolvedInferred, ok)
	}
	resolvedTyped, ok := service.ResolveLibrary("acct", libraries[1].ID)
	if !ok || resolvedTyped.Inferred || resolvedTyped.Kind != "tv" {
		t.Fatalf("resolved typed library = %#v ok=%v", resolvedTyped, ok)
	}
}

func TestViewsFilterCountsAndNamespacedLibraries(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 3},
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 4},
		map[string]any{"Id": "view-music", "Name": "Music", "CollectionType": "music"},
		map[string]any{"Id": "view-box", "Name": "Collections", "CollectionType": "boxsets", "ChildCount": 9},
		map[string]any{"Id": "view-probe", "Name": "Probed", "CollectionType": "movies"},
	}
	fake.itemHandler = func(query url.Values) (int, any) {
		if query.Get("ParentId") == "view-probe" {
			if query.Get("Limit") != "1" || query.Get("IncludeItemTypes") != "Movie" {
				t.Errorf("count probe query = %v", query)
			}
			return 200, map[string]any{"Items": []any{}, "TotalRecordCount": 7}
		}
		t.Errorf("unexpected items query %v", query)
		return 200, map[string]any{"Items": []any{}, "TotalRecordCount": 0}
	}
	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(store)
	summary, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "password")
	if err != nil {
		t.Fatalf("AddPassword: %v", err)
	}
	if summary.UnsupportedViewCount != 2 {
		t.Fatalf("unsupported count = %d, want 2", summary.UnsupportedViewCount)
	}
	record, _ := store.Get("acct", summary.ID)
	if len(record.Views) != 5 || record.Views[0].Count != 3 || record.Views[1].Count != 4 || record.Views[4].Count != 7 || record.ViewsUpdatedAt.IsZero() {
		t.Fatalf("stored views = %#v", record.Views)
	}
	probes := 0
	for _, request := range fake.requests {
		if strings.Contains(request.Path, "/Items") && request.Query.Get("IncludeItemTypes") != "" && request.Query.Get("IncludeItemTypes") != "Season" && !strings.Contains(request.Query.Get("Filters"), "IsFavorite") {
			probes++
			if request.Query.Get("ParentId") != "view-probe" || request.Query.Get("Limit") != "1" {
				t.Fatalf("unexpected probe request %+v", request)
			}
		}
	}
	if probes != 1 {
		t.Fatalf("count probes = %d, want 1", probes)
	}
	libraries := service.Libraries("acct")
	if len(libraries) != 3 {
		t.Fatalf("libraries = %#v", libraries)
	}
	wantIDs := []string{
		"jellyfin-srv:" + summary.ID + ":view-movies",
		"jellyfin-srv:" + summary.ID + ":view-tv",
		"jellyfin-srv:" + summary.ID + ":view-probe",
	}
	wantKinds := []string{"movies", "tv", "movies"}
	wantCounts := []int{3, 4, 7}
	for index, library := range libraries {
		if library.ID != wantIDs[index] || library.Kind != wantKinds[index] || library.Count != wantCounts[index] {
			t.Fatalf("library %d = %#v", index, library)
		}
		if strings.HasPrefix(library.ID, "jellyfin:") {
			t.Fatalf("library id used reserved Android prefix: %q", library.ID)
		}
	}
	if _, ok := service.ResolveLibrary("other", wantIDs[0]); ok {
		t.Fatal("another account resolved this library")
	}
	if _, ok := service.ResolveLibrary("acct", "jellyfin-srv:"+summary.ID+":view-music"); ok {
		t.Fatal("unsupported view resolved")
	}
	if _, ok := service.ResolveLibrary("acct", "jellyfin:"+summary.ID+":view-movies"); ok {
		t.Fatal("legacy jellyfin: prefix resolved as a server source")
	}
	if library, ok := service.ResolveLibrary("acct", wantIDs[1]); !ok || library.Kind != "tv" || library.Name != "TV" {
		t.Fatalf("resolve tv = %#v, %v", library, ok)
	}
}

func TestViewsStaleRefreshAndFailureKeepCache(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 3},
	}
	old := time.Now().Add(-10 * time.Minute)
	cached := []View{{ID: "view-movies", Name: "Movies", CollectionType: "movies", Count: 1}}
	service, store, connectionID := seedCatalogueService(t, fake, cached, old)
	libraries := service.Libraries("acct")
	if len(libraries) != 1 || libraries[0].Count != 1 {
		t.Fatalf("cached libraries = %#v", libraries)
	}
	waitFor(t, 2*time.Second, func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return fake.viewsHits == 1
	})
	waitFor(t, 2*time.Second, func() bool {
		record, _ := store.Get("acct", connectionID)
		return len(record.Views) == 1 && record.Views[0].Count == 3
	})
	before := fake.viewsHitsLocked()
	if refreshed := service.Libraries("acct"); len(refreshed) != 1 || refreshed[0].Count != 3 {
		t.Fatalf("refreshed libraries = %#v", refreshed)
	}
	if hits := fake.viewsHitsLocked(); hits != before {
		t.Fatalf("fresh cache triggered refresh: %d -> %d", before, hits)
	}

	fake2 := newCatalogueFake(t)
	fake2.viewsStatus = http.StatusInternalServerError
	failingService, failingStore, failingID := seedCatalogueService(t, fake2, cached, old)
	if libraries := failingService.Libraries("acct"); len(libraries) != 1 || libraries[0].Count != 1 {
		t.Fatalf("failure served %#v", libraries)
	}
	waitFor(t, 2*time.Second, func() bool {
		record, _ := failingStore.Get("acct", failingID)
		return failingService.List("acct")[0].Status == StatusUnreachable && len(record.Views) == 1
	})
	if failingService.List("acct")[0].UnsupportedViewCount != 0 {
		t.Fatalf("summary changed cached views: %#v", failingService.List("acct"))
	}
	// The first failed attempt is throttled, so another library request does
	// not start a retry storm synchronously.
	hitsAfterFailure := fake2.viewsHitsLocked()
	_ = failingService.Libraries("acct")
	if fake2.viewsHitsLocked() != hitsAfterFailure {
		t.Fatal("stale failure retried before the retry delay")
	}
}

func (f *catalogueFake) viewsHitsLocked() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.viewsHits
}

func itemJSON(id, name string, extra map[string]any) map[string]any {
	item := map[string]any{
		"Id":             id,
		"Name":           name,
		"Etag":           "etag-" + id,
		"Overview":       name + " overview",
		"ProductionYear": 2024,
		"RunTimeTicks":   int64(7200 * 10_000_000),
		"MediaSources": []any{
			map[string]any{
				"Id":        "source-" + id,
				"Container": "mp4",
				"MediaStreams": []any{
					map[string]any{"Index": 0, "Type": "Video", "Codec": "h264", "Width": 1920, "Height": 1080},
					map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "Channels": 2, "Language": "eng", "DisplayTitle": "English 2.0", "IsDefault": true},
					map[string]any{"Index": 2, "Type": "Subtitle", "Codec": "srt", "Language": "eng", "Title": "English", "IsDefault": true, "IsForced": true, "IsTextSubtitleStream": true},
					map[string]any{"Index": 3, "Type": "Subtitle", "Codec": "pgssub", "Language": "eng", "IsTextSubtitleStream": false},
				},
			},
		},
		"ImageTags":         map[string]any{"Primary": "primary-" + id},
		"BackdropImageTags": []any{"backdrop-" + id},
		"UserData": map[string]any{
			"PlaybackPositionTicks": int64(120 * 10_000_000),
			"Played":                false,
		},
	}
	for key, value := range extra {
		item[key] = value
	}
	return item
}

func TestCatalogueSubtitleTracksWithoutTextFlagDecideByCodec(t *testing.T) {
	falseValue := false
	trueValue := true
	source := mediaSourceDTO{
		MediaStreams: []mediaStreamDTO{
			{Index: 2, Type: "Subtitle", Codec: "pgssub", Language: "eng"},
			{Index: 3, Type: "Subtitle", Codec: "subrip", Language: "eng"},
			{Index: 4, Type: "Subtitle", Codec: "srt", Language: "spa"},
			{Index: 5, Type: "Subtitle", Codec: "vobsub", Language: "eng"},
			{Index: 6, Type: "Subtitle", Codec: "ass", Language: "jpn", IsTextSubtitleStream: &trueValue},
			{Index: 7, Type: "Subtitle", Codec: "pgssub", Language: "eng", IsTextSubtitleStream: &falseValue},
		},
	}
	_, _, subtitles := mediaStreamsFor(source)
	want := []int{3, 4, 6}
	if len(subtitles) != len(want) {
		t.Fatalf("subtitles = %#v, want indexes %v", subtitles, want)
	}
	for position, index := range want {
		if subtitles[position].Index != index || !subtitles[position].Text {
			t.Fatalf("subtitle[%d] = %#v, want index %d text", position, subtitles[position], index)
		}
	}
}

func TestCatalogueMoviesShowsEpisodesQueriesMappingAndCache(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	views := []View{
		{ID: "view-movies", Name: "Movies", CollectionType: "movies", Count: 250},
		{ID: "view-tv", Name: "Shows", CollectionType: "tvshows", Count: 2},
	}
	service, _, _ := seedCatalogueService(t, fake, views, time.Now())
	clock := time.Unix(1000, 0)
	service.now = func() time.Time { return clock }

	moviesLibrary := LibraryID("0123456789abcdef0123", "view-movies")
	tvLibrary := LibraryID("0123456789abcdef0123", "view-tv")

	fake.itemHandler = func(query url.Values) (int, any) {
		switch query.Get("IncludeItemTypes") {
		case "Movie":
			return 200, map[string]any{
				"Items": []any{
					itemJSON("movie-1", "Dune", map[string]any{
						"ParentId": "view-movies",
					}),
				},
				"TotalRecordCount": 250,
			}
		case "Series":
			return 200, map[string]any{
				"Items": []any{
					itemJSON("series-1", "Foundation", map[string]any{
						"RecursiveItemCount":         8,
						"ChildCount":                 99,
						"RecursiveUnplayedItemCount": 3,
						"ImageTags":                  map[string]any{"Primary": "series-primary"},
						"BackdropImageTags":          []any{"series-backdrop"},
						"UserData":                   nil,
						"MediaSources":               []any{},
						"RunTimeTicks":               int64(0),
					}),
				},
				"TotalRecordCount": 2,
			}
		}
		return 200, map[string]any{"Items": []any{}, "TotalRecordCount": 0}
	}
	fake.seasonsHandler = func(query url.Values) (int, any) {
		return 200, map[string]any{
			"Items": []any{
				map[string]any{"Id": "season-2", "SeriesId": "series-1", "IndexNumber": 2, "RecursiveItemCount": 4, "ImageTags": map[string]any{"Primary": "s2"}},
				map[string]any{"Id": "season-1", "SeriesId": "series-1", "IndexNumber": 1, "RecursiveItemCount": 4, "ImageTags": map[string]any{"Primary": "s1"}},
				map[string]any{"Id": "season-other", "SeriesId": "series-other", "IndexNumber": 1},
			},
		}
	}
	fake.episodesHandler = func(seriesID string, query url.Values) (int, any) {
		return 200, map[string]any{
			"Items": []any{
				itemJSON("ep-2-1", "Episode Two", map[string]any{"ParentIndexNumber": 2, "IndexNumber": 1, "SeriesId": seriesID}),
				itemJSON("ep-1-2", "Episode One B", map[string]any{"ParentIndexNumber": 1, "IndexNumber": 2, "SeriesId": seriesID}),
				itemJSON("ep-1-1", "Episode One A", map[string]any{"ParentIndexNumber": 1, "IndexNumber": 1, "SeriesId": seriesID}),
			},
			"TotalRecordCount": 3,
		}
	}

	page, err := service.Movies(context.Background(), "acct", moviesLibrary, "Dune", "", 501, 42)
	if err != nil {
		t.Fatalf("Movies: %v", err)
	}
	if page.Total != 250 || len(page.Items) != 1 {
		t.Fatalf("movies page = %#v", page)
	}
	var movieRequest *recordedRequest
	for index := range fake.requests {
		request := &fake.requests[index]
		if request.Query.Get("IncludeItemTypes") == "Movie" {
			movieRequest = request
			break
		}
	}
	if movieRequest == nil {
		t.Fatal("no movie request recorded")
	}
	expected := map[string]string{
		"ParentId":         "view-movies",
		"Recursive":        "true",
		"IncludeItemTypes": "Movie",
		"SortBy":           "SortName",
		"SortOrder":        "Ascending",
		"Fields":           itemFields,
		"Limit":            "500",
		"StartIndex":       "42",
		"searchTerm":       "Dune",
	}
	for key, want := range expected {
		if got := movieRequest.Query.Get(key); got != want {
			t.Fatalf("movie query %s = %q, want %q (query=%v)", key, got, want, movieRequest.Query)
		}
	}
	if movieRequest.Query.Get("api_key") != "" || movieRequest.Query.Get("Token") != "" {
		t.Fatalf("token leaked into query: %v", movieRequest.Query)
	}
	if !strings.Contains(movieRequest.Header.Get("X-Emby-Authorization"), `Token="`+fake.token+`"`) {
		t.Fatalf("missing Jellyfin auth header: %q", movieRequest.Header.Get("X-Emby-Authorization"))
	}
	movie := page.Items[0]
	if movie.ID != "movie-1" || movie.LibraryID != moviesLibrary || movie.Title != "Dune" || movie.Year != 2024 ||
		movie.Overview != "Dune overview" || movie.Duration != 7200 || movie.Container != "mp4" || movie.Revision != "etag-movie-1" {
		t.Fatalf("mapped movie = %#v", movie)
	}
	if len(movie.Video) != 1 || movie.Video[0].Width != 1920 || movie.Video[0].Height != 1080 || movie.Video[0].Codec != "h264" {
		t.Fatalf("video streams = %#v", movie.Video)
	}
	if len(movie.Audio) != 1 || movie.Audio[0].Channels != 2 || movie.Audio[0].Language != "eng" || !movie.Audio[0].Default || movie.Audio[0].Title != "English 2.0" {
		t.Fatalf("audio streams = %#v", movie.Audio)
	}
	if len(movie.Subtitles) != 1 || movie.Subtitles[0].Index != 2 || !movie.Subtitles[0].Text || !movie.Subtitles[0].Forced || !movie.Subtitles[0].Default {
		t.Fatalf("subtitles = %#v", movie.Subtitles)
	}
	if movie.Progress == nil || movie.Progress.Position != 120 || movie.Progress.Duration != 7200 || movie.Progress.Finished || movie.Progress.LibraryID != moviesLibrary || movie.Progress.ItemID != "movie-1" {
		t.Fatalf("movie progress = %#v", movie.Progress)
	}
	if !strings.Contains(movie.ArtworkURL, "/api/video-artwork/"+moviesLibrary+"/movie-1?v=primary-movie-1") {
		t.Fatalf("artwork url = %q", movie.ArtworkURL)
	}
	if !strings.Contains(movie.BackdropURL, "/api/video-artwork/"+moviesLibrary+"/movie-1?kind=backdrop&v=backdrop-movie-1") {
		t.Fatalf("backdrop url = %q", movie.BackdropURL)
	}
	if strings.Contains(movie.ArtworkURL, fake.server.URL) || strings.Contains(movie.ArtworkURL, fake.token) {
		t.Fatalf("artwork url leaked upstream: %q", movie.ArtworkURL)
	}

	if page, err := service.Movies(context.Background(), "acct", moviesLibrary, "", "", 0, 0); err != nil || page.Total != 250 {
		t.Fatalf("default page = %#v, %v", page, err)
	}
	lastMovie := fake.requests[len(fake.requests)-1]
	if lastMovie.Query.Get("Limit") != "120" || lastMovie.Query.Get("StartIndex") != "0" || lastMovie.Query.Get("searchTerm") != "" {
		t.Fatalf("default page query = %v", lastMovie.Query)
	}

	showsPage, err := service.Shows(context.Background(), "acct", tvLibrary, "found", "", 0, 10)
	if err != nil {
		t.Fatalf("Shows: %v", err)
	}
	if showsPage.Total != 2 || len(showsPage.Shows) != 1 {
		t.Fatalf("shows page = %#v", showsPage)
	}
	show := showsPage.Shows[0]
	if show.Name != "Foundation" || show.SourceName != "series-1" || show.ItemID != "series-1" || show.Count != 8 || show.WatchedCount != 5 ||
		show.InProgressCount != 0 || show.Year != 2024 || show.Overview != "Foundation overview" {
		t.Fatalf("mapped show = %#v", show)
	}
	if len(show.Seasons) != 2 || show.Seasons[0].Number != 1 || show.Seasons[1].Number != 2 || show.Seasons[0].Count != 4 {
		t.Fatalf("show seasons = %#v", show.Seasons)
	}
	if !strings.Contains(show.Seasons[0].ArtworkURL, "/api/video-artwork/"+tvLibrary+"/season-1?v=s1") {
		t.Fatalf("season artwork = %q", show.Seasons[0].ArtworkURL)
	}
	if !strings.Contains(show.ArtworkURL, tvLibrary+"/series-1?v=series-primary") {
		t.Fatalf("show artwork = %q", show.ArtworkURL)
	}
	var seriesRequest *recordedRequest
	for index := range fake.requests {
		request := &fake.requests[index]
		if request.Query.Get("IncludeItemTypes") == "Series" {
			seriesRequest = request
			break
		}
	}
	if seriesRequest == nil || seriesRequest.Query.Get("Limit") != "120" || seriesRequest.Query.Get("StartIndex") != "10" ||
		seriesRequest.Query.Get("searchTerm") != "found" || seriesRequest.Query.Get("Fields") != itemFields ||
		seriesRequest.Query.Get("SortBy") != "SortName" {
		t.Fatalf("series request = %#v", seriesRequest)
	}
	if fake.seasonsHits != 1 {
		t.Fatalf("seasons hits = %d, want 1", fake.seasonsHits)
	}
	var seasonRequest *recordedRequest
	for index := range fake.requests {
		request := &fake.requests[index]
		if request.Query.Get("IncludeItemTypes") == "Season" {
			seasonRequest = request
			break
		}
	}
	if seasonRequest == nil || seasonRequest.Query.Get("ParentId") != "view-tv" || seasonRequest.Query.Get("Recursive") != "true" ||
		seasonRequest.Query.Get("Fields") != seasonFields {
		t.Fatalf("season request = %#v", seasonRequest)
	}
	// Second shows page inside the 60 s window reuses the cached seasons.
	if _, err := service.Shows(context.Background(), "acct", tvLibrary, "", "", 10, 0); err != nil {
		t.Fatalf("second Shows: %v", err)
	}
	if fake.seasonsHits != 1 {
		t.Fatalf("seasons refetched inside cache window: %d", fake.seasonsHits)
	}
	clock = clock.Add(61 * time.Second)
	if _, err := service.Shows(context.Background(), "acct", tvLibrary, "", "", 10, 0); err != nil {
		t.Fatalf("expired cache Shows: %v", err)
	}
	if fake.seasonsHits != 2 {
		t.Fatalf("seasons cache did not expire: %d", fake.seasonsHits)
	}

	season := 2
	episodesPage, err := service.Episodes(context.Background(), "acct", tvLibrary, "series-1", &season, "one", 0, 0)
	if err != nil {
		t.Fatalf("Episodes: %v", err)
	}
	if episodesPage.Total != 3 || len(episodesPage.Items) != 2 {
		t.Fatalf("filtered episodes page = %#v", episodesPage)
	}
	if episodesPage.Items[0].Episode != 1 || episodesPage.Items[0].Season != 1 || episodesPage.Items[1].Episode != 2 || episodesPage.Items[1].Season != 1 {
		t.Fatalf("episode order = %#v", episodesPage.Items)
	}
	episode := episodesPage.Items[0]
	if episode.ID != "ep-1-1" || episode.Title != "Episode One A" || episode.EpisodeTitle != "Episode One A" ||
		episode.Show != "series-1" || episode.LibraryID != tvLibrary {
		t.Fatalf("mapped episode = %#v", episode)
	}
	if episode.Progress == nil || episode.Progress.Position != 120 || episode.Progress.Finished {
		t.Fatalf("episode progress = %#v", episode.Progress)
	}
	var episodeRequest *recordedRequest
	for index := range fake.requests {
		request := &fake.requests[index]
		if strings.HasPrefix(request.Path, "/Shows/") {
			episodeRequest = request
			break
		}
	}
	if episodeRequest == nil || episodeRequest.Path != "/Shows/series-1/Episodes" {
		t.Fatalf("episode request = %#v", episodeRequest)
	}
	if episodeRequest.Query.Get("userId") != fake.userID || episodeRequest.Query.Get("season") != "2" ||
		episodeRequest.Query.Get("SortBy") != "ParentIndexNumber,IndexNumber" || episodeRequest.Query.Get("Fields") != itemFields ||
		episodeRequest.Query.Get("Limit") != "120" || episodeRequest.Query.Get("StartIndex") != "0" {
		t.Fatalf("episode query = %v", episodeRequest.Query)
	}
	if _, err := service.Episodes(context.Background(), "acct", tvLibrary, "series-1", nil, "", 600, 5); err != nil {
		t.Fatalf("all-season Episodes: %v", err)
	}
	lastEpisode := fake.requests[len(fake.requests)-1]
	if lastEpisode.Query.Get("season") != "" || lastEpisode.Query.Get("Limit") != "500" || lastEpisode.Query.Get("StartIndex") != "5" {
		t.Fatalf("all-season query = %v", lastEpisode.Query)
	}
	if page, err := service.Episodes(context.Background(), "acct", tvLibrary, "bad/id", nil, "", 10, 0); err != nil || len(page.Items) != 0 || page.Total != 0 {
		t.Fatalf("invalid series id = %#v, %v", page, err)
	}
	if _, err := service.Movies(context.Background(), "acct", tvLibrary, "", "", 10, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Movies on tv library error = %v", err)
	}
	if _, err := service.Shows(context.Background(), "acct", moviesLibrary, "", "", 10, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Shows on movies library error = %v", err)
	}
}

func TestServiceRefreshRefreshesViewsAndKeepsCacheOnFailure(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 5},
		map[string]any{"Id": "view-music", "Name": "Music", "CollectionType": "music"},
	}
	service, store, connectionID := seedCatalogueService(t, fake,
		[]View{{ID: "view-movies", Name: "Old", CollectionType: "movies", Count: 1}}, time.Now())
	summary, err := service.Refresh(context.Background(), "acct", connectionID)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if summary.Status != StatusConnected || summary.UnsupportedViewCount != 1 {
		t.Fatalf("refresh summary = %#v", summary)
	}
	record, _ := store.Get("acct", connectionID)
	if len(record.Views) != 2 || record.Views[0].Name != "Movies" || record.Views[0].Count != 5 {
		t.Fatalf("refreshed views = %#v", record.Views)
	}
	fake.viewsStatus = http.StatusInternalServerError
	if _, err := service.Refresh(context.Background(), "acct", connectionID); !errors.Is(err, ErrBadResponse) {
		t.Fatalf("failing refresh error = %v, want ErrBadResponse", err)
	}
	if list := service.List("acct"); list[0].Status != StatusUnreachable {
		t.Fatalf("status after failed views refresh = %q", list[0].Status)
	}
	record, _ = store.Get("acct", connectionID)
	if len(record.Views) != 2 || record.Views[0].Count != 5 {
		t.Fatalf("failed refresh wiped cached views: %#v", record.Views)
	}
}

func TestSeasonCacheCapsAtTwentyFiveHundred(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	views := []View{{ID: "view-tv", Name: "TV", CollectionType: "tvshows", Count: 1}}
	service, _, _ := seedCatalogueService(t, fake, views, time.Now())
	seasons := make([]any, 0, 2600)
	for number := 1; number <= 2600; number++ {
		seasons = append(seasons, map[string]any{
			"Id":          fmt.Sprintf("season-%d", number),
			"SeriesId":    "series-1",
			"IndexNumber": number,
		})
	}
	fake.seasonsHandler = func(url.Values) (int, any) {
		return 200, map[string]any{"Items": seasons}
	}
	fake.itemHandler = func(query url.Values) (int, any) {
		if query.Get("IncludeItemTypes") == "Series" {
			return 200, map[string]any{
				"Items": []any{
					map[string]any{"Id": "series-1", "Name": "Long Show", "RecursiveItemCount": 2600, "RecursiveUnplayedItemCount": 2600},
				},
				"TotalRecordCount": 1,
			}
		}
		return 200, map[string]any{"Items": []any{}, "TotalRecordCount": 0}
	}
	page, err := service.Shows(context.Background(), "acct", LibraryID("0123456789abcdef0123", "view-tv"), "", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Shows) != 1 || len(page.Shows[0].Seasons) != maximumCachedSeasons {
		t.Fatalf("capped seasons = %d, want %d", len(page.Shows[0].Seasons), maximumCachedSeasons)
	}
	if page.Shows[0].Seasons[0].Number != 1 || page.Shows[0].Seasons[len(page.Shows[0].Seasons)-1].Number != maximumCachedSeasons {
		t.Fatalf("season ordering after cap = first %d last %d", page.Shows[0].Seasons[0].Number, page.Shows[0].Seasons[len(page.Shows[0].Seasons)-1].Number)
	}
}

// aioStreamsCounts is an AIOStreams Jellyfin bridge shape: views report zero
// RecursiveItemCount/ChildCount even though Items knows the totals, and
// untyped collection folders hold Movies or Series rather than declaring a
// CollectionType.
func aioStreamsCounts() map[string]map[string]int {
	return map[string]map[string]int{
		"view-torbox":     {"Movie": 0, "Series": 105},
		"view-films":      {"Movie": 3, "Series": 0},
		"view-aiostreams": {"Movie": 0, "Series": 0},
		"view-netflix":    {"Movie": 98, "Series": 0},
		"view-popular":    {"Movie": 0, "Series": 23},
	}
}

func aioStreamsViews() []any {
	return []any{
		map[string]any{"Id": "view-torbox", "Name": "TorBox", "CollectionType": "", "RecursiveItemCount": 0, "ChildCount": 0},
		map[string]any{"Id": "view-films", "Name": "Films", "CollectionType": "", "RecursiveItemCount": 0},
		map[string]any{"Id": "view-aiostreams", "Name": "AIOStreams", "CollectionType": "", "RecursiveItemCount": 0},
		map[string]any{"Id": "view-music", "Name": "Music", "CollectionType": "music", "ChildCount": 0},
		map[string]any{"Id": "view-netflix", "Name": "Netflix", "CollectionType": "movies", "RecursiveItemCount": 0},
		map[string]any{"Id": "view-popular", "Name": "Popular", "CollectionType": "tvshows", "RecursiveItemCount": 0},
	}
}

func aioStreamsItemHandler(t *testing.T) func(url.Values) (int, any) {
	t.Helper()
	counts := aioStreamsCounts()
	return func(query url.Values) (int, any) {
		if query.Get("Recursive") != "true" || query.Get("Limit") != "1" || query.Get("StartIndex") != "0" {
			t.Errorf("count probe query = %v", query)
		}
		byType, ok := counts[query.Get("ParentId")]
		if !ok {
			t.Errorf("unexpected count probe ParentId in %v", query)
			return 200, map[string]any{"Items": []any{}, "TotalRecordCount": 0}
		}
		total, ok := byType[query.Get("IncludeItemTypes")]
		if !ok {
			t.Errorf("unexpected count probe IncludeItemTypes in %v", query)
		}
		return 200, map[string]any{"Items": []any{}, "TotalRecordCount": total}
	}
}

func TestViewsUntypedInferenceAndZeroCountProbes(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	fake.views = aioStreamsViews()
	fake.itemHandler = aioStreamsItemHandler(t)
	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(store)
	summary, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "password")
	if err != nil {
		t.Fatalf("AddPassword: %v", err)
	}
	if summary.UnsupportedViewCount != 1 {
		t.Fatalf("unsupported count = %d, want 1 (music only)", summary.UnsupportedViewCount)
	}
	record, _ := store.Get("acct", summary.ID)
	if len(record.Views) != 5 {
		t.Fatalf("stored views = %#v, want empty untyped folder ignored", record.Views)
	}
	type storedExpectation struct {
		id           string
		inferredKind string
		count        int
	}
	stored := []storedExpectation{
		{"view-torbox", "tv", 105},
		{"view-films", "movies", 3},
		{"view-music", "", 0},
		{"view-netflix", "", 98},
		{"view-popular", "", 23},
	}
	for index, want := range stored {
		view := record.Views[index]
		if view.ID != want.id || view.InferredKind != want.inferredKind || view.Count != want.count {
			t.Fatalf("view %d = %#v, want %#v", index, view, want)
		}
	}
	probes := map[string]int{}
	for _, request := range fake.requests {
		if strings.Contains(request.Path, "/Items") && !strings.Contains(request.Query.Get("Filters"), "IsFavorite") {
			probes[request.Query.Get("ParentId")+":"+request.Query.Get("IncludeItemTypes")]++
		}
	}
	wantProbes := map[string]int{
		"view-torbox:Movie":      1,
		"view-torbox:Series":     1,
		"view-films:Movie":       1,
		"view-films:Series":      1,
		"view-aiostreams:Movie":  1,
		"view-aiostreams:Series": 1,
		"view-netflix:Movie":     1,
		"view-popular:Series":    1,
	}
	if len(probes) != len(wantProbes) {
		t.Fatalf("count probes = %v, want %v", probes, wantProbes)
	}
	for key, want := range wantProbes {
		if probes[key] != want {
			t.Fatalf("count probe %s = %d, want %d (all probes %v)", key, probes[key], want, probes)
		}
	}
	libraries := service.Libraries("acct")
	wantLibraries := []struct {
		viewID string
		name   string
		kind   string
		count  int
	}{
		{"view-torbox", "TorBox", "tv", 105},
		{"view-films", "Films", "movies", 3},
		{"view-netflix", "Netflix", "movies", 98},
		{"view-popular", "Popular", "tv", 23},
	}
	if len(libraries) != len(wantLibraries) {
		t.Fatalf("libraries = %#v", libraries)
	}
	for index, want := range wantLibraries {
		library := libraries[index]
		if library.ViewID != want.viewID || library.Name != want.name || library.Kind != want.kind || library.Count != want.count {
			t.Fatalf("library %d = %#v, want %#v", index, library, want)
		}
	}
	if _, ok := service.ResolveLibrary("acct", LibraryID(summary.ID, "view-aiostreams")); ok {
		t.Fatal("empty untyped view resolved as a library")
	}
	if _, ok := service.ResolveLibrary("acct", LibraryID(summary.ID, "view-music")); ok {
		t.Fatal("music view resolved as a library")
	}
}

func TestCatalogueForwardsPlayedFilterAndPages(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	views := []View{
		{ID: "view-movies", Name: "Movies", CollectionType: "movies", Count: 2},
		{ID: "view-tv", Name: "Shows", CollectionType: "tvshows", Count: 2},
	}
	service, _, _ := seedCatalogueService(t, fake, views, time.Now())
	moviesLibrary := LibraryID("0123456789abcdef0123", "view-movies")
	tvLibrary := LibraryID("0123456789abcdef0123", "view-tv")
	fake.itemHandler = func(query url.Values) (int, any) {
		switch query.Get("IncludeItemTypes") {
		case "Movie":
			if query.Get("Filters") == "IsUnplayed" {
				return 200, map[string]any{
					"Items":            []any{itemJSON("movie-unplayed", "Loose", nil)},
					"TotalRecordCount": 7,
				}
			}
			return 200, map[string]any{
				"Items":            []any{itemJSON("movie-played", "Seen", nil)},
				"TotalRecordCount": 4,
			}
		case "Series":
			if query.Get("Filters") == "IsUnplayed" {
				return 200, map[string]any{
					"Items": []any{itemJSON("series-unplayed", "Loose Show", map[string]any{
						"RecursiveItemCount":         3,
						"RecursiveUnplayedItemCount": 3,
					})},
					"TotalRecordCount": 9,
				}
			}
			return 200, map[string]any{
				"Items":            []any{itemJSON("series-played", "Seen Show", map[string]any{"RecursiveItemCount": 2})},
				"TotalRecordCount": 4,
			}
		}
		return 200, map[string]any{"Items": []any{}, "TotalRecordCount": 0}
	}

	lastRequest := func(itemType string) *recordedRequest {
		t.Helper()
		for index := len(fake.requests) - 1; index >= 0; index-- {
			if fake.requests[index].Query.Get("IncludeItemTypes") == itemType {
				return &fake.requests[index]
			}
		}
		t.Fatalf("no %s request recorded", itemType)
		return nil
	}

	unplayedMovies, err := service.Movies(context.Background(), "acct", moviesLibrary, "", "unplayed", 2, 5)
	if err != nil {
		t.Fatalf("Movies unplayed: %v", err)
	}
	if unplayedMovies.Total != 7 || len(unplayedMovies.Items) != 1 || unplayedMovies.Items[0].ID != "movie-unplayed" {
		t.Fatalf("unplayed movies page = %#v", unplayedMovies)
	}
	request := lastRequest("Movie")
	if request.Query.Get("Filters") != "IsUnplayed" || request.Query.Get("Limit") != "2" || request.Query.Get("StartIndex") != "5" {
		t.Fatalf("unplayed movies query = %v", request.Query)
	}

	playedMovies, err := service.Movies(context.Background(), "acct", moviesLibrary, "", "played", 3, 1)
	if err != nil {
		t.Fatalf("Movies played: %v", err)
	}
	if playedMovies.Total != 4 || len(playedMovies.Items) != 1 || playedMovies.Items[0].ID != "movie-played" {
		t.Fatalf("played movies page = %#v", playedMovies)
	}
	request = lastRequest("Movie")
	if request.Query.Get("Filters") != "IsPlayed" || request.Query.Get("Limit") != "3" || request.Query.Get("StartIndex") != "1" {
		t.Fatalf("played movies query = %v", request.Query)
	}

	if _, err := service.Movies(context.Background(), "acct", moviesLibrary, "", "all", 3, 1); err != nil {
		t.Fatalf("Movies all: %v", err)
	}
	if request = lastRequest("Movie"); request.Query.Get("Filters") != "" {
		t.Fatalf("all movies query carried filter: %v", request.Query)
	}

	unplayedShows, err := service.Shows(context.Background(), "acct", tvLibrary, "", "unplayed", 4, 2)
	if err != nil {
		t.Fatalf("Shows unplayed: %v", err)
	}
	if unplayedShows.Total != 9 || len(unplayedShows.Shows) != 1 || unplayedShows.Shows[0].ItemID != "series-unplayed" {
		t.Fatalf("unplayed shows page = %#v", unplayedShows)
	}
	request = lastRequest("Series")
	if request.Query.Get("Filters") != "IsUnplayed" || request.Query.Get("Limit") != "4" || request.Query.Get("StartIndex") != "2" {
		t.Fatalf("unplayed shows query = %v", request.Query)
	}

	playedShows, err := service.Shows(context.Background(), "acct", tvLibrary, "", "played", 4, 2)
	if err != nil {
		t.Fatalf("Shows played: %v", err)
	}
	if playedShows.Total != 4 || len(playedShows.Shows) != 1 || playedShows.Shows[0].ItemID != "series-played" {
		t.Fatalf("played shows page = %#v", playedShows)
	}
	if request = lastRequest("Series"); request.Query.Get("Filters") != "IsPlayed" {
		t.Fatalf("played shows query = %v", request.Query)
	}
}

func TestUntypedViewWithoutInferredKindRefreshesImmediately(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-torbox", "Name": "TorBox", "CollectionType": "", "RecursiveItemCount": 0},
	}
	fake.itemHandler = aioStreamsItemHandler(t)
	// A fresh cache from before inferred kinds existed: only the missing
	// inferred kind should trigger a refresh, without waiting five minutes.
	cached := []View{{ID: "view-torbox", Name: "TorBox", CollectionType: "", Count: 105}}
	service, store, connectionID := seedCatalogueService(t, fake, cached, time.Now())
	if libraries := service.Libraries("acct"); len(libraries) != 0 {
		t.Fatalf("legacy untyped view exposed before re-inference: %#v", libraries)
	}
	if summary := service.List("acct")[0]; summary.UnsupportedViewCount != 0 {
		t.Fatalf("legacy untyped view counted unsupported: %#v", summary)
	}
	waitFor(t, 2*time.Second, func() bool {
		record, _ := store.Get("acct", connectionID)
		return len(record.Views) == 1 && record.Views[0].InferredKind == "tv" && record.Views[0].Count == 105
	})
	waitFor(t, 2*time.Second, func() bool {
		libraries := service.Libraries("acct")
		return len(libraries) == 1 && libraries[0].Kind == "tv" && libraries[0].Count == 105
	})
}
