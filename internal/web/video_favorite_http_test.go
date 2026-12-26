package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func favoriteUpstreamRequests(fake *webCatalogueFake) []webCatalogueRequest {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	out := make([]webCatalogueRequest, 0)
	for _, request := range fake.requests {
		if strings.Contains(request.Path, "/FavoriteItems/") {
			out = append(out, request)
		}
	}
	return out
}

func TestVideoFavoriteRouteWritesUpstreamAndReturnsState(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 1},
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	moviesID := "jellyfin-srv:" + connectionID + ":view-movies"

	added := jellyfinAPIRequest(handler, http.MethodPost, "/api/video-favorite",
		`{"library":"`+moviesID+`","item":"movie-1"}`, nil)
	if added.Code != http.StatusOK {
		t.Fatalf("favorite POST = %d %s", added.Code, added.Body.String())
	}
	var state map[string]bool
	if err := json.Unmarshal(added.Body.Bytes(), &state); err != nil || !state["favorite"] {
		t.Fatalf("favorite POST body = %s err=%v", added.Body.String(), err)
	}
	if strings.Contains(added.Body.String(), fake.token) {
		t.Fatalf("favorite response leaked token: %s", added.Body.String())
	}

	removed := jellyfinAPIRequest(handler, http.MethodDelete, "/api/video-favorite",
		`{"library":"`+moviesID+`","item":"movie-1"}`, nil)
	if removed.Code != http.StatusOK {
		t.Fatalf("favorite DELETE = %d %s", removed.Code, removed.Body.String())
	}
	if err := json.Unmarshal(removed.Body.Bytes(), &state); err != nil || state["favorite"] {
		t.Fatalf("favorite DELETE body = %s err=%v", removed.Body.String(), err)
	}

	requests := favoriteUpstreamRequests(fake)
	if len(requests) != 2 {
		t.Fatalf("FavoriteItems requests = %#v, want 2", requests)
	}
	wantMethods := []string{http.MethodPost, http.MethodDelete}
	for index, want := range wantMethods {
		request := requests[index]
		if request.Method != want || request.Path != "/Users/"+fake.userID+"/FavoriteItems/movie-1" {
			t.Fatalf("request %d = %s %s, want %s /Users/%s/FavoriteItems/movie-1",
				index, request.Method, request.Path, want, fake.userID)
		}
		if got := webHeaderValue(request.Header.Get("X-Emby-Authorization"), "Token"); got != fake.token {
			t.Fatalf("request %d auth header token = %q, want connection token", index, got)
		}
		if len(request.Query) != 0 {
			t.Fatalf("request %d carried a query (token must stay in header): %v", index, request.Query)
		}
		if strings.Contains(request.Path, fake.token) {
			t.Fatalf("request %d leaked token in URL: %s", index, request.Path)
		}
	}
}

func TestVideoFavoriteRouteRejectsLocalLibraries(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	handler, _ := newWebCatalogueHandler(t, fake, false)
	for _, libraryID := range []string{"books", "local-movies", ""} {
		body := `{"library":"` + libraryID + `","item":"movie-1"}`
		for _, method := range []string{http.MethodPost, http.MethodDelete} {
			response := jellyfinAPIRequest(handler, method, "/api/video-favorite", body, nil)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("%s local favorite (%q) = %d %s, want 400", method, libraryID, response.Code, response.Body.String())
			}
		}
	}
	if requests := favoriteUpstreamRequests(fake); len(requests) != 0 {
		t.Fatalf("local favorite rejection called Jellyfin: %#v", requests)
	}

	method := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-favorite", "", nil)
	if method.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET favorite = %d, want 405", method.Code)
	}
	invalid := jellyfinAPIRequest(handler, http.MethodPost, "/api/video-favorite", `{"library":`, nil)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("malformed favorite = %d, want 400", invalid.Code)
	}
}

func TestVideoFavoriteRouteErrorMapping(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusInternalServerError} {
		fake := newWebCatalogueFake(t)
		fake.views = []any{
			map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 1},
		}
		handler, connectionID := newWebCatalogueHandler(t, fake, false)
		fake.mu.Lock()
		fake.favoriteStatus = status
		fake.mu.Unlock()
		libraryID := "jellyfin-srv:" + connectionID + ":view-movies"
		response := jellyfinAPIRequest(handler, http.MethodPost, "/api/video-favorite",
			`{"library":"`+libraryID+`","item":"movie-1"}`, nil)
		if response.Code == http.StatusUnauthorized {
			t.Fatalf("upstream %d leaked as Mochil 401: %s", status, response.Body.String())
		}
		if response.Code != http.StatusBadGateway {
			t.Fatalf("upstream %d mapped to %d, want 502: %s", status, response.Code, response.Body.String())
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			if !strings.Contains(response.Body.String(), `"code":"jellyfin_reauth"`) {
				t.Fatalf("upstream %d body = %s, want jellyfin_reauth", status, response.Body.String())
			}
		}
		if strings.Contains(response.Body.String(), fake.token) {
			t.Fatalf("error response leaked token: %s", response.Body.String())
		}
	}
}

func TestVideoFavoriteRouteRequiresSession(t *testing.T) {
	t.Parallel()
	handler, err := NewMulti(MultiConfig{
		Username:     "owner",
		Password:     "owner password",
		ReadingState: filepath.Join(t.TempDir(), "reading.json"),
	}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if closer, ok := handler.(interface{ Close() }); ok {
		t.Cleanup(closer.Close)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/video-favorite",
		strings.NewReader(`{"library":"jellyfin-srv:c:v","item":"movie-1"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || !strings.HasPrefix(response.Header().Get("Location"), "/login") {
		t.Fatalf("unauthenticated favorite = %d %q, want login redirect", response.Code, response.Header().Get("Location"))
	}
}

func TestJellyfinVideoAndShowViewsCarryFavoriteState(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 2},
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 2},
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	moviesID := "jellyfin-srv:" + connectionID + ":view-movies"
	showsID := "jellyfin-srv:" + connectionID + ":view-tv"
	fake.itemHandler = func(query url.Values) (int, any) {
		switch query.Get("IncludeItemTypes") {
		case "Movie":
			return 200, map[string]any{
				"Items": []any{
					webItemJSON("movie-fav", "Favorite Movie", map[string]any{"UserData": map[string]any{"IsFavorite": true, "Played": false}}),
					webItemJSON("movie-plain", "Plain Movie", map[string]any{"UserData": map[string]any{"IsFavorite": false, "Played": false}}),
				},
				"TotalRecordCount": 2,
			}
		case "Series":
			return 200, map[string]any{
				"Items": []any{
					webItemJSON("show-fav", "Favorite Show", map[string]any{"UserData": map[string]any{"IsFavorite": true, "Played": false}, "RecursiveItemCount": 2, "RecursiveUnplayedItemCount": 2}),
					webItemJSON("show-plain", "Plain Show", map[string]any{"UserData": map[string]any{"IsFavorite": false, "Played": false}, "RecursiveItemCount": 2, "RecursiveUnplayedItemCount": 2}),
				},
				"TotalRecordCount": 2,
			}
		case "Season":
			return 200, map[string]any{"Items": []any{}}
		}
		return 200, map[string]any{"Items": []any{}, "TotalRecordCount": 0}
	}
	fake.episodesHandler = func(seriesID string, query url.Values) (int, any) {
		return 200, map[string]any{
			"Items": []any{
				webItemJSON("ep-fav", "Favorite Episode", map[string]any{"ParentIndexNumber": 1, "IndexNumber": 1, "UserData": map[string]any{"IsFavorite": true, "Played": false}}),
				webItemJSON("ep-plain", "Plain Episode", map[string]any{"ParentIndexNumber": 1, "IndexNumber": 2, "UserData": map[string]any{"IsFavorite": false, "Played": false}}),
			},
			"TotalRecordCount": 2,
		}
	}

	movies := jellyfinAPIRequest(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(moviesID), "", nil)
	if movies.Code != http.StatusOK {
		t.Fatalf("movies = %d %s", movies.Code, movies.Body.String())
	}
	var movieViews []map[string]any
	if err := json.Unmarshal(movies.Body.Bytes(), &movieViews); err != nil || len(movieViews) != 2 {
		t.Fatalf("movie views = %s err=%v", movies.Body.String(), err)
	}
	if movieViews[0]["id"] != "movie-fav" || movieViews[0]["favorite"] != true || movieViews[1]["favorite"] != false {
		t.Fatalf("movie favorite states = %#v", movieViews)
	}

	shows := jellyfinAPIRequest(handler, http.MethodGet, "/api/video-shows?library="+url.QueryEscape(showsID), "", nil)
	if shows.Code != http.StatusOK {
		t.Fatalf("shows = %d %s", shows.Code, shows.Body.String())
	}
	var showViews []map[string]any
	if err := json.Unmarshal(shows.Body.Bytes(), &showViews); err != nil || len(showViews) != 2 {
		t.Fatalf("show views = %s err=%v", shows.Body.String(), err)
	}
	if showViews[0]["item_id"] != "show-fav" || showViews[0]["favorite"] != true || showViews[1]["favorite"] != false {
		t.Fatalf("show favorite states = %#v", showViews)
	}

	episodes := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(showsID)+"&show=show-fav", "", nil)
	if episodes.Code != http.StatusOK {
		t.Fatalf("episodes = %d %s", episodes.Code, episodes.Body.String())
	}
	var episodeViews []map[string]any
	if err := json.Unmarshal(episodes.Body.Bytes(), &episodeViews); err != nil || len(episodeViews) != 2 {
		t.Fatalf("episode views = %s err=%v", episodes.Body.String(), err)
	}
	if episodeViews[0]["id"] != "ep-fav" || episodeViews[0]["favorite"] != true || episodeViews[1]["favorite"] != false {
		t.Fatalf("episode favorite states = %#v", episodeViews)
	}

	local, err := json.Marshal(videoView{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(local), "favorite") {
		t.Fatalf("local video view exposed favorite: %s", local)
	}
}
