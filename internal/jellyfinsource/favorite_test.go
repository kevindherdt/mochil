package jellyfinsource

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func favoriteTestService(t *testing.T, fake *catalogueFake, favoriteMovies, favoriteShows int) (*Service, *Store, string, string) {
	t.Helper()
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake.favoriteMovies = favoriteMovies
	fake.favoriteShows = favoriteShows
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 2},
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 2},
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
	return service, store, summary.ID, LibraryID(summary.ID, "view-movies")
}

func favoriteRequests(fake *catalogueFake) []recordedRequest {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	out := make([]recordedRequest, 0)
	for _, request := range fake.requests {
		if strings.Contains(request.Path, "/FavoriteItems/") {
			out = append(out, request)
		}
	}
	return out
}

func TestSetFavoriteWritesUpstreamPathHeaderAndResolvesFavorites(t *testing.T) {
	fake := newCatalogueFake(t)
	service, _, connectionID, moviesID := favoriteTestService(t, fake, 1, 0)
	favoriteMoviesID := LibraryID(connectionID, FavoriteMoviesViewID)
	ctx := context.Background()

	state, err := service.SetFavorite(ctx, "acct", moviesID, "movie-1", true)
	if err != nil || !state {
		t.Fatalf("SetFavorite true = %v, %v", state, err)
	}
	state, err = service.SetFavorite(ctx, "acct", favoriteMoviesID, "movie-1", false)
	if err != nil || state {
		t.Fatalf("SetFavorite false from favorites view = %v, %v", state, err)
	}

	requests := favoriteRequests(fake)
	if len(requests) != 2 {
		t.Fatalf("FavoriteItems requests = %#v, want 2", requests)
	}
	wants := []struct {
		method string
	}{
		{http.MethodPost},
		{http.MethodDelete},
	}
	for index, want := range wants {
		request := requests[index]
		if request.Method != want.method || request.Path != "/Users/"+fake.userID+"/FavoriteItems/movie-1" {
			t.Fatalf("request %d = %s %s, want %s /Users/%s/FavoriteItems/movie-1", index, request.Method, request.Path, want.method, fake.userID)
		}
		if got := headerValue(request.Header.Get("X-Emby-Authorization"), "Token"); got != fake.token {
			t.Fatalf("request %d auth header token = %q, want connection token", index, got)
		}
		if len(request.Query) != 0 {
			t.Fatalf("request %d carried a query (token must stay in header): %v", index, request.Query)
		}
		if strings.Contains(request.Path, fake.token) {
			t.Fatalf("request %d leaked token in URL: %s", index, request.Path)
		}
	}

	if _, err := service.SetFavorite(ctx, "acct", moviesID, "bad/id", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("invalid item err = %v, want ErrNotFound", err)
	}
	if _, err := service.SetFavorite(ctx, "acct", "local-movies", "movie-1", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("local library err = %v, want ErrNotFound", err)
	}
	if _, err := service.SetFavorite(ctx, "other", moviesID, "movie-1", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other account err = %v, want ErrNotFound", err)
	}
	if extra := favoriteRequests(fake); len(extra) != 2 {
		t.Fatalf("rejected writes reached Jellyfin: %#v", extra)
	}
}

func TestSetFavoriteRefreshesFavoriteLibrariesWithoutWaitingForExpiry(t *testing.T) {
	fake := newCatalogueFake(t)
	service, _, connectionID, moviesID := favoriteTestService(t, fake, 0, 0)
	favoriteMoviesID := LibraryID(connectionID, FavoriteMoviesViewID)
	fake.mu.Lock()
	fake.favoriteChange = func(method, itemID string) {
		if itemID != "movie-1" {
			return
		}
		if method == http.MethodPost {
			fake.favoriteMovies = 1
		} else {
			fake.favoriteMovies = 0
		}
	}
	fake.mu.Unlock()

	libraries := service.Libraries("acct")
	if len(libraries) != 2 {
		t.Fatalf("initial libraries = %#v, want regular movies and TV only", libraries)
	}
	for _, library := range libraries {
		if library.Favorites {
			t.Fatalf("favorite library visible before any favorite: %#v", library)
		}
	}

	if state, err := service.SetFavorite(context.Background(), "acct", moviesID, "movie-1", true); err != nil || !state {
		t.Fatalf("SetFavorite true = %v, %v", state, err)
	}
	libraries = service.Libraries("acct")
	found := false
	for _, library := range libraries {
		if library.ID != favoriteMoviesID {
			continue
		}
		found = true
		if !library.Favorites || library.Count != 1 || library.Name != "Favorite movies" {
			t.Fatalf("favorite movies library after add = %#v", library)
		}
	}
	if !found {
		t.Fatalf("favorite movies library did not appear after adding the first favorite: %#v", libraries)
	}
	if resolved, ok := service.ResolveLibrary("acct", favoriteMoviesID); !ok || resolved.Count != 1 {
		t.Fatalf("resolve favorite movies after add = %#v ok=%v", resolved, ok)
	}

	if state, err := service.SetFavorite(context.Background(), "acct", favoriteMoviesID, "movie-1", false); err != nil || state {
		t.Fatalf("SetFavorite false = %v, %v", state, err)
	}
	libraries = service.Libraries("acct")
	for _, library := range libraries {
		if library.ID == favoriteMoviesID {
			t.Fatalf("favorite movies library lingered after removing the last favorite: %#v", libraries)
		}
	}
	if _, ok := service.ResolveLibrary("acct", favoriteMoviesID); ok {
		t.Fatal("empty favorite movies library still resolved after removing the last favorite")
	}
}

func TestSetFavoriteAuthMapsToReauthAndNetworkErrorToUnreachable(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(fmt.Sprintf("status-%d", status), func(t *testing.T) {
			fake := newCatalogueFake(t)
			service, store, connectionID, moviesID := favoriteTestService(t, fake, 0, 0)
			fake.mu.Lock()
			fake.favoriteStatus = status
			fake.mu.Unlock()

			state, err := service.SetFavorite(context.Background(), "acct", moviesID, "movie-1", true)
			if state || !errors.Is(err, ErrReauth) {
				t.Fatalf("SetFavorite = %v, %v, want ErrReauth", state, err)
			}
			record, found := store.Get("acct", connectionID)
			if !found || !record.NeedsReauth {
				t.Fatalf("needs_reauth not persisted: %+v", record)
			}
			if summaries := service.List("acct"); len(summaries) != 1 || summaries[0].Status != StatusReauth {
				t.Fatalf("summaries after auth failure = %#v", summaries)
			}
		})
	}

	t.Run("network", func(t *testing.T) {
		fake := newCatalogueFake(t)
		service, _, _, moviesID := favoriteTestService(t, fake, 0, 0)
		fake.server.Close()
		state, err := service.SetFavorite(context.Background(), "acct", moviesID, "movie-1", true)
		if state || !errors.Is(err, ErrUnreachable) {
			t.Fatalf("SetFavorite = %v, %v, want ErrUnreachable", state, err)
		}
		if summaries := service.List("acct"); len(summaries) != 1 || summaries[0].Status != StatusUnreachable {
			t.Fatalf("summaries after network failure = %#v", summaries)
		}
	})
}

func TestCatalogueFavoriteStateFromUserData(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	views := []View{
		{ID: "view-movies", Name: "Movies", CollectionType: "movies", Count: 3},
		{ID: "view-tv", Name: "TV", CollectionType: "tvshows", Count: 2},
	}
	service, _, connectionID := seedCatalogueService(t, fake, views, time.Now())
	moviesID := LibraryID(connectionID, "view-movies")
	showsID := LibraryID(connectionID, "view-tv")

	fake.itemHandler = func(query url.Values) (int, any) {
		switch query.Get("IncludeItemTypes") {
		case "Movie":
			return 200, map[string]any{
				"Items": []any{
					itemJSON("movie-fav", "Favorite Movie", map[string]any{"UserData": map[string]any{"IsFavorite": true, "Played": false}}),
					itemJSON("movie-plain", "Plain Movie", map[string]any{"UserData": map[string]any{"IsFavorite": false, "Played": false}}),
					itemJSON("movie-nil", "Nil UserData", map[string]any{"UserData": nil}),
				},
				"TotalRecordCount": 3,
			}
		case "Series":
			return 200, map[string]any{
				"Items": []any{
					itemJSON("show-fav", "Favorite Show", map[string]any{"UserData": map[string]any{"IsFavorite": true, "Played": false}, "RecursiveItemCount": 2, "RecursiveUnplayedItemCount": 2}),
					itemJSON("show-plain", "Plain Show", map[string]any{"UserData": map[string]any{"IsFavorite": false, "Played": false}, "RecursiveItemCount": 2, "RecursiveUnplayedItemCount": 2}),
				},
				"TotalRecordCount": 2,
			}
		}
		return 200, map[string]any{"Items": []any{}, "TotalRecordCount": 0}
	}
	fake.episodesHandler = func(seriesID string, query url.Values) (int, any) {
		return 200, map[string]any{
			"Items": []any{
				itemJSON("ep-fav", "Favorite Episode", map[string]any{"ParentIndexNumber": 1, "IndexNumber": 1, "UserData": map[string]any{"IsFavorite": true, "Played": false}}),
				itemJSON("ep-plain", "Plain Episode", map[string]any{"ParentIndexNumber": 1, "IndexNumber": 2, "UserData": map[string]any{"IsFavorite": false, "Played": false}}),
			},
			"TotalRecordCount": 2,
		}
	}

	movies, err := service.Movies(context.Background(), "acct", moviesID, "", "", 10, 0)
	if err != nil {
		t.Fatalf("Movies: %v", err)
	}
	wantMovieFavorites := []bool{true, false, false}
	if len(movies.Items) != len(wantMovieFavorites) {
		t.Fatalf("movies = %#v", movies.Items)
	}
	for index, want := range wantMovieFavorites {
		if got := movies.Items[index].Favorite; got != want {
			t.Fatalf("movie %d favorite = %v, want %v", index, got, want)
		}
	}

	shows, err := service.Shows(context.Background(), "acct", showsID, "", "", 10, 0)
	if err != nil {
		t.Fatalf("Shows: %v", err)
	}
	if len(shows.Shows) != 2 || !shows.Shows[0].Favorite || shows.Shows[1].Favorite {
		t.Fatalf("shows favorites = %#v", shows.Shows)
	}

	episodes, err := service.Episodes(context.Background(), "acct", showsID, "show-fav", nil, "", 10, 0)
	if err != nil {
		t.Fatalf("Episodes: %v", err)
	}
	if len(episodes.Items) != 2 || !episodes.Items[0].Favorite || episodes.Items[1].Favorite {
		t.Fatalf("episodes favorites = %#v", episodes.Items)
	}
}
