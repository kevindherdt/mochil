package web

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type webCatalogueRequest struct {
	Method string
	Path   string
	Query  url.Values
	Header http.Header
}

type webCatalogueFake struct {
	mu     sync.Mutex
	server *httptest.Server
	userID string
	token  string

	views       []any
	viewsStatus int
	viewsHits   int

	itemHandler       func(query url.Values) (int, any)
	itemDetailHandler func(itemID string, query url.Values) (int, any)
	seasonsHandler    func(query url.Values) (int, any)
	episodesHandler   func(seriesID string, query url.Values) (int, any)
	seasonsHits       int
	favoriteMovies    int
	favoriteShows     int
	favoriteStatus    int

	artworkStatus      int
	artworkContentType string
	artworkBody        []byte
	artworkLocation    string
	artworkRequests    []webCatalogueRequest
	requests           []webCatalogueRequest
}

func newWebCatalogueFake(t *testing.T) *webCatalogueFake {
	t.Helper()
	fake := &webCatalogueFake{
		userID: "jf-user-1",
		token:  "web-jellyfin-secret",
		views:  []any{},
	}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		record := webCatalogueRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone()}
		fake.requests = append(fake.requests, record)
		if r.URL.Path == "/Users/AuthenticateByName" && r.Method == http.MethodPost {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"AccessToken": fake.token,
				"User":        map[string]string{"Id": fake.userID, "Name": "Alice"},
			})
			return
		}
		if r.URL.Path == "/Users/Me" {
			if webHeaderValue(r.Header.Get("X-Emby-Authorization"), "Token") != fake.token {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"Id": fake.userID, "Name": "Alice"})
			return
		}
		if webHeaderValue(r.Header.Get("X-Emby-Authorization"), "Token") != fake.token {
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
			if fake.itemDetailHandler != nil {
				status, body = fake.itemDetailHandler(itemID, r.URL.Query())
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
				w.Header().Set("Location", fake.artworkLocation)
				http.SetCookie(w, &http.Cookie{Name: "jellyfin-session", Value: "upstream-cookie", Path: "/"})
				w.WriteHeader(http.StatusFound)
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
				body = []byte("web-image-bytes")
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

func (f *webCatalogueFake) hits(pathPrefix string, include string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, request := range f.requests {
		if strings.HasPrefix(request.Path, pathPrefix) {
			if include == "" || request.Query.Get("IncludeItemTypes") == include {
				count++
			}
		}
	}
	return count
}

func (f *webCatalogueFake) viewsHitCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.viewsHits
}

func newWebCatalogueHandler(t *testing.T, fake *webCatalogueFake, fullStores bool) (http.Handler, string) {
	t.Helper()
	directory := t.TempDir()
	config := MultiConfig{
		AllowOpen:    true,
		ReadingState: filepath.Join(directory, "reading.json"),
	}
	if fullStores {
		config.VideoState = filepath.Join(directory, "video-progress.json")
		config.VideoMetadataState = filepath.Join(directory, "video-metadata.json")
		config.VideoPreferences = filepath.Join(directory, "video-preferences.json")
	}
	handler, err := NewMulti(config, []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{}}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closable, ok := handler.(interface{ Close() }); ok {
			closable.Close()
		}
	})
	body := fmt.Sprintf(`{"server_url":%q,"username":"alice","password":"jellyfin-password"}`, fake.server.URL)
	created := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections", body, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create Jellyfin connection = %d %s", created.Code, created.Body.String())
	}
	var summary struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	return handler, summary.ID
}

func webItemJSON(id, name string, extra map[string]any) map[string]any {
	item := map[string]any{
		"Id":             id,
		"Name":           name,
		"Etag":           "etag-" + id,
		"Overview":       name + " overview",
		"ProductionYear": 2024,
		"RunTimeTicks":   int64(5400 * 10_000_000),
		"MediaSources": []any{
			map[string]any{
				"Id":        "source-" + id,
				"Container": "mp4",
				"MediaStreams": []any{
					map[string]any{"Index": 0, "Type": "Video", "Codec": "h264", "Width": 1920, "Height": 1080},
					map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "Channels": 2, "Language": "eng", "Title": "English", "IsDefault": true},
					map[string]any{"Index": 2, "Type": "Subtitle", "Codec": "srt", "Language": "eng", "Title": "English", "IsTextSubtitleStream": true},
					map[string]any{"Index": 3, "Type": "Subtitle", "Codec": "pgssub", "IsTextSubtitleStream": false},
				},
			},
		},
		"ImageTags":         map[string]any{"Primary": "primary-" + id},
		"BackdropImageTags": []any{"backdrop-" + id},
		"UserData": map[string]any{
			"PlaybackPositionTicks": int64(90 * 10_000_000),
			"Played":                false,
		},
	}
	for key, value := range extra {
		item[key] = value
	}
	return item
}

func TestJellyfinSourceLibrariesAppendedAfterMochilLibrariesWithNamespacedIDs(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 2},
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 3},
		map[string]any{"Id": "view-music", "Name": "Music", "CollectionType": "music"},
		map[string]any{"Id": "view-box", "Name": "Collections", "CollectionType": "boxsets", "ChildCount": 1},
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	viewsHitsAfterAdd := fake.viewsHitCount()
	response := jellyfinAPIRequest(handler, http.MethodGet, "/api/libraries", "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("libraries = %d %s", response.Code, response.Body.String())
	}
	var libraries []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &libraries); err != nil {
		t.Fatal(err)
	}
	wantIDs := []string{
		"books",
		"jellyfin-srv:" + connectionID + ":view-tv",
		"jellyfin-srv:" + connectionID + ":view-movies",
	}
	if len(libraries) != len(wantIDs) {
		t.Fatalf("libraries = %#v, want %d entries", libraries, len(wantIDs))
	}
	for index, wantID := range wantIDs {
		if libraries[index]["id"] != wantID {
			t.Fatalf("library %d id = %v, want %q", index, libraries[index]["id"], wantID)
		}
	}
	if libraries[1]["kind"] != "tv" || libraries[1]["name"] != "TV" || libraries[1]["count"] != float64(2) {
		t.Fatalf("tv library = %#v", libraries[1])
	}
	if libraries[2]["kind"] != "movies" || libraries[2]["name"] != "Movies" || libraries[2]["count"] != float64(3) {
		t.Fatalf("movies library = %#v", libraries[2])
	}
	if libraries[0]["id"] != "books" {
		t.Fatalf("Mochil library moved: %#v", libraries[0])
	}
	if fake.viewsHitCount() != viewsHitsAfterAdd {
		t.Fatalf("fresh cached views triggered refresh: %d -> %d", viewsHitsAfterAdd, fake.viewsHitCount())
	}
	connections := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", nil)
	if !strings.Contains(connections.Body.String(), `"unsupported_view_count":2`) {
		t.Fatalf("unsupported view count missing: %s", connections.Body.String())
	}
	if strings.Contains(response.Body.String(), "jellyfin:") && !strings.Contains(response.Body.String(), "jellyfin-srv:") {
		t.Fatalf("legacy jellyfin: id exposed: %s", response.Body.String())
	}
}

func TestJellyfinSourceLibrariesExposeConnectionGroupingMetadataOnWebAndAndroidEndpoints(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.favoriteMovies = 1
	fake.favoriteShows = 1
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 3},
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 2},
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	rename := jellyfinAPIRequest(handler, http.MethodPatch, "/api/jellyfin/connections/"+connectionID, `{"name":"Living room"}`, nil)
	if rename.Code != http.StatusOK {
		t.Fatalf("rename = %d %s", rename.Code, rename.Body.String())
	}

	wantIDs := []string{
		"books",
		"jellyfin-srv:" + connectionID + ":view-movies",
		"jellyfin-srv:" + connectionID + ":view-tv",
		"jellyfin-srv:" + connectionID + ":favorites-movies",
		"jellyfin-srv:" + connectionID + ":favorites-shows",
	}
	checkLibraries := func(name string, body []byte) {
		t.Helper()
		var libraries []map[string]any
		if err := json.Unmarshal(body, &libraries); err != nil {
			t.Fatal(err)
		}
		if len(libraries) != len(wantIDs) {
			t.Fatalf("%s libraries = %#v, want %d entries", name, libraries, len(wantIDs))
		}
		for index, wantID := range wantIDs {
			if libraries[index]["id"] != wantID {
				t.Fatalf("%s library %d id = %v, want %q", name, index, libraries[index]["id"], wantID)
			}
		}
		for _, key := range []string{"jellyfin_connection_id", "jellyfin_connection_name", "jellyfin_inferred_kind", "jellyfin_favorite"} {
			if _, present := libraries[0][key]; present {
				t.Fatalf("%s configured library carries %s: %#v", name, key, libraries[0])
			}
		}
		for _, index := range []int{1, 2, 3, 4} {
			if libraries[index]["jellyfin_connection_id"] != connectionID {
				t.Fatalf("%s jellyfin library %d connection id = %v, want %q", name, index, libraries[index]["jellyfin_connection_id"], connectionID)
			}
			if libraries[index]["jellyfin_connection_name"] != "Living room" {
				t.Fatalf("%s jellyfin library %d connection name = %v, want %q", name, index, libraries[index]["jellyfin_connection_name"], "Living room")
			}
			if _, present := libraries[index]["jellyfin_inferred_kind"]; present {
				t.Fatalf("%s typed jellyfin library %d carries jellyfin_inferred_kind: %#v", name, index, libraries[index])
			}
		}
		for _, index := range []int{3, 4} {
			if libraries[index]["jellyfin_favorite"] != true {
				t.Fatalf("%s favorite library %d = %#v, want jellyfin_favorite true", name, index, libraries[index])
			}
		}
		for _, index := range []int{1, 2} {
			if _, present := libraries[index]["jellyfin_favorite"]; present {
				t.Fatalf("%s regular jellyfin library %d carries jellyfin_favorite: %#v", name, index, libraries[index])
			}
		}
	}

	response := jellyfinAPIRequest(handler, http.MethodGet, "/api/libraries", "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("libraries = %d %s", response.Code, response.Body.String())
	}
	checkLibraries("web", response.Body.Bytes())

	// /api/android/v1/libraries shares this handler and now carries the same
	// grouping metadata so the connected app can collapse a connection too.
	managed, ok := handler.(*managedHandler)
	if !ok {
		t.Fatalf("handler type = %T, want *managedHandler", handler)
	}
	server, ok := managed.Handler.(*multiServer)
	if !ok {
		t.Fatalf("inner handler type = %T, want *multiServer", managed.Handler)
	}
	androidResponse := httptest.NewRecorder()
	server.apiLibraries(androidResponse, httptest.NewRequest(http.MethodGet, "/api/android/v1/libraries", nil))
	if androidResponse.Code != http.StatusOK {
		t.Fatalf("android libraries = %d %s", androidResponse.Code, androidResponse.Body.String())
	}
	checkLibraries("android", androidResponse.Body.Bytes())
}

func TestJellyfinSourceMoviesEndpointPagingSearchMappingAndEdges(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 2},
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 1},
	}
	fake.itemHandler = func(query url.Values) (int, any) {
		if query.Get("IncludeItemTypes") == "Movie" {
			return 200, map[string]any{
				"Items": []any{
					webItemJSON("movie-1", "Dune", nil),
				},
				"TotalRecordCount": 2,
			}
		}
		return 200, map[string]any{"Items": []any{}, "TotalRecordCount": 0}
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"

	response := jellyfinAPIRequest(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(moviesLibrary)+"&limit=501&offset=5&q=Dune", "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("videos = %d %s", response.Code, response.Body.String())
	}
	if response.Header().Get("X-Total-Count") != "2" {
		t.Fatalf("X-Total-Count = %q", response.Header().Get("X-Total-Count"))
	}
	for _, forbidden := range []string{fake.server.URL, fake.token, "api_key", "jellyfin:76"} {
		if strings.Contains(response.Body.String(), forbidden) {
			t.Fatalf("videos response leaked %q: %s", forbidden, response.Body.String())
		}
	}
	var items []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %#v", items)
	}
	item := items[0]
	if item["id"] != "movie-1" || item["library_id"] != moviesLibrary || item["title"] != "Dune" ||
		item["year"] != float64(2024) || item["overview"] != "Dune overview" || item["duration_seconds"] != float64(5400) ||
		item["container"] != "mp4" || item["revision"] != "etag-movie-1" ||
		item["library_kind"] != "movies" || item["library_name"] != "Movies" {
		t.Fatalf("mapped movie = %#v", item)
	}
	wantStreamURL := "/videos/" + moviesLibrary + "/movie-1/stream.mp4"
	wantHLSURL := "/api/video-hls/" + moviesLibrary + "/movie-1/1/index.m3u8"
	if item["stream_url"] != wantStreamURL {
		t.Fatalf("stream_url = %#v, want %q", item["stream_url"], wantStreamURL)
	}
	if item["hls_url"] != wantHLSURL {
		t.Fatalf("hls_url = %#v, want %q", item["hls_url"], wantHLSURL)
	}
	progress, _ := item["progress"].(map[string]any)
	if progress == nil || progress["position_seconds"] != float64(90) || progress["duration_seconds"] != float64(5400) {
		t.Fatalf("progress = %#v", item["progress"])
	}
	if finished, present := progress["finished"]; present && finished != false {
		t.Fatalf("progress finished = %#v, want false", finished)
	}
	videoStreams, _ := item["video_streams"].([]any)
	if len(videoStreams) != 1 {
		t.Fatalf("video_streams = %#v", item["video_streams"])
	}
	firstVideo, _ := videoStreams[0].(map[string]any)
	if firstVideo["width"] != float64(1920) || firstVideo["height"] != float64(1080) || firstVideo["codec"] != "h264" {
		t.Fatalf("video stream = %#v", videoStreams[0])
	}
	audioStreams, _ := item["audio_streams"].([]any)
	if len(audioStreams) != 1 {
		t.Fatalf("audio_streams = %#v", item["audio_streams"])
	}
	subtitles, _ := item["subtitle_streams"].([]any)
	if len(subtitles) != 1 {
		t.Fatalf("image subtitles were not omitted: %#v", item["subtitle_streams"])
	}
	firstSubtitle, _ := subtitles[0].(map[string]any)
	if firstSubtitle["index"] != float64(2) || firstSubtitle["text"] != true {
		t.Fatalf("subtitle stream = %#v", subtitles[0])
	}
	artwork, _ := item["artwork_url"].(string)
	backdrop, _ := item["backdrop_url"].(string)
	if !strings.HasPrefix(artwork, "/api/video-artwork/"+moviesLibrary+"/movie-1?") || !strings.Contains(artwork, "v=primary-movie-1") {
		t.Fatalf("artwork_url = %q", artwork)
	}
	if !strings.HasPrefix(backdrop, "/api/video-artwork/"+moviesLibrary+"/movie-1?") || !strings.Contains(backdrop, "kind=backdrop") {
		t.Fatalf("backdrop_url = %q", backdrop)
	}

	var movieRequest *webCatalogueRequest
	for index := range fake.requests {
		request := &fake.requests[index]
		if request.Query.Get("IncludeItemTypes") == "Movie" && request.Query.Get("Fields") != "" {
			movieRequest = request
			break
		}
	}
	if movieRequest == nil {
		t.Fatal("missing upstream movie request")
	}
	if movieRequest.Query.Get("ParentId") != "view-movies" || movieRequest.Query.Get("Recursive") != "true" ||
		movieRequest.Query.Get("SortBy") != "SortName" || movieRequest.Query.Get("SortOrder") != "Ascending" ||
		movieRequest.Query.Get("Limit") != "500" || movieRequest.Query.Get("StartIndex") != "5" ||
		movieRequest.Query.Get("searchTerm") != "Dune" || movieRequest.Query.Get("api_key") != "" || movieRequest.Query.Get("Token") != "" {
		t.Fatalf("movie query = %v", movieRequest.Query)
	}
	if !strings.Contains(movieRequest.Header.Get("X-Emby-Authorization"), `Token="`+fake.token+`"`) {
		t.Fatalf("movie auth header = %q", movieRequest.Header.Get("X-Emby-Authorization"))
	}
	expectedFields := "Etag,Overview,ProductionYear,RunTimeTicks,ChildCount,RecursiveItemCount,RecursiveUnplayedItemCount,UserData,MediaSources,ImageTags,BackdropImageTags"
	if movieRequest.Query.Get("Fields") != expectedFields {
		t.Fatalf("Fields = %q, want %q", movieRequest.Query.Get("Fields"), expectedFields)
	}

	before := fake.hits("/Users/"+fake.userID+"/Items", "Movie")
	for _, suffix := range []string{"&other=1", "&show=series-1", "&season=1"} {
		empty := jellyfinAPIRequest(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(moviesLibrary)+suffix, "", nil)
		if empty.Code != http.StatusOK || strings.TrimSpace(empty.Body.String()) != "[]" || empty.Header().Get("X-Total-Count") != "0" {
			t.Fatalf("movies edge %q = %d %q total=%q", suffix, empty.Code, empty.Body.String(), empty.Header().Get("X-Total-Count"))
		}
	}
	if fake.hits("/Users/"+fake.userID+"/Items", "Movie") != before {
		t.Fatal("empty movies edge cases still called Jellyfin")
	}
	if missing := jellyfinAPIRequest(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape("jellyfin-srv:00000000000000000000:view-movies"), "", nil); missing.Code != http.StatusNotFound {
		t.Fatalf("foreign library = %d %s", missing.Code, missing.Body.String())
	}
}

func TestJellyfinSourceShowsEndpointSeasonsCacheAndMoviesRejected(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 1},
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 2},
	}
	fake.itemHandler = func(query url.Values) (int, any) {
		if query.Get("IncludeItemTypes") == "Series" {
			return 200, map[string]any{
				"Items": []any{
					webItemJSON("series-1", "Foundation", map[string]any{
						"RecursiveItemCount":         8,
						"ChildCount":                 99,
						"RecursiveUnplayedItemCount": 3,
						"UserData":                   nil,
						"MediaSources":               []any{},
						"RunTimeTicks":               0,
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
			},
		}
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	tvLibrary := "jellyfin-srv:" + connectionID + ":view-tv"
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"

	response := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-shows?library="+url.QueryEscape(tvLibrary)+"&q=found", "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("shows = %d %s", response.Code, response.Body.String())
	}
	if response.Header().Get("X-Total-Count") != "2" {
		t.Fatalf("X-Total-Count = %q", response.Header().Get("X-Total-Count"))
	}
	var shows []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &shows); err != nil {
		t.Fatal(err)
	}
	if len(shows) != 1 {
		t.Fatalf("shows = %#v", shows)
	}
	show := shows[0]
	if show["name"] != "Foundation" || show["source_name"] != "series-1" || show["item_id"] != "series-1" ||
		show["count"] != float64(8) || show["watched_count"] != float64(5) || show["in_progress_count"] != nil ||
		show["year"] != float64(2024) || show["overview"] != "Foundation overview" {
		t.Fatalf("mapped show = %#v", show)
	}
	seasons, _ := show["seasons"].([]any)
	if len(seasons) != 2 {
		t.Fatalf("seasons = %#v", show["seasons"])
	}
	firstSeason, _ := seasons[0].(map[string]any)
	if firstSeason["number"] != float64(1) || firstSeason["count"] != float64(4) ||
		!strings.Contains(firstSeason["artwork_url"].(string), tvLibrary+"/season-1?") {
		t.Fatalf("first season = %#v", firstSeason)
	}
	if !strings.HasPrefix(show["artwork_url"].(string), "/api/video-artwork/"+tvLibrary+"/series-1?") {
		t.Fatalf("show artwork = %#v", show["artwork_url"])
	}
	if plain, present := show["in_progress_count"]; present && plain != float64(0) {
		t.Fatalf("in_progress_count = %#v", plain)
	}

	var seriesRequest *webCatalogueRequest
	var seasonRequest *webCatalogueRequest
	for index := range fake.requests {
		request := &fake.requests[index]
		if request.Query.Get("IncludeItemTypes") == "Series" {
			seriesRequest = request
		}
		if request.Query.Get("IncludeItemTypes") == "Season" {
			seasonRequest = request
		}
	}
	if seriesRequest == nil || seriesRequest.Query.Get("ParentId") != "view-tv" ||
		seriesRequest.Query.Get("Limit") != "120" || seriesRequest.Query.Get("StartIndex") != "0" ||
		seriesRequest.Query.Get("searchTerm") != "found" || seriesRequest.Query.Get("SortBy") != "SortName" {
		t.Fatalf("series request = %#v", seriesRequest)
	}
	if seasonRequest == nil || seasonRequest.Query.Get("ParentId") != "view-tv" ||
		seasonRequest.Query.Get("IncludeItemTypes") != "Season" || seasonRequest.Query.Get("Recursive") != "true" ||
		seasonRequest.Query.Get("Fields") != "SeriesId,IndexNumber" {
		t.Fatalf("season request = %#v", seasonRequest)
	}
	if fake.seasonsHits != 1 {
		t.Fatalf("seasons hits = %d", fake.seasonsHits)
	}
	// A second shows page reuses the 60 second season cache.
	second := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-shows?library="+url.QueryEscape(tvLibrary)+"&limit=999&offset=10", "", nil)
	if second.Code != http.StatusOK {
		t.Fatalf("second shows = %d %s", second.Code, second.Body.String())
	}
	if fake.seasonsHits != 1 {
		t.Fatalf("seasons refetched inside cache window: %d", fake.seasonsHits)
	}
	last := fake.requests[len(fake.requests)-1]
	if last.Query.Get("Limit") != "500" || last.Query.Get("StartIndex") != "10" {
		t.Fatalf("capped shows query = %v", last.Query)
	}
	if rejected := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-shows?library="+url.QueryEscape(moviesLibrary), "", nil); rejected.Code != http.StatusNotFound {
		t.Fatalf("shows on movies library = %d %s", rejected.Code, rejected.Body.String())
	}
}

func TestJellyfinSourceEpisodesEndpoint(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 2},
	}
	fake.episodesHandler = func(seriesID string, query url.Values) (int, any) {
		return 200, map[string]any{
			"Items": []any{
				webItemJSON("ep-2-1", "Episode Two", map[string]any{"ParentIndexNumber": 2, "IndexNumber": 1, "SeriesId": seriesID}),
				webItemJSON("ep-1-2", "Episode One B", map[string]any{"ParentIndexNumber": 1, "IndexNumber": 2, "SeriesId": seriesID}),
				webItemJSON("ep-1-1", "Episode One A", map[string]any{"ParentIndexNumber": 1, "IndexNumber": 1, "SeriesId": seriesID}),
			},
			"TotalRecordCount": 3,
		}
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	tvLibrary := "jellyfin-srv:" + connectionID + ":view-tv"

	response := jellyfinAPIRequest(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(tvLibrary)+"&show=series-1&season=1&q=one&limit=10&offset=2", "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("episodes = %d %s", response.Code, response.Body.String())
	}
	if response.Header().Get("X-Total-Count") != "3" {
		t.Fatalf("X-Total-Count = %q", response.Header().Get("X-Total-Count"))
	}
	var episodes []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &episodes); err != nil {
		t.Fatal(err)
	}
	if len(episodes) != 2 {
		t.Fatalf("filtered episodes = %#v", episodes)
	}
	if episodes[0]["id"] != "ep-1-1" || episodes[1]["id"] != "ep-1-2" {
		t.Fatalf("episode order = %#v", episodes)
	}
	episode := episodes[0]
	if episode["title"] != "Episode One A" || episode["episode_title"] != "Episode One A" ||
		episode["show"] != "series-1" || episode["season"] != float64(1) || episode["episode"] != float64(1) ||
		episode["library_id"] != tvLibrary || episode["library_kind"] != "tv" || episode["library_name"] != "TV" {
		t.Fatalf("mapped episode = %#v", episode)
	}
	progress, _ := episode["progress"].(map[string]any)
	if progress == nil || progress["position_seconds"] != float64(90) {
		t.Fatalf("episode progress = %#v", episode["progress"])
	}
	if finished, present := progress["finished"]; present && finished != false {
		t.Fatalf("episode progress finished = %#v, want false", finished)
	}
	var episodeRequest *webCatalogueRequest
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
	if episodeRequest.Query.Get("userId") != fake.userID || episodeRequest.Query.Get("season") != "1" ||
		episodeRequest.Query.Get("SortBy") != "ParentIndexNumber,IndexNumber" ||
		episodeRequest.Query.Get("Limit") != "10" || episodeRequest.Query.Get("StartIndex") != "2" ||
		episodeRequest.Query.Get("api_key") != "" || episodeRequest.Query.Get("Token") != "" {
		t.Fatalf("episode query = %v", episodeRequest.Query)
	}

	allSeasons := jellyfinAPIRequest(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(tvLibrary)+"&show=series-1", "", nil)
	if allSeasons.Code != http.StatusOK {
		t.Fatalf("all seasons = %d %s", allSeasons.Code, allSeasons.Body.String())
	}
	if last := fake.requests[len(fake.requests)-1]; last.Query.Get("season") != "" || last.Query.Get("Limit") != "120" || last.Query.Get("StartIndex") != "0" {
		t.Fatalf("all-season query = %v", last.Query)
	}

	before := fake.hits("/Shows/", "")
	for _, suffix := range []string{"&show=series-1&season=1&other=1", "&season=1"} {
		empty := jellyfinAPIRequest(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(tvLibrary)+suffix, "", nil)
		if empty.Code != http.StatusOK || strings.TrimSpace(empty.Body.String()) != "[]" || empty.Header().Get("X-Total-Count") != "0" {
			t.Fatalf("tv edge %q = %d %q", suffix, empty.Code, empty.Body.String())
		}
	}
	invalid := jellyfinAPIRequest(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(tvLibrary)+"&show=bad/id", "", nil)
	if invalid.Code != http.StatusOK || invalid.Header().Get("X-Total-Count") != "0" {
		t.Fatalf("invalid show = %d %s", invalid.Code, invalid.Body.String())
	}
	if fake.hits("/Shows/", "") != before {
		t.Fatal("empty episode edges called Jellyfin")
	}
}

func TestJellyfinSourceVideoPlayedFilterForwarded(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 2},
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 2},
	}
	fake.itemHandler = func(query url.Values) (int, any) {
		switch query.Get("IncludeItemTypes") {
		case "Movie":
			if query.Get("Filters") == "IsUnplayed" {
				return 200, map[string]any{
					"Items":            []any{webItemJSON("movie-unplayed", "Unwatched Film", nil)},
					"TotalRecordCount": 7,
				}
			}
			return 200, map[string]any{
				"Items":            []any{webItemJSON("movie-played", "Watched Film", nil)},
				"TotalRecordCount": 4,
			}
		case "Series":
			if query.Get("Filters") == "IsUnplayed" {
				return 200, map[string]any{
					"Items":            []any{webItemJSON("series-unplayed", "Loose Show", map[string]any{"RecursiveItemCount": 3, "RecursiveUnplayedItemCount": 3})},
					"TotalRecordCount": 9,
				}
			}
			return 200, map[string]any{
				"Items":            []any{webItemJSON("series-played", "Seen Show", map[string]any{"RecursiveItemCount": 2})},
				"TotalRecordCount": 4,
			}
		}
		return 200, map[string]any{"Items": []any{}, "TotalRecordCount": 0}
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	tvLibrary := "jellyfin-srv:" + connectionID + ":view-tv"

	lastRequest := func(include string) webCatalogueRequest {
		t.Helper()
		for index := len(fake.requests) - 1; index >= 0; index-- {
			if fake.requests[index].Query.Get("IncludeItemTypes") == include {
				return fake.requests[index]
			}
		}
		t.Fatalf("no %s request recorded", include)
		return webCatalogueRequest{}
	}

	movies := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(moviesLibrary)+"&played=unplayed&limit=2&offset=1", "", nil)
	if movies.Code != http.StatusOK || movies.Header().Get("X-Total-Count") != "7" || !strings.Contains(movies.Body.String(), `"id":"movie-unplayed"`) {
		t.Fatalf("unplayed movies = %d total=%q %s", movies.Code, movies.Header().Get("X-Total-Count"), movies.Body.String())
	}
	if request := lastRequest("Movie"); request.Query.Get("Filters") != "IsUnplayed" ||
		request.Query.Get("Limit") != "2" || request.Query.Get("StartIndex") != "1" {
		t.Fatalf("unplayed movies upstream query = %v", request.Query)
	}

	playedMovies := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(moviesLibrary)+"&played=played&limit=2&offset=1", "", nil)
	if playedMovies.Code != http.StatusOK || playedMovies.Header().Get("X-Total-Count") != "4" || !strings.Contains(playedMovies.Body.String(), `"id":"movie-played"`) {
		t.Fatalf("played movies = %d total=%q %s", playedMovies.Code, playedMovies.Header().Get("X-Total-Count"), playedMovies.Body.String())
	}
	if request := lastRequest("Movie"); request.Query.Get("Filters") != "IsPlayed" {
		t.Fatalf("played movies upstream query = %v", request.Query)
	}

	allMovies := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(moviesLibrary)+"&played=all", "", nil)
	if allMovies.Code != http.StatusOK || allMovies.Header().Get("X-Total-Count") != "4" {
		t.Fatalf("all movies = %d total=%q %s", allMovies.Code, allMovies.Header().Get("X-Total-Count"), allMovies.Body.String())
	}
	if request := lastRequest("Movie"); request.Query.Get("Filters") != "" {
		t.Fatalf("all movies upstream query carried filter = %v", request.Query)
	}

	shows := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/video-shows?library="+url.QueryEscape(tvLibrary)+"&played=unplayed&limit=3&offset=2", "", nil)
	if shows.Code != http.StatusOK || shows.Header().Get("X-Total-Count") != "9" || !strings.Contains(shows.Body.String(), `"name":"Loose Show"`) {
		t.Fatalf("unplayed shows = %d total=%q %s", shows.Code, shows.Header().Get("X-Total-Count"), shows.Body.String())
	}
	if request := lastRequest("Series"); request.Query.Get("Filters") != "IsUnplayed" ||
		request.Query.Get("Limit") != "3" || request.Query.Get("StartIndex") != "2" {
		t.Fatalf("unplayed shows upstream query = %v", request.Query)
	}

	playedShows := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/video-shows?library="+url.QueryEscape(tvLibrary)+"&played=played", "", nil)
	if playedShows.Code != http.StatusOK || playedShows.Header().Get("X-Total-Count") != "4" || !strings.Contains(playedShows.Body.String(), `"name":"Seen Show"`) {
		t.Fatalf("played shows = %d total=%q %s", playedShows.Code, playedShows.Header().Get("X-Total-Count"), playedShows.Body.String())
	}
	if request := lastRequest("Series"); request.Query.Get("Filters") != "IsPlayed" {
		t.Fatalf("played shows upstream query = %v", request.Query)
	}
}

func TestJellyfinSourceArtworkProxy(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 1},
	}
	fake.artworkBody = []byte("proxied-jpeg")
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	library := "jellyfin-srv:" + connectionID + ":view-movies"

	poster := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-artwork/"+url.PathEscape(library)+"/movie-1?v=tag&client_artwork=2", "", nil)
	if poster.Code != http.StatusOK || poster.Body.String() != "proxied-jpeg" {
		t.Fatalf("poster = %d %q", poster.Code, poster.Body.String())
	}
	if poster.Header().Get("Content-Type") != "image/jpeg" || poster.Header().Get("Cache-Control") != "private, max-age=86400" {
		t.Fatalf("poster headers = %v", poster.Header())
	}
	if len(fake.artworkRequests) != 1 {
		t.Fatalf("artwork requests = %d", len(fake.artworkRequests))
	}
	request := fake.artworkRequests[0]
	if request.Path != "/Items/movie-1/Images/Primary" || request.Query.Get("maxHeight") != "440" || request.Query.Get("quality") != "90" {
		t.Fatalf("poster upstream request = %+v", request)
	}
	if !strings.Contains(request.Header.Get("X-Emby-Authorization"), `Token="`+fake.token+`"`) || request.Query.Get("api_key") != "" || request.Query.Get("Token") != "" {
		t.Fatalf("poster upstream auth = %q query=%v", request.Header.Get("X-Emby-Authorization"), request.Query)
	}

	fake.artworkBody = []byte("proxied-backdrop")
	backdrop := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-artwork/"+url.PathEscape(library)+"/movie-1?kind=backdrop&v=b", "", nil)
	if backdrop.Code != http.StatusOK || backdrop.Body.String() != "proxied-backdrop" {
		t.Fatalf("backdrop = %d %q", backdrop.Code, backdrop.Body.String())
	}
	last := fake.artworkRequests[len(fake.artworkRequests)-1]
	if last.Path != "/Items/movie-1/Images/Backdrop/0" || last.Query.Get("maxWidth") != "960" {
		t.Fatalf("backdrop upstream request = %+v", last)
	}

	head := jellyfinAPIRequest(handler, http.MethodHead, "/api/video-artwork/"+url.PathEscape(library)+"/movie-1", "", nil)
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("head = %d body=%q headers=%v", head.Code, head.Body.String(), head.Header())
	}

	before := len(fake.artworkRequests)
	if missing := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-artwork/"+url.PathEscape(library)+"/bad%2Fid", "", nil); missing.Code != http.StatusNotFound {
		t.Fatalf("invalid item id = %d", missing.Code)
	}
	if missing := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-artwork/"+url.PathEscape("jellyfin-srv:00000000000000000000:view-movies")+"/movie-1", "", nil); missing.Code != http.StatusNotFound {
		t.Fatalf("foreign library artwork = %d", missing.Code)
	}
	if len(fake.artworkRequests) != before {
		t.Fatal("invalid artwork request reached Jellyfin")
	}

	fake.artworkContentType = "text/html"
	rejected := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-artwork/"+url.PathEscape(library)+"/movie-1", "", nil)
	if rejected.Code != http.StatusBadGateway {
		t.Fatalf("non-image artwork = %d %s", rejected.Code, rejected.Body.String())
	}
	if strings.Contains(rejected.Body.String(), fake.server.URL) || strings.Contains(rejected.Body.String(), fake.token) {
		t.Fatalf("artwork error leaked upstream: %s", rejected.Body.String())
	}
	fake.artworkContentType = "image/jpeg"
	fake.artworkBody = make([]byte, (8<<20)+1)
	oversized := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-artwork/"+url.PathEscape(library)+"/movie-1", "", nil)
	if oversized.Code != http.StatusBadGateway {
		t.Fatalf("oversized artwork = %d %s", oversized.Code, oversized.Body.String())
	}
	fake.artworkStatus = http.StatusUnauthorized
	expired := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-artwork/"+url.PathEscape(library)+"/movie-1", "", nil)
	if expired.Code != http.StatusBadGateway || !strings.Contains(expired.Body.String(), `"code":"jellyfin_reauth"`) || expired.Code == http.StatusUnauthorized {
		t.Fatalf("artwork 401 = %d %s", expired.Code, expired.Body.String())
	}
}

func TestJellyfinSourceArtworkProxyFollowsPublicRedirect(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	var mu sync.Mutex
	var targetAuth, targetCookie string
	targetHits := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		targetHits++
		targetAuth = r.Header.Get("X-Emby-Authorization")
		targetCookie = r.Header.Get("Cookie")
		mu.Unlock()
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("redirected-jpeg"))
	}))
	defer target.Close()

	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 1},
	}
	fake.artworkLocation = target.URL + "/cdn/poster.jpg"
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	library := "jellyfin-srv:" + connectionID + ":view-movies"

	poster := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-artwork/"+url.PathEscape(library)+"/movie-1?v=tag", "", nil)
	if poster.Code != http.StatusOK || poster.Body.String() != "redirected-jpeg" {
		t.Fatalf("redirected poster = %d %q", poster.Code, poster.Body.String())
	}
	if poster.Header().Get("Content-Type") != "image/jpeg" || poster.Header().Get("Cache-Control") != "private, max-age=86400" {
		t.Fatalf("redirected poster headers = %v", poster.Header())
	}
	if len(fake.artworkRequests) != 1 || !strings.Contains(fake.artworkRequests[0].Header.Get("X-Emby-Authorization"), `Token="`+fake.token+`"`) {
		t.Fatalf("original Jellyfin artwork requests = %+v", fake.artworkRequests)
	}
	mu.Lock()
	defer mu.Unlock()
	if targetHits != 1 || targetAuth != "" || targetCookie != "" {
		t.Fatalf("redirect target hits=%d auth=%q cookie=%q", targetHits, targetAuth, targetCookie)
	}
}

func TestJellyfinSourceUnsupportedEndpointsReturn404WithoutLocalProgressWrites(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 1},
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 1},
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, true)
	movies := "jellyfin-srv:" + connectionID + ":view-movies"
	tv := "jellyfin-srv:" + connectionID + ":view-tv"
	escapedMovies := url.PathEscape(movies)
	escapedTV := url.PathEscape(tv)

	checks := []struct {
		method, path, body string
	}{
		{http.MethodGet, "/api/video-metadata/" + escapedMovies + "/movie-1", ""},
		{http.MethodPut, "/api/video-metadata/" + escapedMovies + "/movie-1", `{"title":"x"}`},
		{http.MethodGet, "/api/video-show-metadata/" + escapedTV + "?show=series-1", ""},
		{http.MethodPut, "/api/video-show-metadata/" + escapedTV + "?show=series-1", `{"title":"x"}`},
		{http.MethodGet, "/api/video-metadata-search/" + escapedMovies + "?q=dune", ""},
		{http.MethodPost, "/api/video-metadata-match/" + escapedMovies, ""},
		{http.MethodGet, "/api/video-previews/" + escapedMovies + "/movie-1/5.jpg", ""},
		{http.MethodGet, "/api/video-details/" + escapedMovies + "?item=movie-1", ""},
	}
	for _, check := range checks {
		response := jellyfinAPIRequest(handler, check.method, check.path, check.body, nil)
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s %s = %d %s, want 404", check.method, check.path, response.Code, response.Body.String())
		}
	}
	// Slice 5 implements Jellyfin progress routes; they must still never touch
	// Mochil's local ProgressStore.
	progressGet := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-progress/"+escapedMovies+"/movie-1", "", nil)
	if progressGet.Code != http.StatusOK || !strings.Contains(progressGet.Body.String(), `"revision":0`) {
		t.Fatalf("jellyfin progress GET = %d %s", progressGet.Code, progressGet.Body.String())
	}
	progressPut := jellyfinAPIRequest(handler, http.MethodPut, "/api/video-progress/"+escapedMovies+"/movie-1", `{"position_seconds":10,"duration_seconds":100}`, nil)
	if progressPut.Code == http.StatusOK {
		t.Fatalf("jellyfin progress PUT for unknown item succeeded: %d %s", progressPut.Code, progressPut.Body.String())
	}
	progress := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-progress", "", nil)
	if progress.Code != http.StatusOK || strings.TrimSpace(progress.Body.String()) != "[]" {
		t.Fatalf("local progress store was touched: %d %s", progress.Code, progress.Body.String())
	}
}

func TestJellyfinSourceAIOStreamsUntypedViewsAndZeroCounts(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-torbox", "Name": "TorBox", "CollectionType": "", "RecursiveItemCount": 0, "ChildCount": 0},
		map[string]any{"Id": "view-films", "Name": "Films", "CollectionType": "", "RecursiveItemCount": 0},
		map[string]any{"Id": "view-aiostreams", "Name": "AIOStreams", "CollectionType": "", "RecursiveItemCount": 0},
		map[string]any{"Id": "view-music", "Name": "Music", "CollectionType": "music", "ChildCount": 0},
		map[string]any{"Id": "view-netflix", "Name": "Netflix", "CollectionType": "movies", "RecursiveItemCount": 0},
		map[string]any{"Id": "view-popular", "Name": "Popular", "CollectionType": "tvshows", "RecursiveItemCount": 0},
	}
	counts := map[string]map[string]int{
		"view-torbox":     {"Movie": 0, "Series": 105},
		"view-films":      {"Movie": 3, "Series": 0},
		"view-aiostreams": {"Movie": 0, "Series": 0},
		"view-netflix":    {"Movie": 98, "Series": 0},
		"view-popular":    {"Movie": 0, "Series": 23},
	}
	fake.itemHandler = func(query url.Values) (int, any) {
		if query.Get("Recursive") != "true" || query.Get("Limit") != "1" || query.Get("StartIndex") != "0" {
			t.Errorf("count probe query = %v", query)
		}
		total := counts[query.Get("ParentId")][query.Get("IncludeItemTypes")]
		return 200, map[string]any{"Items": []any{}, "TotalRecordCount": total}
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	response := jellyfinAPIRequest(handler, http.MethodGet, "/api/libraries", "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("libraries = %d %s", response.Code, response.Body.String())
	}
	var libraries []struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		Kind         string `json:"kind"`
		Count        int    `json:"count"`
		InferredKind *bool  `json:"jellyfin_inferred_kind"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &libraries); err != nil {
		t.Fatal(err)
	}
	want := []struct {
		viewID       string
		name         string
		kind         string
		count        int
		inferredKind bool
	}{
		{"", "Books", "books", 0, false},
		{"view-torbox", "TorBox", "tv", 105, true},
		{"view-films", "Films", "movies", 3, true},
		{"view-netflix", "Netflix", "movies", 98, false},
		{"view-popular", "Popular", "tv", 23, false},
	}
	if len(libraries) != len(want) {
		t.Fatalf("libraries = %#v", libraries)
	}
	for index, expected := range want {
		wantID := expected.viewID
		if wantID != "" {
			wantID = "jellyfin-srv:" + connectionID + ":" + wantID
		} else {
			wantID = "books"
		}
		if libraries[index].ID != wantID || libraries[index].Name != expected.name ||
			libraries[index].Kind != expected.kind || libraries[index].Count != expected.count {
			t.Fatalf("library %d = %#v, want id=%q %+v", index, libraries[index], wantID, expected)
		}
		if expected.inferredKind {
			if libraries[index].InferredKind == nil || !*libraries[index].InferredKind {
				t.Fatalf("library %d = %#v, want jellyfin_inferred_kind true", index, libraries[index])
			}
		} else if libraries[index].InferredKind != nil {
			t.Fatalf("library %d = %#v, want no jellyfin_inferred_kind", index, libraries[index])
		}
	}
	connections := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", nil)
	if !strings.Contains(connections.Body.String(), `"unsupported_view_count":1`) {
		t.Fatalf("unsupported view count missing: %s", connections.Body.String())
	}
}

func TestJellyfinSourceFavoriteLibrariesCatalogueAndArtwork(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.favoriteMovies = 1
	fake.favoriteShows = 1
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 2},
	}
	fake.itemHandler = func(query url.Values) (int, any) {
		if !strings.Contains(query.Get("Filters"), "IsFavorite") || query.Get("ParentId") != "" {
			t.Errorf("favorite item query = %v", query)
		}
		switch query.Get("IncludeItemTypes") {
		case "Movie":
			return 200, map[string]any{
				"Items":            []any{webItemJSON("fav-movie", "Dune", nil)},
				"TotalRecordCount": 1,
			}
		case "Series":
			return 200, map[string]any{
				"Items": []any{webItemJSON("fav-series", "Foundation", map[string]any{
					"RecursiveItemCount":         8,
					"RecursiveUnplayedItemCount": 3,
					"UserData":                   nil,
					"MediaSources":               []any{},
					"RunTimeTicks":               int64(0),
				})},
				"TotalRecordCount": 1,
			}
		}
		return 200, map[string]any{"Items": []any{}, "TotalRecordCount": 0}
	}
	fake.episodesHandler = func(seriesID string, query url.Values) (int, any) {
		return 200, map[string]any{
			"Items": []any{webItemJSON("fav-episode", "Episode One", map[string]any{
				"ParentIndexNumber": 1, "IndexNumber": 1, "SeriesId": seriesID,
			})},
			"TotalRecordCount": 1,
		}
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	favoriteMovies := "jellyfin-srv:" + connectionID + ":favorites-movies"
	favoriteShows := "jellyfin-srv:" + connectionID + ":favorites-shows"

	response := jellyfinAPIRequest(handler, http.MethodGet, "/api/libraries", "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("libraries = %d %s", response.Code, response.Body.String())
	}
	var libraries []struct {
		ID                     string `json:"id"`
		Name                   string `json:"name"`
		Kind                   string `json:"kind"`
		Count                  int    `json:"count"`
		JellyfinConnectionID   string `json:"jellyfin_connection_id"`
		JellyfinConnectionName string `json:"jellyfin_connection_name"`
		JellyfinFavorite       *bool  `json:"jellyfin_favorite"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &libraries); err != nil {
		t.Fatal(err)
	}
	if len(libraries) != 4 {
		t.Fatalf("libraries = %#v, want books, the regular view and two favorites", libraries)
	}
	for _, expected := range []struct {
		id, name, kind string
		count          int
	}{
		{favoriteMovies, "Favorite movies", "movies", 1},
		{favoriteShows, "Favorite shows", "tv", 1},
	} {
		var found bool
		for _, library := range libraries {
			if library.ID != expected.id {
				continue
			}
			found = true
			if library.Name != expected.name || library.Kind != expected.kind || library.Count != expected.count ||
				library.JellyfinConnectionID != connectionID || library.JellyfinConnectionName == "" ||
				library.JellyfinFavorite == nil || !*library.JellyfinFavorite {
				t.Fatalf("favorite library = %#v", library)
			}
		}
		if !found {
			t.Fatalf("library %q missing from %#v", expected.id, libraries)
		}
	}

	movies := jellyfinAPIRequest(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(favoriteMovies), "", nil)
	if movies.Code != http.StatusOK || movies.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("favorite movies = %d total=%q %s", movies.Code, movies.Header().Get("X-Total-Count"), movies.Body.String())
	}
	var movieItems []map[string]any
	if err := json.Unmarshal(movies.Body.Bytes(), &movieItems); err != nil {
		t.Fatal(err)
	}
	if len(movieItems) != 1 || movieItems[0]["id"] != "fav-movie" || movieItems[0]["library_id"] != favoriteMovies ||
		movieItems[0]["title"] != "Dune" {
		t.Fatalf("favorite movie items = %#v", movieItems)
	}
	if artwork, _ := movieItems[0]["artwork_url"].(string); !strings.HasPrefix(artwork, "/api/video-artwork/"+favoriteMovies+"/fav-movie?") {
		t.Fatalf("favorite movie artwork = %q", artwork)
	}

	unplayed := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(favoriteMovies)+"&played=unplayed", "", nil)
	if unplayed.Code != http.StatusOK {
		t.Fatalf("unplayed favorite movies = %d %s", unplayed.Code, unplayed.Body.String())
	}
	var movieRequest, unplayedRequest *webCatalogueRequest
	for index := range fake.requests {
		request := &fake.requests[index]
		if request.Query.Get("IncludeItemTypes") != "Movie" || request.Query.Get("Fields") == "" {
			continue
		}
		if strings.Contains(request.Query.Get("Filters"), "IsUnplayed") {
			unplayedRequest = request
		} else if movieRequest == nil {
			movieRequest = request
		}
	}
	if movieRequest == nil {
		t.Fatal("no favorite movie request recorded")
	}
	for key, want := range map[string]string{
		"Filters":          "IsFavorite",
		"Recursive":        "true",
		"IncludeItemTypes": "Movie",
		"Fields":           "Etag,Overview,ProductionYear,RunTimeTicks,ChildCount,RecursiveItemCount,RecursiveUnplayedItemCount,UserData,MediaSources,ImageTags,BackdropImageTags",
	} {
		if got := movieRequest.Query.Get(key); got != want {
			t.Fatalf("favorite movie query %s = %q, want %q (%v)", key, got, want, movieRequest.Query)
		}
	}
	if _, present := movieRequest.Query["ParentId"]; present {
		t.Fatalf("favorite movie query carried ParentId: %v", movieRequest.Query)
	}
	if unplayedRequest == nil || unplayedRequest.Query.Get("Filters") != "IsFavorite,IsUnplayed" {
		t.Fatalf("unplayed favorite request = %#v", unplayedRequest)
	}

	shows := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-shows?library="+url.QueryEscape(favoriteShows), "", nil)
	if shows.Code != http.StatusOK || shows.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("favorite shows = %d total=%q %s", shows.Code, shows.Header().Get("X-Total-Count"), shows.Body.String())
	}
	var showItems []map[string]any
	if err := json.Unmarshal(shows.Body.Bytes(), &showItems); err != nil {
		t.Fatal(err)
	}
	if len(showItems) != 1 || showItems[0]["name"] != "Foundation" || showItems[0]["source_name"] != "fav-series" ||
		showItems[0]["count"] != float64(8) || showItems[0]["watched_count"] != float64(5) {
		t.Fatalf("favorite shows = %#v", showItems)
	}
	if seasons, _ := showItems[0]["seasons"].([]any); len(seasons) != 0 {
		t.Fatalf("favorite show seasons = %#v, want empty", showItems[0]["seasons"])
	}
	if artwork, _ := showItems[0]["artwork_url"].(string); !strings.HasPrefix(artwork, "/api/video-artwork/"+favoriteShows+"/fav-series?") {
		t.Fatalf("favorite show artwork = %q", artwork)
	}
	var seriesRequest *webCatalogueRequest
	for index := range fake.requests {
		request := &fake.requests[index]
		if request.Query.Get("IncludeItemTypes") == "Series" && request.Query.Get("Fields") != "" {
			seriesRequest = request
			break
		}
	}
	if seriesRequest == nil || seriesRequest.Query.Get("Filters") != "IsFavorite" || seriesRequest.Query.Get("Recursive") != "true" {
		t.Fatalf("favorite series request = %#v", seriesRequest)
	}
	if _, present := seriesRequest.Query["ParentId"]; present {
		t.Fatalf("favorite series query carried ParentId: %v", seriesRequest.Query)
	}
	fake.mu.Lock()
	seasonsHits := fake.seasonsHits
	fake.mu.Unlock()
	if seasonsHits != 0 {
		t.Fatalf("favorite shows queried seasons %d times", seasonsHits)
	}

	episodes := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(favoriteShows)+"&show=fav-series", "", nil)
	if episodes.Code != http.StatusOK || episodes.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("favorite episodes = %d total=%q %s", episodes.Code, episodes.Header().Get("X-Total-Count"), episodes.Body.String())
	}
	var episodeItems []map[string]any
	if err := json.Unmarshal(episodes.Body.Bytes(), &episodeItems); err != nil {
		t.Fatal(err)
	}
	if len(episodeItems) != 1 || episodeItems[0]["id"] != "fav-episode" || episodeItems[0]["show"] != "fav-series" ||
		episodeItems[0]["library_id"] != favoriteShows {
		t.Fatalf("favorite episodes = %#v", episodeItems)
	}
	if stream, _ := episodeItems[0]["hls_url"].(string); !strings.HasPrefix(stream, "/api/video-hls/"+favoriteShows+"/fav-episode/") {
		t.Fatalf("favorite episode hls_url = %q", stream)
	}

	artwork := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-artwork/"+favoriteMovies+"/fav-movie", "", nil)
	if artwork.Code != http.StatusOK || artwork.Body.String() != "web-image-bytes" {
		t.Fatalf("favorite artwork = %d %q", artwork.Code, artwork.Body.String())
	}
}
