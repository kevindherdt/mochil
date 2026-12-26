package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"mochil/internal/jellyfinsource"
)

func subtitleSourceFixture() []any {
	text := true
	return []any{
		map[string]any{
			"Id": "ms-movie-first",
			"MediaStreams": []any{
				map[string]any{"Index": 0, "Type": "Video", "Codec": "h264"},
				map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "IsDefault": true},
				map[string]any{
					"Index": 2, "Type": "Subtitle", "Codec": "subrip", "Language": "eng",
					"IsTextSubtitleStream": &text, "DeliveryMethod": "ExternalStream", "SupportsExternalStream": &text,
				},
			},
		},
		map[string]any{
			"Id": "ms-movie-second",
			"MediaStreams": []any{
				map[string]any{"Index": 0, "Type": "Video", "Codec": "h264"},
				map[string]any{"Index": 1, "Type": "Audio", "Codec": "flac", "IsDefault": true},
				map[string]any{
					"Index": 4, "Type": "Subtitle", "Codec": "subrip", "Language": "fra",
					"IsTextSubtitleStream": &text, "DeliveryMethod": "ExternalStream", "SupportsExternalStream": &text,
				},
			},
		},
	}
}

func TestJellyfinSubtitleHTTPUsesChosenSourceVersion(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	fake.itemSources = subtitleSourceFixture()
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	escapedMovies := url.PathEscape(moviesLibrary)

	second := webPlaybackDo(handler, http.MethodGet,
		"/api/video-subtitles/"+escapedMovies+"/movie-1/4.vtt?source=ms-movie-second", "", nil)
	if second.Code != http.StatusOK {
		t.Fatalf("second version subtitle = %d %s", second.Code, second.Body.String())
	}
	requests := fake.snapshot("subtitle")
	if len(requests) != 1 || requests[0].Path != "/Videos/movie-1/ms-movie-second/Subtitles/4/Stream.vtt" {
		t.Fatalf("second version subtitle requests = %#v", requests)
	}

	legacy := webPlaybackDo(handler, http.MethodGet,
		"/api/video-subtitles/"+escapedMovies+"/movie-1/2.vtt", "", nil)
	if legacy.Code != http.StatusOK {
		t.Fatalf("legacy subtitle = %d %s", legacy.Code, legacy.Body.String())
	}
	requests = fake.snapshot("subtitle")
	if len(requests) != 2 || requests[1].Path != "/Videos/movie-1/ms-movie-first/Subtitles/2/Stream.vtt" {
		t.Fatalf("legacy subtitle requests = %#v", requests)
	}
}

func TestJellyfinItemDetailWithSourceReturnsThatVersionsStreams(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 1},
	}
	fake.itemDetailHandler = func(itemID string, query url.Values) (int, any) {
		if itemID != "movie-versions" {
			return http.StatusNotFound, nil
		}
		item := webItemJSON(itemID, "Overdrive", map[string]any{"Type": "Movie"})
		item["MediaSources"] = subtitleSourceFixture()
		return http.StatusOK, item
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"

	response := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(moviesLibrary)+"&item=movie-versions&source=ms-movie-second", "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("item detail with source = %d %s", response.Code, response.Body.String())
	}
	var items []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %#v", items)
	}
	subtitles, _ := items[0]["subtitle_streams"].([]any)
	if len(subtitles) != 1 || subtitles[0].(map[string]any)["index"] != float64(4) {
		t.Fatalf("chosen version subtitle_streams = %#v", items[0]["subtitle_streams"])
	}
	audio, _ := items[0]["audio_streams"].([]any)
	if len(audio) != 1 || audio[0].(map[string]any)["codec"] != "flac" {
		t.Fatalf("chosen version audio_streams = %#v", items[0]["audio_streams"])
	}

	legacy := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(moviesLibrary)+"&item=movie-versions", "", nil)
	if legacy.Code != http.StatusOK {
		t.Fatalf("item detail without source = %d %s", legacy.Code, legacy.Body.String())
	}
	var defaultItems []map[string]any
	if err := json.Unmarshal(legacy.Body.Bytes(), &defaultItems); err != nil {
		t.Fatal(err)
	}
	defaultSubtitles, _ := defaultItems[0]["subtitle_streams"].([]any)
	if len(defaultSubtitles) != 1 || defaultSubtitles[0].(map[string]any)["index"] != float64(2) {
		t.Fatalf("default version subtitle_streams = %#v", defaultItems[0]["subtitle_streams"])
	}
}

func TestJellyfinFailedSubtitleLogsOneSafeWarning(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	fake.itemSources = subtitleSourceFixture()
	fake.subtitleStatus = http.StatusInternalServerError
	handler, logs, connectionID := newLoggedJellyfinPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	escapedMovies := url.PathEscape(moviesLibrary)
	path := "/api/video-subtitles/" + escapedMovies + "/movie-1/2.vtt?source=ms-movie-first&api_key=secret-sub-token&Account=alice"

	failed := webPlaybackDo(handler, http.MethodGet, path, "", nil)
	if failed.Code == http.StatusOK {
		t.Fatalf("failed subtitle returned %d %s", failed.Code, failed.Body.String())
	}
	logText := logs.String()
	if strings.Count(logText, "jellyfin stream failed") != 1 {
		t.Fatalf("failed subtitle log count = %d, logs:\n%s", strings.Count(logText, "jellyfin stream failed"), logText)
	}
	for _, want := range []string{
		"level=WARN",
		"kind=subtitle",
		"library_id=" + moviesLibrary,
		"item_id=movie-1",
		"track=2",
		"status=" + fmt.Sprint(jellyfinPlaybackErrorStatus(jellyfinsource.ErrUnreachable)),
		"error_class=unreachable",
	} {
		if !strings.Contains(logText, want) {
			t.Fatalf("failed subtitle log missing %q: %s", want, logText)
		}
	}
	for _, forbidden := range []string{
		fake.token, fake.server.URL, "127.0.0.1", "secret-sub-token", "api_key", "alice", "jellyfin-password",
	} {
		if strings.Contains(logText, forbidden) {
			t.Fatalf("failed subtitle log leaked %q: %s", forbidden, logText)
		}
	}
	for attempt := 0; attempt < 3; attempt++ {
		_ = webPlaybackDo(handler, http.MethodGet, path, "", nil)
	}
	if count := strings.Count(logs.String(), "jellyfin stream failed"); count != 1 {
		t.Fatalf("repeated failed subtitles logged %d warnings, want 1:\n%s", count, logs.String())
	}
}
