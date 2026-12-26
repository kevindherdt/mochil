package jellyfinsource

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func aioDetailItem(id, name, itemType string, extra map[string]any) map[string]any {
	text := true
	image := false
	item := map[string]any{
		"Id":             id,
		"Name":           name,
		"Type":           itemType,
		"Etag":           "etag-" + id,
		"Overview":       name + " overview",
		"ProductionYear": 2024,
		"RunTimeTicks":   int64(5400 * 10_000_000),
		"ImageTags":      map[string]any{"Primary": "primary-" + id},
		"BackdropImageTags": []any{
			"backdrop-" + id,
		},
		"UserData": map[string]any{
			"PlaybackPositionTicks": int64(120 * 10_000_000),
			"Played":                false,
			"IsFavorite":            true,
		},
		"MediaSources": []any{
			map[string]any{
				"Id":        "ms-" + id + "-a",
				"Container": "mp4",
				"MediaStreams": []any{
					map[string]any{"Index": 0, "Type": "Video", "Codec": "h264", "Width": 1920, "Height": 1080},
					map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "Channels": 2, "Language": "eng", "Title": "English"},
					map[string]any{"Index": 2, "Type": "Audio", "Codec": "ac3", "Channels": 6, "Language": "jpn", "DisplayTitle": "Japanese 5.1", "IsDefault": true},
					map[string]any{"Index": 3, "Type": "Subtitle", "Codec": "srt", "Language": "eng", "Title": "English", "IsTextSubtitleStream": text},
					map[string]any{"Index": 4, "Type": "Subtitle", "Codec": "pgssub", "IsTextSubtitleStream": image},
				},
			},
			map[string]any{
				"Id":        "ms-" + id + "-b",
				"Container": "mkv",
				"MediaStreams": []any{
					map[string]any{"Index": 0, "Type": "Video", "Codec": "hevc"},
					map[string]any{"Index": 1, "Type": "Audio", "Codec": "flac", "IsDefault": true},
					map[string]any{"Index": 2, "Type": "Audio", "Codec": "aac"},
				},
			},
		},
	}
	for key, value := range extra {
		item[key] = value
	}
	return item
}

func TestJellyfinItemLookupMapsDetailRejectsWrongKindAndUnknown(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	views := []View{
		{ID: "view-movies", Name: "Movies", CollectionType: "movies", Count: 1},
		{ID: "view-tv", Name: "TV", CollectionType: "tvshows", Count: 1},
	}
	fake.detailHandler = func(itemID string, query url.Values) (int, any) {
		switch itemID {
		case "aio-movie":
			return http.StatusOK, aioDetailItem(itemID, "AIO Movie", "Movie", nil)
		case "aio-episode":
			return http.StatusOK, aioDetailItem(itemID, "Episode Two", "Episode", map[string]any{
				"SeriesId":          "series-1",
				"SeriesName":        "Foundation",
				"ParentIndexNumber": 1,
				"IndexNumber":       2,
			})
		case "mismatched":
			return http.StatusOK, aioDetailItem("other-id", "Other", "Movie", nil)
		case "broken-type":
			return http.StatusOK, map[string]any{"Id": "broken-type", "Name": "Broken", "Type": "Folder"}
		default:
			return http.StatusNotFound, nil
		}
	}
	service, store, connectionID := seedCatalogueService(t, fake, views, time.Now())
	if _, err := store.SetViews("acct", connectionID, views, 1, 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	moviesID := LibraryID(connectionID, "view-movies")
	tvID := LibraryID(connectionID, "view-tv")
	favoriteMoviesID := LibraryID(connectionID, FavoriteMoviesViewID)
	favoriteShowsID := LibraryID(connectionID, FavoriteShowsViewID)

	movie, err := service.Item(context.Background(), "acct", moviesID, "aio-movie")
	if err != nil {
		t.Fatalf("movie item lookup: %v", err)
	}
	if movie.ID != "aio-movie" || movie.LibraryID != moviesID || movie.Title != "AIO Movie" ||
		movie.Container != "mp4" || movie.Duration != 5400 || movie.Revision != "etag-aio-movie" ||
		movie.Year != 2024 || movie.Overview != "AIO Movie overview" || !movie.Favorite {
		t.Fatalf("mapped movie = %#v", movie)
	}
	if len(movie.Video) != 1 || movie.Video[0].Index != 0 || movie.Video[0].Height != 1080 {
		t.Fatalf("movie video streams = %#v", movie.Video)
	}
	if len(movie.Audio) != 2 || movie.Audio[0].Index != 1 || movie.Audio[0].Default ||
		movie.Audio[1].Index != 2 || !movie.Audio[1].Default || movie.Audio[1].Language != "jpn" {
		t.Fatalf("movie audio streams = %#v", movie.Audio)
	}
	if movie.DefaultAudioIndex() != 2 {
		t.Fatalf("movie default audio index = %d, want 2", movie.DefaultAudioIndex())
	}
	if len(movie.Subtitles) != 1 || movie.Subtitles[0].Index != 3 || !movie.Subtitles[0].Text {
		t.Fatalf("movie subtitles = %#v", movie.Subtitles)
	}
	if movie.Progress == nil || movie.Progress.Position != 120 || movie.Progress.Duration != 5400 || movie.Progress.Finished {
		t.Fatalf("movie progress = %#v", movie.Progress)
	}
	var detailRequest *recordedRequest
	for index := range fake.requests {
		request := &fake.requests[index]
		if request.Path == "/Users/"+fake.userID+"/Items/aio-movie" {
			detailRequest = request
			break
		}
	}
	if detailRequest == nil {
		t.Fatal("missing detail upstream request")
	}
	for _, field := range []string{"MediaSources", "RunTimeTicks", "Etag", "UserData", "SeriesInfo", "ParentIndexNumber", "IndexNumber"} {
		if !strings.Contains(detailRequest.Query.Get("Fields"), field) {
			t.Fatalf("detail Fields %q lacks %q", detailRequest.Query.Get("Fields"), field)
		}
	}
	if detailRequest.Query.Get("api_key") != "" || detailRequest.Query.Get("Token") != "" ||
		!strings.Contains(detailRequest.Header.Get("X-Emby-Authorization"), `Token="`+fake.token+`"`) {
		t.Fatalf("detail request auth = header=%q query=%v", detailRequest.Header.Get("X-Emby-Authorization"), detailRequest.Query)
	}

	episode, err := service.Item(context.Background(), "acct", tvID, "aio-episode")
	if err != nil {
		t.Fatalf("tv episode item lookup: %v", err)
	}
	if episode.ID != "aio-episode" || episode.Show != "series-1" || episode.Season != 1 || episode.Episode != 2 ||
		episode.EpisodeTitle != "Episode Two" || episode.Container != "mp4" || episode.DefaultAudioIndex() != 2 {
		t.Fatalf("mapped tv episode = %#v", episode)
	}

	favoriteEpisode, err := service.Item(context.Background(), "acct", favoriteShowsID, "aio-episode")
	if err != nil {
		t.Fatalf("favorites-shows episode item lookup: %v", err)
	}
	if favoriteEpisode.ID != "aio-episode" || favoriteEpisode.LibraryID != favoriteShowsID ||
		favoriteEpisode.Show != "series-1" || favoriteEpisode.Season != 1 || favoriteEpisode.Episode != 2 ||
		favoriteEpisode.DefaultAudioIndex() != 2 || !favoriteEpisode.Favorite {
		t.Fatalf("mapped favorite episode = %#v", favoriteEpisode)
	}

	favoriteMovie, err := service.Item(context.Background(), "acct", favoriteMoviesID, "aio-movie")
	if err != nil {
		t.Fatalf("favorites-movies movie item lookup: %v", err)
	}
	if favoriteMovie.ID != "aio-movie" || favoriteMovie.LibraryID != favoriteMoviesID || favoriteMovie.DefaultAudioIndex() != 2 {
		t.Fatalf("mapped favorite movie = %#v", favoriteMovie)
	}

	for _, tc := range []struct {
		name, library, item string
	}{
		{"episode in movies", moviesID, "aio-episode"},
		{"movie in tv", tvID, "aio-movie"},
		{"movie in favorite shows", favoriteShowsID, "aio-movie"},
		{"episode in favorite movies", favoriteMoviesID, "aio-episode"},
		{"unknown id", moviesID, "unknown-id"},
		{"mismatched id", moviesID, "mismatched"},
		{"unsupported type", moviesID, "broken-type"},
	} {
		if _, err := service.Item(context.Background(), "acct", tc.library, tc.item); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s error = %v, want ErrNotFound", tc.name, err)
		}
	}
	beforeInvalid := len(fake.requests)
	if _, err := service.Item(context.Background(), "acct", moviesID, "bad/id"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("invalid id error = %v, want ErrNotFound", err)
	}
	if len(fake.requests) != beforeInvalid {
		t.Fatal("invalid item id reached Jellyfin")
	}

	t.Run("upstream_redirect_maps_to_redirect", func(t *testing.T) {
		fake := newCatalogueFake(t)
		fake.detailHandler = func(string, url.Values) (int, any) { return http.StatusFound, nil }
		service, _, connectionID := seedCatalogueService(t, fake, views, time.Now())
		if _, err := service.Item(context.Background(), "acct", LibraryID(connectionID, "view-movies"), "aio-movie"); !errors.Is(err, ErrRedirect) {
			t.Fatalf("redirect error = %v, want ErrRedirect", err)
		}
	})
	t.Run("upstream_auth_maps_to_reauth", func(t *testing.T) {
		fake := newCatalogueFake(t)
		fake.detailHandler = func(string, url.Values) (int, any) { return http.StatusUnauthorized, nil }
		service, store, connectionID := seedCatalogueService(t, fake, views, time.Now())
		libraryID := LibraryID(connectionID, "view-movies")
		if _, err := service.Item(context.Background(), "acct", libraryID, "aio-movie"); !errors.Is(err, ErrReauth) {
			t.Fatalf("auth error = %v, want ErrReauth", err)
		}
		connection, _ := store.Get("acct", connectionID)
		if !connection.NeedsReauth {
			t.Fatal("auth failure did not set needs_reauth")
		}
		before := len(fake.requests)
		if _, err := service.Item(context.Background(), "acct", libraryID, "aio-movie"); !errors.Is(err, ErrReauth) {
			t.Fatalf("second auth error = %v, want ErrReauth", err)
		}
		if len(fake.requests) != before {
			t.Fatal("needs_reauth item lookup still called Jellyfin")
		}
	})
}

func aioPlaybackSources(defaultAudio bool) []any {
	audioOne := map[string]any{"Index": 1, "Type": "Audio", "Codec": "ac3", "Channels": 6, "Language": "eng", "Title": "English"}
	audioTwo := map[string]any{"Index": 2, "Type": "Audio", "Codec": "aac", "Channels": 2, "Language": "jpn", "Title": "Japanese"}
	if defaultAudio {
		audioTwo["IsDefault"] = true
	}
	return []any{map[string]any{
		"Id":                  "ms-aio",
		"Container":           "mkv",
		"RunTimeTicks":        int64(120 * ticksPerSecond),
		"SupportsDirectPlay":  true,
		"SupportsTranscoding": false,
		"TranscodingUrl":      "",
		"MediaStreams": []any{
			map[string]any{"Index": 0, "Type": "Video", "Codec": "hevc", "Width": 1920, "Height": 1080},
			audioOne,
			audioTwo,
		},
	}}
}

func TestJellyfinDirectOnlyPlaybackFallsBackToMissingAudioIndex(t *testing.T) {
	t.Run("requested_default_index", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.directOnly = true
		fake.directSources = aioPlaybackSources(true)
		encoder := newFakeEncoder(t, false)
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})
		started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-aio", 2, "high", "", false)
		if err != nil {
			t.Fatalf("start playlist: %v", err)
		}
		prefix := "/api/video-hls/" + url.PathEscape(libraryID) + "/movie-aio/2/high/p/" + started.PlaybackID + "/"
		if !strings.Contains(string(started.Data), prefix) {
			t.Fatalf("playlist lacks prefix %q: %s", prefix, started.Data)
		}
		argv := strings.Join(encoder.args(t), " ")
		if !strings.Contains(argv, "-map 0:2") {
			t.Fatalf("ffmpeg argv did not map requested audio index 2: %s", argv)
		}
		matches := remoteSegmentRoute.FindAllStringSubmatch(string(started.Data), -1)
		if len(matches) == 0 {
			t.Fatalf("playlist has no segment routes: %s", started.Data)
		}
		segment, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-aio", "", 2, "high", started.PlaybackID, matches[0][2], "ts", "", "")
		if err != nil {
			t.Fatalf("open segment: %v", err)
		}
		_ = segment.Body.Close()
		pid := encoder.waitPid(t)
		if err := service.StopPlayback("acct", libraryID, "movie-aio", "", 2, "high"); err != nil {
			t.Fatalf("stop playback: %v", err)
		}
		waitProcessGone(t, pid)
	})

	t.Run("missing_index_uses_default_stream", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.directOnly = true
		fake.directSources = aioPlaybackSources(true)
		encoder := newFakeEncoder(t, false)
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})
		started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-aio", 0, "high", "", false)
		if err != nil {
			t.Fatalf("start playlist with missing index: %v", err)
		}
		prefix := "/api/video-hls/" + url.PathEscape(libraryID) + "/movie-aio/0/high/p/" + started.PlaybackID + "/"
		if !strings.Contains(string(started.Data), prefix) {
			t.Fatalf("playlist lacks requested-index prefix %q: %s", prefix, started.Data)
		}
		argv := strings.Join(encoder.args(t), " ")
		if !strings.Contains(argv, "-map 0:2") {
			t.Fatalf("fallback did not map default audio index 2: %s", argv)
		}
		matches := remoteSegmentRoute.FindAllStringSubmatch(string(started.Data), -1)
		if len(matches) == 0 {
			t.Fatalf("playlist has no segment routes: %s", started.Data)
		}
		segment, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-aio", "", 0, "high", started.PlaybackID, matches[0][2], "ts", "", "")
		if err != nil {
			t.Fatalf("open fallback segment: %v", err)
		}
		_ = segment.Body.Close()
		pid := encoder.waitPid(t)
		if err := service.StopPlayback("acct", libraryID, "movie-aio", "", 0, "high"); err != nil {
			t.Fatalf("stop playback: %v", err)
		}
		waitProcessGone(t, pid)
	})

	t.Run("missing_index_without_default_uses_first_stream", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.directOnly = true
		fake.directSources = aioPlaybackSources(false)
		encoder := newFakeEncoder(t, false)
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})
		if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-aio", 0, "high", "", false); err != nil {
			t.Fatalf("start playlist without default audio: %v", err)
		}
		argv := strings.Join(encoder.args(t), " ")
		if !strings.Contains(argv, "-map 0:1") {
			t.Fatalf("fallback did not map first audio index 1: %s", argv)
		}
		pid := encoder.waitPid(t)
		if err := service.StopPlayback("acct", libraryID, "movie-aio", "", 0, "high"); err != nil {
			t.Fatalf("stop playback: %v", err)
		}
		waitProcessGone(t, pid)
	})

	t.Run("negative_index_rejected", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.directOnly = true
		fake.directSources = aioPlaybackSources(true)
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
		if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-aio", -1, "high", "", false); !errors.Is(err, ErrNotFound) {
			t.Fatalf("negative index error = %v, want ErrNotFound", err)
		}
		fake.mu.Lock()
		hits := fake.playbackInfoHits
		fake.mu.Unlock()
		if hits != 0 {
			t.Fatalf("negative index reached PlaybackInfo %d times", hits)
		}
	})
}
