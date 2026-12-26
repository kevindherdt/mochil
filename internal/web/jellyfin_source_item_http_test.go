package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func webAIOItemJSON(id, name, itemType string, extra map[string]any) map[string]any {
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
					map[string]any{"Index": 3, "Type": "Subtitle", "Codec": "srt", "Language": "eng", "Title": "English", "IsTextSubtitleStream": true},
					map[string]any{"Index": 4, "Type": "Subtitle", "Codec": "pgssub", "IsTextSubtitleStream": false},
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

func TestJellyfinSourceItemLookupAIOStreamsShape(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.favoriteMovies = 1
	fake.favoriteShows = 1
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 1},
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 1},
	}
	fake.itemHandler = func(query url.Values) (int, any) {
		if query.Get("IncludeItemTypes") != "Movie" || query.Get("Filters") != "" {
			return 200, map[string]any{"Items": []any{}, "TotalRecordCount": 0}
		}
		// Mimic an AIOStreams bridge: list Items omit MediaSources even with
		// Fields=MediaSources, so the list payload has no audio streams.
		listItem := webItemJSON("list-movie", "List Movie", nil)
		delete(listItem, "MediaSources")
		return 200, map[string]any{"Items": []any{listItem}, "TotalRecordCount": 1}
	}
	fake.itemDetailHandler = func(itemID string, query url.Values) (int, any) {
		switch itemID {
		case "aio-movie":
			return http.StatusOK, webAIOItemJSON(itemID, "AIO Movie", "Movie", nil)
		case "aio-episode":
			return http.StatusOK, webAIOItemJSON(itemID, "Episode Two", "Episode", map[string]any{
				"SeriesId":          "series-1",
				"SeriesName":        "Foundation",
				"ParentIndexNumber": 1,
				"IndexNumber":       2,
			})
		case "hidden-id":
			return http.StatusOK, webAIOItemJSON("other-id", "Hidden", "Movie", nil)
		default:
			return http.StatusNotFound, nil
		}
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	tvLibrary := "jellyfin-srv:" + connectionID + ":view-tv"
	favoriteMovies := "jellyfin-srv:" + connectionID + ":favorites-movies"
	favoriteShows := "jellyfin-srv:" + connectionID + ":favorites-shows"

	// The list shape still lacks streams and therefore falls back to audio
	// index 0; the detail lookup below carries the real streams/index.
	listResponse := jellyfinAPIRequest(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(moviesLibrary)+"&limit=10", "", nil)
	if listResponse.Code != http.StatusOK || listResponse.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("list movies = %d total=%q %s", listResponse.Code, listResponse.Header().Get("X-Total-Count"), listResponse.Body.String())
	}
	var listItems []map[string]any
	if err := json.Unmarshal(listResponse.Body.Bytes(), &listItems); err != nil {
		t.Fatal(err)
	}
	if len(listItems) != 1 || listItems[0]["hls_url"] != "/api/video-hls/"+moviesLibrary+"/list-movie/0/index.m3u8" {
		t.Fatalf("list movie = %#v", listItems)
	}

	movieResponse := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(moviesLibrary)+"&item=aio-movie", "", nil)
	if movieResponse.Code != http.StatusOK || movieResponse.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("movie item = %d total=%q %s", movieResponse.Code, movieResponse.Header().Get("X-Total-Count"), movieResponse.Body.String())
	}
	for _, forbidden := range []string{fake.server.URL, fake.token, "api_key", "Token="} {
		if strings.Contains(movieResponse.Body.String(), forbidden) {
			t.Fatalf("movie item leaked %q: %s", forbidden, movieResponse.Body.String())
		}
	}
	var movieItems []map[string]any
	if err := json.Unmarshal(movieResponse.Body.Bytes(), &movieItems); err != nil {
		t.Fatal(err)
	}
	if len(movieItems) != 1 {
		t.Fatalf("movie items = %#v", movieItems)
	}
	movie := movieItems[0]
	if movie["id"] != "aio-movie" || movie["library_id"] != moviesLibrary || movie["title"] != "AIO Movie" ||
		movie["year"] != float64(2024) || movie["overview"] != "AIO Movie overview" ||
		movie["duration_seconds"] != float64(5400) || movie["container"] != "mp4" ||
		movie["revision"] != "etag-aio-movie" || movie["library_kind"] != "movies" ||
		movie["library_name"] != "Movies" {
		t.Fatalf("mapped movie = %#v", movie)
	}
	if movie["hls_url"] != "/api/video-hls/"+moviesLibrary+"/aio-movie/2/index.m3u8" {
		t.Fatalf("movie hls_url = %#v", movie["hls_url"])
	}
	audioStreams, _ := movie["audio_streams"].([]any)
	if len(audioStreams) != 2 {
		t.Fatalf("movie audio_streams = %#v", movie["audio_streams"])
	}
	secondAudio, _ := audioStreams[1].(map[string]any)
	if audioStreams[0].(map[string]any)["index"] != float64(1) ||
		secondAudio["index"] != float64(2) || secondAudio["default"] != true || secondAudio["language"] != "jpn" {
		t.Fatalf("movie audio streams = %#v", audioStreams)
	}
	videoStreams, _ := movie["video_streams"].([]any)
	if len(videoStreams) != 1 || videoStreams[0].(map[string]any)["height"] != float64(1080) {
		t.Fatalf("movie video_streams = %#v", movie["video_streams"])
	}
	subtitles, _ := movie["subtitle_streams"].([]any)
	if len(subtitles) != 1 || subtitles[0].(map[string]any)["index"] != float64(3) ||
		subtitles[0].(map[string]any)["text"] != true {
		t.Fatalf("movie subtitle_streams = %#v", movie["subtitle_streams"])
	}
	progress, _ := movie["progress"].(map[string]any)
	if progress == nil || progress["position_seconds"] != float64(120) || progress["duration_seconds"] != float64(5400) {
		t.Fatalf("movie progress = %#v", movie["progress"])
	}
	if favorite, present := movie["favorite"]; !present || favorite != true {
		t.Fatalf("movie favorite = %#v present=%v", favorite, present)
	}
	var detailRequest *webCatalogueRequest
	for index := range fake.requests {
		request := &fake.requests[index]
		if request.Path == "/Users/"+fake.userID+"/Items/aio-movie" {
			detailRequest = request
			break
		}
	}
	if detailRequest == nil {
		t.Fatal("missing movie detail upstream request")
	}
	for _, field := range []string{"MediaSources", "RunTimeTicks", "Etag", "UserData", "SeriesInfo", "ParentIndexNumber", "IndexNumber"} {
		if !strings.Contains(detailRequest.Query.Get("Fields"), field) {
			t.Fatalf("detail Fields %q lacks %q", detailRequest.Query.Get("Fields"), field)
		}
	}
	if detailRequest.Query.Get("api_key") != "" || detailRequest.Query.Get("Token") != "" ||
		!strings.Contains(detailRequest.Header.Get("X-Emby-Authorization"), `Token="`+fake.token+`"`) {
		t.Fatalf("detail upstream auth = header=%q query=%v", detailRequest.Header.Get("X-Emby-Authorization"), detailRequest.Query)
	}

	episodeResponse := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(tvLibrary)+"&item=aio-episode", "", nil)
	if episodeResponse.Code != http.StatusOK || episodeResponse.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("tv episode item = %d total=%q %s", episodeResponse.Code, episodeResponse.Header().Get("X-Total-Count"), episodeResponse.Body.String())
	}
	var episodeItems []map[string]any
	if err := json.Unmarshal(episodeResponse.Body.Bytes(), &episodeItems); err != nil {
		t.Fatal(err)
	}
	if len(episodeItems) != 1 {
		t.Fatalf("tv episode items = %#v", episodeItems)
	}
	episode := episodeItems[0]
	if episode["id"] != "aio-episode" || episode["title"] != "Episode Two" || episode["episode_title"] != "Episode Two" ||
		episode["show"] != "series-1" || episode["season"] != float64(1) || episode["episode"] != float64(2) ||
		episode["library_id"] != tvLibrary || episode["library_kind"] != "tv" ||
		episode["hls_url"] != "/api/video-hls/"+tvLibrary+"/aio-episode/2/index.m3u8" {
		t.Fatalf("mapped tv episode = %#v", episode)
	}
	if streams, _ := episode["audio_streams"].([]any); len(streams) != 2 {
		t.Fatalf("tv episode audio_streams = %#v", episode["audio_streams"])
	}

	favoriteEpisodeResponse := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(favoriteShows)+"&item=aio-episode", "", nil)
	if favoriteEpisodeResponse.Code != http.StatusOK || favoriteEpisodeResponse.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("favorite episode item = %d total=%q %s", favoriteEpisodeResponse.Code, favoriteEpisodeResponse.Header().Get("X-Total-Count"), favoriteEpisodeResponse.Body.String())
	}
	var favoriteEpisodeItems []map[string]any
	if err := json.Unmarshal(favoriteEpisodeResponse.Body.Bytes(), &favoriteEpisodeItems); err != nil {
		t.Fatal(err)
	}
	if len(favoriteEpisodeItems) != 1 {
		t.Fatalf("favorite episode items = %#v", favoriteEpisodeItems)
	}
	favoriteEpisode := favoriteEpisodeItems[0]
	if favoriteEpisode["id"] != "aio-episode" || favoriteEpisode["show"] != "series-1" ||
		favoriteEpisode["library_id"] != favoriteShows || favoriteEpisode["library_kind"] != "tv" ||
		favoriteEpisode["library_name"] != "Favorite shows" ||
		favoriteEpisode["hls_url"] != "/api/video-hls/"+favoriteShows+"/aio-episode/2/index.m3u8" {
		t.Fatalf("mapped favorite episode = %#v", favoriteEpisode)
	}

	favoriteMovieResponse := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(favoriteMovies)+"&item=aio-movie", "", nil)
	if favoriteMovieResponse.Code != http.StatusOK ||
		!strings.Contains(favoriteMovieResponse.Body.String(), `"library_id":"`+favoriteMovies+`"`) {
		t.Fatalf("favorite movie item = %d %s", favoriteMovieResponse.Code, favoriteMovieResponse.Body.String())
	}

	for _, tc := range []struct {
		name, library, item string
	}{
		{"unknown movie", moviesLibrary, "unknown-id"},
		{"hidden id mismatch", moviesLibrary, "hidden-id"},
		{"episode in movies", moviesLibrary, "aio-episode"},
		{"movie in tv", tvLibrary, "aio-movie"},
		{"movie in favorite shows", favoriteShows, "aio-movie"},
		{"episode in favorite movies", favoriteMovies, "aio-episode"},
	} {
		response := jellyfinAPIRequest(handler, http.MethodGet,
			"/api/videos?library="+url.QueryEscape(tc.library)+"&item="+url.QueryEscape(tc.item), "", nil)
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s = %d %s, want 404", tc.name, response.Code, response.Body.String())
		}
	}
	beforeInvalid := len(fake.requests)
	invalid := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(moviesLibrary)+"&item=bad%2Fid", "", nil)
	if invalid.Code != http.StatusNotFound {
		t.Fatalf("invalid item id = %d %s, want 404", invalid.Code, invalid.Body.String())
	}
	if len(fake.requests) != beforeInvalid {
		t.Fatal("invalid item id reached Jellyfin")
	}
}
