package jellyfinsource

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFavoriteLibrariesProbedAndHiddenAtZero(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	fake.favoriteMovies = 1
	fake.favoriteShows = 8
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 2},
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
	record, _ := store.Get("acct", summary.ID)
	if record.FavoriteMovies != 1 || record.FavoriteShows != 8 {
		t.Fatalf("stored favorite counts = %d/%d, want 1/8", record.FavoriteMovies, record.FavoriteShows)
	}

	libraries := service.Libraries("acct")
	if len(libraries) != 3 {
		t.Fatalf("libraries = %#v, want view plus two favorites", libraries)
	}
	regular := libraries[0]
	if regular.Name != "Movies" || regular.Favorites {
		t.Fatalf("regular library = %#v", regular)
	}
	favoriteMoviesID := LibraryID(summary.ID, FavoriteMoviesViewID)
	favoriteShowsID := LibraryID(summary.ID, FavoriteShowsViewID)
	want := []Library{
		{
			ID: favoriteMoviesID, ConnectionID: summary.ID, ConnectionName: regular.ConnectionName,
			ViewID: FavoriteMoviesViewID, Name: "Favorite movies", Kind: "movies", Favorites: true, Count: 1,
		},
		{
			ID: favoriteShowsID, ConnectionID: summary.ID, ConnectionName: regular.ConnectionName,
			ViewID: FavoriteShowsViewID, Name: "Favorite shows", Kind: "tv", Favorites: true, Count: 8,
		},
	}
	for index, expected := range want {
		got := libraries[index+1]
		if got != expected {
			t.Fatalf("favorite library %d = %#v, want %#v", index, got, expected)
		}
	}
	for _, libraryID := range []string{favoriteMoviesID, favoriteShowsID} {
		resolved, ok := service.ResolveLibrary("acct", libraryID)
		if !ok || !resolved.Favorites || resolved.ConnectionID != summary.ID || resolved.ConnectionName != regular.ConnectionName {
			t.Fatalf("resolve %s = %#v ok=%v", libraryID, resolved, ok)
		}
		if _, ok := service.ResolveLibrary("other", libraryID); ok {
			t.Fatalf("other account resolved %s", libraryID)
		}
	}

	probes := map[string]bool{}
	for _, request := range fake.requests {
		if request.Path != "/Users/"+fake.userID+"/Items" || request.Query.Get("Filters") != "IsFavorite" {
			continue
		}
		if request.Query.Get("ParentId") != "" || request.Query.Get("Recursive") != "true" ||
			request.Query.Get("Limit") != "1" || request.Query.Get("StartIndex") != "0" {
			t.Fatalf("favorite probe query = %v", request.Query)
		}
		itemType := request.Query.Get("IncludeItemTypes")
		if itemType != "Movie" && itemType != "Series" {
			t.Fatalf("favorite probe IncludeItemTypes = %q", itemType)
		}
		if headerValue(request.Header.Get("X-Emby-Authorization"), "Token") != fake.token {
			t.Fatalf("favorite probe auth header = %q", request.Header.Get("X-Emby-Authorization"))
		}
		probes[itemType] = true
	}
	if !probes["Movie"] || !probes["Series"] {
		t.Fatalf("favorite probes = %v, want Movie and Series", probes)
	}

	// A connection with no favorites exposes no synthetic view and cannot
	// resolve one: an empty favorites set stays hidden.
	emptyFake := newCatalogueFake(t)
	emptyFake.favoriteMovies = 0
	emptyFake.favoriteShows = 0
	emptyFake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 2},
	}
	emptyStore, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	emptyService := NewService(emptyStore)
	emptySummary, err := emptyService.AddPassword(context.Background(), "acct", emptyFake.server.URL, "alice", "password")
	if err != nil {
		t.Fatalf("AddPassword empty: %v", err)
	}
	emptyLibraries := emptyService.Libraries("acct")
	if len(emptyLibraries) != 1 || emptyLibraries[0].ID != LibraryID(emptySummary.ID, "view-movies") {
		t.Fatalf("empty favorite libraries = %#v, want only the regular view", emptyLibraries)
	}
	for _, viewID := range []string{FavoriteMoviesViewID, FavoriteShowsViewID} {
		if _, ok := emptyService.ResolveLibrary("acct", LibraryID(emptySummary.ID, viewID)); ok {
			t.Fatalf("empty connection resolved %s", viewID)
		}
	}
}

func TestFavoriteCataloguesForwardQueryAndMapPages(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	fake.favoriteMovies = 1
	fake.favoriteShows = 1
	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(store)
	summary, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "password")
	if err != nil {
		t.Fatalf("AddPassword: %v", err)
	}
	favoriteMoviesID := LibraryID(summary.ID, FavoriteMoviesViewID)
	favoriteShowsID := LibraryID(summary.ID, FavoriteShowsViewID)

	fake.itemHandler = func(query url.Values) (int, any) {
		if !strings.Contains(query.Get("Filters"), "IsFavorite") {
			t.Errorf("favorite item query missing IsFavorite filter: %v", query)
		}
		switch query.Get("IncludeItemTypes") {
		case "Movie":
			return 200, map[string]any{
				"Items":            []any{itemJSON("movie-1", "Dune", nil)},
				"TotalRecordCount": 7,
			}
		case "Series":
			return 200, map[string]any{
				"Items": []any{itemJSON("series-1", "Foundation", map[string]any{
					"RecursiveItemCount":         8,
					"RecursiveUnplayedItemCount": 3,
					"UserData":                   nil,
					"MediaSources":               []any{},
					"RunTimeTicks":               int64(0),
				})},
				"TotalRecordCount": 8,
			}
		}
		t.Errorf("unexpected favorite item type query: %v", query)
		return 200, map[string]any{"Items": []any{}, "TotalRecordCount": 0}
	}
	fake.episodesHandler = func(seriesID string, query url.Values) (int, any) {
		return 200, map[string]any{
			"Items": []any{
				itemJSON("ep-1-2", "Episode Two", map[string]any{"ParentIndexNumber": 1, "IndexNumber": 2, "SeriesId": seriesID}),
				itemJSON("ep-1-1", "Episode One", map[string]any{"ParentIndexNumber": 1, "IndexNumber": 1, "SeriesId": seriesID}),
			},
			"TotalRecordCount": 2,
		}
	}

	page, err := service.Movies(context.Background(), "acct", favoriteMoviesID, "Dune", "", 501, 42)
	if err != nil {
		t.Fatalf("Movies: %v", err)
	}
	if page.Total != 7 || len(page.Items) != 1 {
		t.Fatalf("favorites movies page = %#v", page)
	}
	movie := page.Items[0]
	if movie.ID != "movie-1" || movie.Title != "Dune" || movie.LibraryID != favoriteMoviesID ||
		movie.Progress == nil || movie.Progress.LibraryID != favoriteMoviesID {
		t.Fatalf("mapped favorite movie = %#v", movie)
	}
	if !strings.Contains(movie.ArtworkURL, "/api/video-artwork/"+favoriteMoviesID+"/movie-1") {
		t.Fatalf("favorite artwork URL = %q", movie.ArtworkURL)
	}
	var movieRequest *recordedRequest
	for index := range fake.requests {
		request := &fake.requests[index]
		if request.Query.Get("IncludeItemTypes") == "Movie" && request.Query.Get("Fields") != "" {
			movieRequest = request
			break
		}
	}
	if movieRequest == nil {
		t.Fatal("no favorite movie item request recorded")
	}
	for key, want := range map[string]string{
		"ParentId":         "",
		"Recursive":        "true",
		"IncludeItemTypes": "Movie",
		"Filters":          "IsFavorite",
		"SortBy":           "SortName",
		"SortOrder":        "Ascending",
		"Fields":           itemFields,
		"Limit":            "500",
		"StartIndex":       "42",
		"searchTerm":       "Dune",
	} {
		if got := movieRequest.Query.Get(key); got != want {
			t.Fatalf("favorite movie query %s = %q, want %q (query=%v)", key, got, want, movieRequest.Query)
		}
	}
	if _, present := movieRequest.Query["ParentId"]; present {
		t.Fatalf("favorite movie query carried ParentId: %v", movieRequest.Query)
	}

	if _, err := service.Movies(context.Background(), "acct", favoriteMoviesID, "", "unplayed", 10, 0); err != nil {
		t.Fatalf("Movies unplayed: %v", err)
	}
	lastMovie := fake.requests[len(fake.requests)-1]
	if lastMovie.Query.Get("Filters") != "IsFavorite,IsUnplayed" {
		t.Fatalf("unplayed favorites filter = %q", lastMovie.Query.Get("Filters"))
	}

	showsPage, err := service.Shows(context.Background(), "acct", favoriteShowsID, "found", "unplayed", 0, 10)
	if err != nil {
		t.Fatalf("Shows: %v", err)
	}
	if showsPage.Total != 8 || len(showsPage.Shows) != 1 {
		t.Fatalf("favorite shows page = %#v", showsPage)
	}
	show := showsPage.Shows[0]
	if show.Name != "Foundation" || show.SourceName != "series-1" || show.ItemID != "series-1" ||
		show.Count != 8 || show.WatchedCount != 5 || show.Year != 2024 ||
		len(show.Seasons) != 0 || !strings.Contains(show.ArtworkURL, "/api/video-artwork/"+favoriteShowsID+"/series-1") {
		t.Fatalf("mapped favorite show = %#v", show)
	}
	var seriesRequest *recordedRequest
	for index := range fake.requests {
		request := &fake.requests[index]
		if request.Query.Get("IncludeItemTypes") == "Series" && request.Query.Get("Fields") != "" {
			seriesRequest = request
			break
		}
	}
	if seriesRequest == nil {
		t.Fatal("no favorite series item request recorded")
	}
	for key, want := range map[string]string{
		"ParentId":         "",
		"Recursive":        "true",
		"IncludeItemTypes": "Series",
		"Filters":          "IsFavorite,IsUnplayed",
		"Limit":            "120",
		"StartIndex":       "10",
		"searchTerm":       "found",
	} {
		if got := seriesRequest.Query.Get(key); got != want {
			t.Fatalf("favorite series query %s = %q, want %q (query=%v)", key, got, want, seriesRequest.Query)
		}
	}
	fake.mu.Lock()
	seasonsHits := fake.seasonsHits
	fake.mu.Unlock()
	if seasonsHits != 0 {
		t.Fatalf("favorite shows queried seasons %d times, want 0", seasonsHits)
	}

	season := 1
	episodesPage, err := service.Episodes(context.Background(), "acct", favoriteShowsID, "series-1", &season, "", 0, 0)
	if err != nil {
		t.Fatalf("Episodes: %v", err)
	}
	if episodesPage.Total != 2 || len(episodesPage.Items) != 2 {
		t.Fatalf("favorite episodes page = %#v", episodesPage)
	}
	episode := episodesPage.Items[0]
	if episode.ID != "ep-1-1" || episode.Show != "series-1" || episode.Season != 1 || episode.Episode != 1 ||
		episode.LibraryID != favoriteShowsID || episode.Progress == nil || episode.Progress.LibraryID != favoriteShowsID {
		t.Fatalf("mapped favorite episode = %#v", episode)
	}
	if !strings.Contains(episode.ArtworkURL, "/api/video-artwork/"+favoriteShowsID+"/ep-1-1") {
		t.Fatalf("favorite episode artwork = %q", episode.ArtworkURL)
	}
	if _, err := service.Shows(context.Background(), "acct", favoriteMoviesID, "", "", 10, 0); err != ErrNotFound {
		t.Fatalf("Shows on favorite movies error = %v, want ErrNotFound", err)
	}
}

func TestFavoriteLibrariesResolveArtworkProgressAndPlayback(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	ctx := context.Background()

	// Artwork resolves a synthetic favorite library and keeps the item id.
	artFake := newCatalogueFake(t)
	views := []View{{ID: "view-movies", Name: "Movies", CollectionType: "movies", Count: 1}}
	artService, artStore, artConnectionID := seedCatalogueService(t, artFake, views, time.Now())
	if _, err := artStore.SetViews("acct", artConnectionID, views, 1, 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	favoriteMoviesID := LibraryID(artConnectionID, FavoriteMoviesViewID)
	artwork, err := artService.Artwork(ctx, "acct", favoriteMoviesID, "movie-1", "poster")
	if err != nil {
		t.Fatalf("Artwork: %v", err)
	}
	if string(artwork.Data) != "fake-image-bytes" || artwork.ContentType != "image/jpeg" {
		t.Fatalf("artwork = %#v", artwork)
	}
	artFake.mu.Lock()
	artRequests := append([]recordedRequest(nil), artFake.artworkRequests...)
	artFake.mu.Unlock()
	if len(artRequests) != 1 || artRequests[0].Path != "/Items/movie-1/Images/Primary" ||
		headerValue(artRequests[0].Header.Get("X-Emby-Authorization"), "Token") != artFake.token {
		t.Fatalf("artwork requests = %#v", artRequests)
	}

	// Progress GET/PUT resolve a synthetic favorite library for the item id.
	progressFake := newProgressFake(t)
	progressFake.addItem(progressFakeItem{
		ID: "episode-1", Etag: "etag-episode", MediaSourceID: "source-1",
		RunTimeTicks: 100 * 10_000_000, PositionTicks: 30 * 10_000_000,
	})
	progressService, progressStore, progressConnectionID, _, _ := newProgressTestService(t, progressFake, Options{})
	if _, err := progressStore.SetViews("acct", progressConnectionID, []View{
		{ID: "view-tv", Name: "TV", CollectionType: "tvshows", Count: 1},
	}, 0, 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	favoriteShowsID := LibraryID(progressConnectionID, FavoriteShowsViewID)
	progress, err := progressService.GetProgress(ctx, "acct", favoriteShowsID, "episode-1")
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if progress.PositionSeconds != 30 || progress.DurationSeconds != 100 {
		t.Fatalf("favorite progress = %#v", progress)
	}
	saved, err := progressService.SaveProgress(ctx, "acct", favoriteShowsID, "episode-1", ProgressInput{
		PositionSeconds: 45, DurationSeconds: 100,
	})
	if err != nil {
		t.Fatalf("SaveProgress: %v", err)
	}
	if saved.PositionSeconds != 45 {
		t.Fatalf("saved favorite progress = %#v", saved)
	}

	// Playback: opening a favorite show's episode resolves the synthetic
	// library through Playlist, direct stream and subtitles.
	playbackFake := newPlaybackFake(t)
	playbackService, playbackStore, _, playbackConnectionID := seedPlaybackService(t, playbackFake, Options{})
	if _, err := playbackStore.SetViews("acct", playbackConnectionID, []View{
		{ID: "view-tv", Name: "TV", CollectionType: "tvshows", Count: 1},
	}, 0, 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	playbackFavoriteShowsID := LibraryID(playbackConnectionID, FavoriteShowsViewID)
	started, err := playbackService.StartPlaylist(ctx, "acct", playbackFavoriteShowsID, "episode-1", 1, "high", "", false)
	if err != nil {
		t.Fatalf("StartPlaylist favorite episode: %v", err)
	}
	if started.PlaybackID == "" || len(started.Data) == 0 {
		t.Fatalf("favorite playlist = %#v", started)
	}
	stream, err := playbackService.OpenDirectStream(ctx, "acct", playbackFavoriteShowsID, "episode-1", "", http.MethodGet, "", "")
	if err != nil {
		t.Fatalf("OpenDirectStream favorite episode: %v", err)
	}
	body, _ := io.ReadAll(stream.Body)
	if stream.StatusCode != http.StatusOK || len(body) == 0 {
		t.Fatalf("favorite direct stream = %d %q", stream.StatusCode, body)
	}
	stream.Close()
	subtitle, err := playbackService.Subtitle(ctx, "acct", playbackFavoriteShowsID, "episode-1", 2)
	if err != nil {
		t.Fatalf("Subtitle favorite episode: %v", err)
	}
	if !strings.HasPrefix(string(subtitle), "WEBVTT") {
		t.Fatalf("favorite subtitle = %q", subtitle)
	}
}

func TestFavoriteLibraryUpstreamAuthMapsLikeNormalViews(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	fake.favoriteMovies = 1
	fake.favoriteShows = 1
	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(store)
	summary, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "password")
	if err != nil {
		t.Fatalf("AddPassword: %v", err)
	}
	favoriteMoviesID := LibraryID(summary.ID, FavoriteMoviesViewID)
	favShowsID := LibraryID(summary.ID, FavoriteShowsViewID)

	fake.itemHandler = func(query url.Values) (int, any) {
		return http.StatusUnauthorized, nil
	}
	if _, err := service.Movies(context.Background(), "acct", favoriteMoviesID, "", "", 10, 0); !errors.Is(err, ErrReauth) {
		t.Fatalf("favorite movies 401 error = %v, want ErrReauth", err)
	}
	record, _ := store.Get("acct", summary.ID)
	if !record.NeedsReauth {
		t.Fatal("favorite 401 did not persist needs_reauth")
	}
	before := len(fake.requests)
	if _, err := service.Shows(context.Background(), "acct", favShowsID, "", "", 10, 0); !errors.Is(err, ErrReauth) {
		t.Fatalf("favorite shows on needs_reauth error = %v, want ErrReauth", err)
	}
	if _, err := service.Artwork(context.Background(), "acct", favoriteMoviesID, "movie-1", "poster"); !errors.Is(err, ErrReauth) {
		t.Fatalf("favorite artwork on needs_reauth error = %v, want ErrReauth", err)
	}
	if _, err := service.GetProgress(context.Background(), "acct", favShowsID, "episode-1"); !errors.Is(err, ErrReauth) {
		t.Fatalf("favorite progress on needs_reauth error = %v, want ErrReauth", err)
	}
	if len(fake.requests) != before {
		t.Fatalf("needs_reauth favorite requests reached upstream: %d -> %d", before, len(fake.requests))
	}
}
