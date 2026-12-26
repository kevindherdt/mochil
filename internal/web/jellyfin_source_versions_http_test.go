package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"mochil/internal/jellyfinsource"
)

func webVersionSources() []any {
	return []any{
		map[string]any{
			"Id":                  "src-qhd",
			"Name":                "✨ QHD\n🎬 Overdrive\n📦 1.36 GB\n🏷️ NFG",
			"Container":           "mp4",
			"RunTimeTicks":        int64(120 * 10_000_000),
			"SupportsDirectPlay":  true,
			"SupportsTranscoding": false,
			"TranscodingUrl":      "",
			"MediaStreams": []any{
				map[string]any{"Index": 0, "Type": "Video", "Codec": "h264", "Width": 2560, "Height": 1440},
				map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "Channels": 2, "Language": "eng", "IsDefault": true},
			},
		},
		map[string]any{
			"Id":                  "src-1080",
			"Name":                "1080p WEB-DL\n📦 2.10 GB",
			"Container":           "mp4",
			"RunTimeTicks":        int64(120 * 10_000_000),
			"SupportsDirectPlay":  true,
			"SupportsTranscoding": false,
			"TranscodingUrl":      "",
			"MediaStreams": []any{
				map[string]any{"Index": 0, "Type": "Video", "Codec": "h264", "Width": 1920, "Height": 1080},
				map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "Channels": 2, "Language": "eng", "IsDefault": true},
			},
		},
		map[string]any{
			"Id":                  "src-720",
			"Name":                "",
			"Container":           "mkv",
			"RunTimeTicks":        int64(120 * 10_000_000),
			"SupportsDirectPlay":  true,
			"SupportsTranscoding": false,
			"TranscodingUrl":      "",
			"MediaStreams": []any{
				map[string]any{"Index": 0, "Type": "Video", "Codec": "h264", "Width": 1280, "Height": 720},
				map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "Channels": 2, "Language": "eng", "IsDefault": true},
			},
		},
	}
}

func webVersionItemJSON(id string) map[string]any {
	item := webItemJSON(id, "Overdrive", nil)
	item["Type"] = "Movie"
	item["MediaSources"] = webVersionSources()
	return item
}

func TestJellyfinSourceItemDetailIncludesVersionsWithoutEmbeddingSourceInURLs(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 1},
	}
	fake.itemDetailHandler = func(itemID string, query url.Values) (int, any) {
		if itemID != "movie-versions" {
			return http.StatusNotFound, nil
		}
		return http.StatusOK, webVersionItemJSON(itemID)
	}
	fake.itemHandler = func(query url.Values) (int, any) {
		return http.StatusOK, map[string]any{
			"Items":            []any{webVersionItemJSON("movie-versions")},
			"TotalRecordCount": 1,
		}
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, false)
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"

	response := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(moviesLibrary)+"&item=movie-versions", "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("item detail = %d %s", response.Code, response.Body.String())
	}
	var items []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %#v", items)
	}
	detail := items[0]
	rawVersions, ok := detail["versions"].([]any)
	if !ok || len(rawVersions) != 3 {
		t.Fatalf("versions = %#v", detail["versions"])
	}
	want := []struct{ id, label string }{
		{"src-qhd", "✨ QHD · 🎬 Overdrive · 📦 1.36 GB · 🏷️ NFG"},
		{"src-1080", "1080p WEB-DL · 📦 2.10 GB"},
		{"src-720", "mkv"},
	}
	for index, expected := range want {
		version, _ := rawVersions[index].(map[string]any)
		if version["id"] != expected.id || version["label"] != expected.label {
			t.Fatalf("version[%d] = %#v, want %s / %q", index, rawVersions[index], expected.id, expected.label)
		}
	}
	hlsURL, _ := detail["hls_url"].(string)
	streamURL, _ := detail["stream_url"].(string)
	if !strings.HasPrefix(hlsURL, "/api/video-hls/"+moviesLibrary+"/movie-versions/") {
		t.Fatalf("hls_url = %q", hlsURL)
	}
	if strings.Contains(hlsURL, "source") || strings.Contains(streamURL, "source") {
		t.Fatalf("catalogue URL embedded source: hls=%q stream=%q", hlsURL, streamURL)
	}

	// The list payload keeps omitting versions; only the item detail offers
	// the picker.
	list := jellyfinAPIRequest(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(moviesLibrary), "", nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list = %d %s", list.Code, list.Body.String())
	}
	var listed []map[string]any
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 {
		t.Fatalf("listed = %#v", listed)
	}
	if _, present := listed[0]["versions"]; present {
		t.Fatalf("list payload carried versions: %#v", listed[0])
	}
}

func TestJellyfinSourceChosenVersionPlaybackHTTP(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	fake.directOnly = true
	fake.directSources = webVersionSources()
	fake.itemSources = webVersionSources()
	encoder := newDirectOnlyEncoder(t, false)
	handler, connectionID := newWebPlaybackHandlerWithHLS(t, fake, jellyfinsource.Options{}, encoder.hls)
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	escapedMovies := url.PathEscape(moviesLibrary)
	indexPath := "/api/video-hls/" + escapedMovies + "/movie-versions/1/index.m3u8?source=src-1080"

	master := webPlaybackDo(handler, http.MethodGet, indexPath, "", nil)
	if master.Code != http.StatusOK {
		t.Fatalf("chosen source playlist = %d %s", master.Code, master.Body.String())
	}
	playlist := master.Body.String()
	infoRequests := fake.snapshot("playbackinfo")
	if len(infoRequests) == 0 {
		t.Fatal("missing PlaybackInfo request")
	}
	var infoBody map[string]any
	if err := json.Unmarshal([]byte(infoRequests[len(infoRequests)-1].Body), &infoBody); err != nil {
		t.Fatal(err)
	}
	if infoBody["MediaSourceId"] != "src-1080" {
		t.Fatalf("PlaybackInfo MediaSourceId = %#v", infoBody["MediaSourceId"])
	}
	segmentPattern := regexp.MustCompile(`/api/video-hls/[^"\s]+\.ts\?source=src-1080`)
	routes := segmentPattern.FindAllString(playlist, -1)
	if len(routes) == 0 {
		t.Fatalf("playlist has no source-preserving segment routes: %s", playlist)
	}
	for _, request := range fake.snapshot("direct") {
		if request.Query.Get("MediaSourceId") != "src-1080" {
			t.Fatalf("direct request without chosen source: %#v", request)
		}
	}

	// The fallback encoder streams the chosen source through the loopback
	// proxy; wait for it to produce a segment before fetching one.
	args := encoder.waitArgs(t)
	proxyURL := directOnlyInputURL(t, args)
	proxyResponse, err := http.Get(proxyURL)
	if err != nil {
		t.Fatalf("fetch proxy: %v", err)
	}
	_, _ = io.ReadAll(proxyResponse.Body)
	proxyResponse.Body.Close()
	for _, request := range fake.snapshot("direct") {
		if request.Query.Get("MediaSourceId") != "src-1080" {
			t.Fatalf("proxy direct request without chosen source: %#v", request)
		}
	}
	segment := webPlaybackDo(handler, http.MethodGet, routes[0], "", map[string]string{"Range": "bytes=0-3"})
	if segment.Code != http.StatusPartialContent || segment.Body.String() != "fake" {
		t.Fatalf("chosen source segment = %d %q", segment.Code, segment.Body.String())
	}
	wrongSource := strings.Replace(routes[0], "?source=src-1080", "?source=src-qhd", 1)
	if mismatch := webPlaybackDo(handler, http.MethodGet, wrongSource, "", nil); mismatch.Code != http.StatusNotFound {
		t.Fatalf("mismatched source segment = %d %s, want 404", mismatch.Code, mismatch.Body.String())
	}

	// Unknown source is rejected through the playback error writer and never
	// starts a fallback stream or another version.
	directBefore := len(fake.snapshot("direct"))
	unknown := webPlaybackDo(handler, http.MethodGet, "/api/video-hls/"+escapedMovies+"/movie-versions/1/index.m3u8?source=missing-source", "", nil)
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown source = %d %s, want 404", unknown.Code, unknown.Body.String())
	}
	if len(fake.snapshot("direct")) != directBefore {
		t.Fatal("unknown source issued a direct stream request")
	}

	pid := encoder.waitPid(t)
	stop := webPlaybackDo(handler, http.MethodPost, indexPath, "", nil)
	if stop.Code != http.StatusNoContent {
		t.Fatalf("stop beacon = %d %s", stop.Code, stop.Body.String())
	}
	waitDirectOnlyProcessGone(t, pid)
	waitDirectOnly(t, 30*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
	if after := webPlaybackDo(handler, http.MethodGet, routes[0], "", nil); after.Code != http.StatusNotFound {
		t.Fatalf("segment after stop = %d %s, want 404", after.Code, after.Body.String())
	}
}

func TestJellyfinSourceDirectStreamCarriesChosenSourceAndAndroidMirror(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	fake.itemSources = webVersionSources()
	fake.itemType = "Movie"
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	escapedMovies := url.PathEscape(moviesLibrary)
	streamPath := "/videos/" + escapedMovies + "/movie-versions/stream.mp4"

	response := webPlaybackDo(handler, http.MethodGet, streamPath+"?source=src-1080", "", nil)
	if response.Code != http.StatusOK || response.Body.String() != "0123456789abcdefghij" {
		t.Fatalf("direct stream = %d %q", response.Code, response.Body.String())
	}
	direct := fake.snapshot("direct")
	if len(direct) != 1 || direct[0].Query.Get("MediaSourceId") != "src-1080" {
		t.Fatalf("direct requests = %#v", direct)
	}

	// No source keeps the legacy default: no MediaSourceId is forced.
	if plain := webPlaybackDo(handler, http.MethodGet, streamPath, "", nil); plain.Code != http.StatusOK {
		t.Fatalf("default direct stream = %d %s", plain.Code, plain.Body.String())
	}
	direct = fake.snapshot("direct")
	if len(direct) != 2 || direct[1].Query.Get("MediaSourceId") != "" {
		t.Fatalf("default direct request = %#v", direct)
	}

	// Unknown source is a 404 and makes no upstream direct-stream request.
	before := len(fake.snapshot("direct"))
	if unknown := webPlaybackDo(handler, http.MethodGet, streamPath+"?source=missing-source", "", nil); unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown direct source = %d %s, want 404", unknown.Code, unknown.Body.String())
	}
	if len(fake.snapshot("direct")) != before {
		t.Fatal("unknown direct source reached Jellyfin")
	}

	// The Android mirror forwards the same query param.
	managed, ok := handler.(*managedHandler)
	if !ok {
		t.Fatalf("handler type = %T", handler)
	}
	server, ok := managed.Handler.(*multiServer)
	if !ok {
		t.Fatalf("inner handler type = %T", managed.Handler)
	}
	token, _, err := server.androidDevices.issue("default", "Test phone")
	if err != nil {
		t.Fatal(err)
	}
	android := webPlaybackDo(handler, http.MethodGet,
		"/api/android/v1/video-stream/"+escapedMovies+"/movie-versions/stream.mp4?source=src-qhd", "",
		map[string]string{"Authorization": "Bearer " + token})
	if android.Code != http.StatusOK || android.Body.String() != "0123456789abcdefghij" {
		t.Fatalf("android direct stream = %d %q", android.Code, android.Body.String())
	}
	last := fake.snapshot("direct")
	if last[len(last)-1].Query.Get("MediaSourceId") != "src-qhd" {
		t.Fatalf("android direct request = %#v", last[len(last)-1])
	}
}
