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
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"mochil/internal/jellyfinsource"
	"mochil/internal/video"
)

type webPlaybackRequest struct {
	Method string
	Path   string
	Query  url.Values
	Header http.Header
	Body   string
}

type webPlaybackFake struct {
	mu     sync.Mutex
	server *httptest.Server
	userID string
	token  string
	views  []any

	requests             []webPlaybackRequest
	playbackInfoRequests []webPlaybackRequest
	playlistRequests     []webPlaybackRequest
	directRequests       []webPlaybackRequest
	subtitleRequests     []webPlaybackRequest
	encodingDeletes      []webPlaybackRequest

	itemHandler      func(query url.Values) (int, any)
	itemLookupHits   int
	playbackInfoHits int
	encodingHits     int

	playbackInfoStatus int
	playlistStatus     int
	directStatus       int
	subtitleStatus     int
	transcodingURL     string
	directOnly         bool
	directRunTimeTicks int64
	directSources      []any
	itemSources        []any
	itemType           string
	playlistBody       func(path string, query url.Values) (int, []byte)
	subtitleBody       []byte
	lastPlaySessionID  string
	sessionSequence    int
}

func newWebPlaybackFake(t *testing.T) *webPlaybackFake {
	t.Helper()
	fake := &webPlaybackFake{
		userID: "jf-user-1",
		token:  "web-playback-jellyfin-token",
		views: []any{
			map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 3},
			map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "ChildCount": 1},
		},
	}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *webPlaybackFake) serve(w http.ResponseWriter, r *http.Request) {
	record := webPlaybackRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone()}
	if r.Body != nil && r.Method == http.MethodPost {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		record.Body = string(body)
	}
	f.mu.Lock()
	f.requests = append(f.requests, record)
	f.mu.Unlock()
	if r.URL.Path == "/Users/AuthenticateByName" && r.Method == http.MethodPost {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"AccessToken": f.token,
			"User":        map[string]string{"Id": f.userID, "Name": "Alice"},
		})
		return
	}
	if webHeaderValue(r.Header.Get("X-Emby-Authorization"), "Token") != f.token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch {
	case r.URL.Path == "/Sessions/Logout":
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == "/Users/"+f.userID+"/Views":
		f.mu.Lock()
		views := append([]any(nil), f.views...)
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"Items": views})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/Users/"+f.userID+"/Items/"):
		itemID := strings.TrimPrefix(r.URL.Path, "/Users/"+f.userID+"/Items/")
		f.mu.Lock()
		f.itemLookupHits++
		sources := append([]any(nil), f.itemSources...)
		itemType := f.itemType
		f.mu.Unlock()
		response := map[string]any{"Id": itemID}
		if len(sources) > 0 {
			response["MediaSources"] = sources
		} else {
			response["MediaSources"] = []any{map[string]any{"Id": "ms-" + itemID}}
		}
		if itemType != "" {
			response["Type"] = itemType
		}
		_ = json.NewEncoder(w).Encode(response)
	case r.URL.Path == "/Users/"+f.userID+"/Items":
		query := r.URL.Query()
		status, body := 200, any(map[string]any{"Items": []any{}, "TotalRecordCount": 0})
		if strings.Contains(query.Get("Filters"), "IsFavorite") && query.Get("Fields") == "" {
			_ = json.NewEncoder(w).Encode(body)
			return
		}
		if f.itemHandler != nil {
			status, body = f.itemHandler(query)
		}
		if status != 200 {
			w.WriteHeader(status)
			return
		}
		_ = json.NewEncoder(w).Encode(body)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/Items/") && strings.HasSuffix(r.URL.Path, "/PlaybackInfo"):
		itemID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/Items/"), "/PlaybackInfo")
		f.mu.Lock()
		f.playbackInfoHits++
		f.playbackInfoRequests = append(f.playbackInfoRequests, record)
		f.sessionSequence++
		playSession := fmt.Sprintf("ps-%d", f.sessionSequence)
		f.lastPlaySessionID = playSession
		status := f.playbackInfoStatus
		transcoding := f.transcodingURL
		directOnly := f.directOnly
		directRunTimeTicks := f.directRunTimeTicks
		directSources := append([]any(nil), f.directSources...)
		f.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		if directOnly {
			if directRunTimeTicks <= 0 {
				directRunTimeTicks = int64(2 * 10_000_000)
			}
			sources := directSources
			if len(sources) == 0 {
				sources = []any{map[string]any{
					"Id":                  "ms-" + itemID,
					"Container":           "mkv",
					"RunTimeTicks":        directRunTimeTicks,
					"SupportsDirectPlay":  true,
					"SupportsTranscoding": false,
					"TranscodingUrl":      "",
					"MediaStreams": []any{
						map[string]any{"Index": 0, "Type": "Video", "Codec": "hevc", "Width": 1920, "Height": 1080},
						map[string]any{"Index": 1, "Type": "Audio", "Codec": "truehd", "Channels": 8, "Language": "eng", "IsDefault": true},
						map[string]any{"Index": 2, "Type": "Audio", "Codec": "ac3", "Channels": 6, "Language": "eng"},
					},
				}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"PlaySessionId": playSession,
				"MediaSources":  sources,
			})
			return
		}
		if transcoding == "" {
			transcoding = fmt.Sprintf("/videos/%s/main.m3u8?api_key=upstream-api-key&Token=upstream-token&PlaySessionId=%s&MediaSourceId=ms-%s&foo=bar", itemID, playSession, itemID)
		}
		transcoding = strings.ReplaceAll(transcoding, "{item}", itemID)
		transcoding = strings.ReplaceAll(transcoding, "{ps}", playSession)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"PlaySessionId": playSession,
			"MediaSources": []any{
				map[string]any{"Id": "unsupported-source", "SupportsTranscoding": false, "TranscodingUrl": ""},
				map[string]any{"Id": "ms-" + itemID, "SupportsTranscoding": true, "TranscodingUrl": transcoding},
			},
		})
	case r.Method == http.MethodDelete && r.URL.Path == "/Videos/ActiveEncodings":
		f.mu.Lock()
		f.encodingHits++
		f.encodingDeletes = append(f.encodingDeletes, record)
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case (r.Method == http.MethodGet || r.Method == http.MethodHead) && strings.HasPrefix(r.URL.Path, "/Videos/") && strings.HasSuffix(r.URL.Path, "/stream"):
		f.mu.Lock()
		f.directRequests = append(f.directRequests, record)
		status := f.directStatus
		f.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		serveWebPlaybackBytes(w, r, []byte("0123456789abcdefghij"), "video/mp4")
	case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/Subtitles/") && strings.HasSuffix(r.URL.Path, "/Stream.vtt"):
		f.mu.Lock()
		f.subtitleRequests = append(f.subtitleRequests, record)
		status := f.subtitleStatus
		body := f.subtitleBody
		f.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		if body == nil {
			body = []byte("WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nHello\n")
		}
		w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
		_, _ = w.Write(body)
	case r.Method == http.MethodGet:
		lowered := strings.ToLower(r.URL.Path)
		if strings.HasSuffix(lowered, ".m3u8") {
			f.mu.Lock()
			f.playlistRequests = append(f.playlistRequests, record)
			status := f.playlistStatus
			custom := f.playlistBody
			f.mu.Unlock()
			if status != 0 {
				w.WriteHeader(status)
				return
			}
			code := http.StatusOK
			var body []byte
			if custom != nil {
				code, body = custom(r.URL.Path, r.URL.Query())
			} else if strings.HasSuffix(lowered, "/variant.m3u8") {
				body = []byte("#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-MAP:URI=\"init.mp4?api_key=map-secret\"\n#EXTINF:2.0,\nseg0.ts?api_key=segment-secret&Keep=ts\n#EXTINF:2.0,\nseg1.m4s?Token=segment-token&Keep=m4s\n#EXT-X-ENDLIST\n")
			} else {
				body = []byte("#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"audio\",NAME=\"English\",URI=\"audio.m3u8?api_key=media-secret&Token=media-token&Keep=media\"\n#EXT-X-MAP:URI=\"\"\n#EXT-X-STREAM-INF:BANDWIDTH=800000\nvariant.m3u8?Token=variant-token&Keep=variant\n")
			}
			if code != http.StatusOK {
				w.WriteHeader(code)
				return
			}
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = w.Write(body)
			return
		}
		if strings.HasSuffix(lowered, ".ts") || strings.HasSuffix(lowered, ".m4s") {
			f.mu.Lock()
			f.playlistRequests = append(f.playlistRequests, record)
			status := f.playlistStatus
			f.mu.Unlock()
			if status != 0 {
				w.WriteHeader(status)
				return
			}
			contentType := "video/mp2t"
			if strings.HasSuffix(lowered, ".m4s") {
				contentType = "video/iso.segment"
			}
			serveWebPlaybackBytes(w, r, []byte("0123456789abcdefghij"), contentType)
			return
		}
		http.NotFound(w, r)
	default:
		http.NotFound(w, r)
	}
}

func serveWebPlaybackBytes(w http.ResponseWriter, r *http.Request, body []byte, contentType string) {
	start, end := 0, len(body)-1
	status := http.StatusOK
	if rangeHeader := r.Header.Get("Range"); strings.HasPrefix(rangeHeader, "bytes=") {
		pieces := strings.SplitN(strings.TrimPrefix(rangeHeader, "bytes="), "-", 2)
		if len(pieces) == 2 {
			if parsed, err := strconv.Atoi(pieces[0]); err == nil && parsed >= 0 && parsed < len(body) {
				start = parsed
			}
			if parsed, err := strconv.Atoi(pieces[1]); err == nil && parsed >= start && parsed < len(body) {
				end = parsed
			}
			status = http.StatusPartialContent
		}
	}
	slice := body[start : end+1]
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Content-Length", strconv.Itoa(len(slice)))
	w.Header().Set("Set-Cookie", "upstream-cookie=secret")
	w.Header().Set("X-Upstream-Secret", "upstream-response-secret")
	if status == http.StatusPartialContent {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(body)))
	}
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(slice)
	}
}

func (f *webPlaybackFake) snapshot(kind string) []webPlaybackRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var source []webPlaybackRequest
	switch kind {
	case "playbackinfo":
		source = f.playbackInfoRequests
	case "direct":
		source = f.directRequests
	case "playlist":
		source = f.playlistRequests
	case "subtitle":
		source = f.subtitleRequests
	case "encoding":
		source = f.encodingDeletes
	case "all":
		source = f.requests
	default:
		source = nil
	}
	out := make([]webPlaybackRequest, len(source))
	copy(out, source)
	return out
}

func (f *webPlaybackFake) itemLookupCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.itemLookupHits
}

func (f *webPlaybackFake) encodingCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.encodingHits
}

func newWebPlaybackHandler(t *testing.T, fake *webPlaybackFake, options jellyfinsource.Options) (http.Handler, string) {
	t.Helper()
	return newWebPlaybackHandlerWithHLS(t, fake, options, nil)
}

func newWebPlaybackHandlerWithHLS(t *testing.T, fake *webPlaybackFake, options jellyfinsource.Options, hls *video.HLSStore) (http.Handler, string) {
	t.Helper()
	directory := t.TempDir()
	if hls != nil {
		options.HLS = hls
	}
	handler, err := NewMulti(MultiConfig{
		AllowOpen:            true,
		ReadingState:         filepath.Join(directory, "reading.json"),
		HLS:                  hls,
		jellyfinQuickConnect: options,
	}, []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{}}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closable, ok := handler.(interface{ Close() }); ok {
			closable.Close()
		}
	})
	body := fmt.Sprintf(`{"server_url":%q,"username":"alice","password":"jellyfin-password"}`, fake.server.URL)
	created := webPlaybackDo(handler, http.MethodPost, "/api/jellyfin/connections", body, nil)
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

func webPlaybackDo(handler http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, path, reader)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

var jellyfinPlaylistRoutePattern = regexp.MustCompile(`/api/(?:android/v1/)?video-hls/[^"\s]+/p/[0-9a-f]+/[0-9a-f]+\.(?:m3u8|ts|m4s)`)

func TestJellyfinSourceVideoViewsEmitDirectAndHLSURLRules(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	hevcItem := webItemJSON("movie-hevc", "HEVC", map[string]any{
		"MediaSources": []any{
			map[string]any{
				"Id":        "source-hevc",
				"Container": "mp4",
				"MediaStreams": []any{
					map[string]any{"Index": 0, "Type": "Video", "Codec": "hevc"},
					map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "IsDefault": true},
				},
			},
		},
	})
	aviItem := webItemJSON("movie-avi", "AVI", map[string]any{
		"MediaSources": []any{
			map[string]any{
				"Id":        "source-avi",
				"Container": "avi",
				"MediaStreams": []any{
					map[string]any{"Index": 0, "Type": "Video", "Codec": "h264"},
					map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "IsDefault": true},
				},
			},
		},
	})
	fake.itemHandler = func(query url.Values) (int, any) {
		return 200, map[string]any{
			"Items": []any{
				webItemJSON("movie-safe", "Safe", nil),
				hevcItem,
				aviItem,
			},
			"TotalRecordCount": 3,
		}
	}
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"

	response := webPlaybackDo(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(moviesLibrary), "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("videos = %d %s", response.Code, response.Body.String())
	}
	var items []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("items = %d", len(items))
	}
	wantStream := "/videos/" + moviesLibrary + "/movie-safe/stream.mp4"
	wantHLS := "/api/video-hls/" + moviesLibrary + "/movie-safe/1/index.m3u8"
	if items[0]["stream_url"] != wantStream || items[0]["hls_url"] != wantHLS {
		t.Fatalf("safe movie URLs = %#v / %#v", items[0]["stream_url"], items[0]["hls_url"])
	}
	for _, index := range []int{1, 2} {
		if _, present := items[index]["stream_url"]; present {
			t.Fatalf("unsafe item %d emitted stream_url: %#v", index, items[index])
		}
		if hls, _ := items[index]["hls_url"].(string); !strings.HasPrefix(hls, "/api/video-hls/"+moviesLibrary+"/") {
			t.Fatalf("unsafe item %d hls_url = %#v", index, items[index]["hls_url"])
		}
	}

	for _, userAgent := range []string{
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Safari/604.1",
		"Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Safari/604.1",
		"Mozilla/5.0 (iPod touch; CPU iPhone OS 15_0 like Mac OS X) AppleWebKit/605.1.15 Safari/604.1",
	} {
		ios := webPlaybackDo(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(moviesLibrary), "", map[string]string{"User-Agent": userAgent})
		if ios.Code != http.StatusOK {
			t.Fatalf("iOS videos = %d %s", ios.Code, ios.Body.String())
		}
		var iosItems []map[string]any
		if err := json.Unmarshal(ios.Body.Bytes(), &iosItems); err != nil {
			t.Fatal(err)
		}
		if _, present := iosItems[0]["stream_url"]; present {
			t.Fatalf("iOS UA %q received stream_url: %#v", userAgent, iosItems[0])
		}
		if iosItems[0]["hls_url"] != wantHLS {
			t.Fatalf("iOS UA hls_url = %#v, want %q", iosItems[0]["hls_url"], wantHLS)
		}
	}
}

func TestJellyfinSourceDirectStreamProxyRangeHeadAndNoLeak(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	streamPath := "/videos/" + url.PathEscape(moviesLibrary) + "/movie-1/stream.mp4"

	response := webPlaybackDo(handler, http.MethodGet, streamPath, "", map[string]string{
		"Range":    "bytes=5-9",
		"If-Range": "etag-1",
	})
	if response.Code != http.StatusPartialContent || response.Body.String() != "56789" {
		t.Fatalf("direct range = %d %q", response.Code, response.Body.String())
	}
	if response.Header().Get("Content-Range") != "bytes 5-9/20" || response.Header().Get("Accept-Ranges") != "bytes" ||
		response.Header().Get("Content-Length") != "5" || response.Header().Get("Content-Type") != "video/mp4" ||
		response.Header().Get("Cache-Control") != "private, max-age=3600" {
		t.Fatalf("direct headers = %#v", response.Header())
	}
	for _, forbidden := range []string{fake.token, fake.server.URL, "upstream-response-secret", "upstream-cookie"} {
		if strings.Contains(fmt.Sprint(response.Header()), forbidden) || strings.Contains(response.Body.String(), forbidden) {
			t.Fatalf("direct response leaked %q: headers=%v body=%q", forbidden, response.Header(), response.Body.String())
		}
	}
	directRequests := fake.snapshot("direct")
	if len(directRequests) != 1 || directRequests[0].Header.Get("Range") != "bytes=5-9" ||
		directRequests[0].Header.Get("If-Range") != "etag-1" ||
		directRequests[0].Query.Get("static") != "true" || directRequests[0].Query.Get("api_key") != "" ||
		webHeaderValue(directRequests[0].Header.Get("X-Emby-Authorization"), "Token") != fake.token {
		t.Fatalf("direct upstream request = %#v", directRequests)
	}

	head := webPlaybackDo(handler, http.MethodHead, streamPath, "", nil)
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") != "20" {
		t.Fatalf("direct head = %d %q headers=%v", head.Code, head.Body.String(), head.Header())
	}
}

func TestJellyfinSourceHLSProxyRewriteAndroidPrefixStopAndNoLeak(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	escapedMovies := url.PathEscape(moviesLibrary)
	indexPath := "/api/video-hls/" + escapedMovies + "/movie-1/1/index.m3u8"

	master := webPlaybackDo(handler, http.MethodGet, indexPath, "", nil)
	if master.Code != http.StatusOK {
		t.Fatalf("master = %d %s", master.Code, master.Body.String())
	}
	if master.Header().Get("Content-Type") != "application/vnd.apple.mpegurl" ||
		master.Header().Get("Cache-Control") != "no-store, max-age=0" {
		t.Fatalf("master headers = %v", master.Header())
	}
	masterBody := master.Body.String()
	for _, forbidden := range []string{fake.server.URL, "127.0.0.1", fake.token, "upstream-token", "upstream-api-key", "api_key", "Token=", "upstream-api-key"} {
		if strings.Contains(masterBody, forbidden) || strings.Contains(fmt.Sprint(master.Header()), forbidden) {
			t.Fatalf("master leaked %q: body=%s headers=%v", forbidden, masterBody, master.Header())
		}
	}
	if !strings.Contains(masterBody, `#EXT-X-MAP:URI=""`) {
		t.Fatalf("empty URI attribute changed: %s", masterBody)
	}
	routes := jellyfinPlaylistRoutePattern.FindAllString(masterBody, -1)
	if len(routes) < 2 {
		t.Fatalf("master did not rewrite every URI: %s", masterBody)
	}
	wantPrefix := "/api/video-hls/" + escapedMovies + "/movie-1/1/high/p/"
	for _, route := range routes {
		if !strings.HasPrefix(route, wantPrefix) {
			t.Fatalf("route %q lacks prefix %q", route, wantPrefix)
		}
	}
	playbackID := ""
	if pieces := strings.Split(strings.TrimPrefix(routes[0], wantPrefix), "/"); len(pieces) > 0 {
		playbackID = pieces[0]
	}
	if playbackID == "" {
		t.Fatalf("no playback id in master: %s", masterBody)
	}

	// Android request gets the /api/android/v1/ prefix (both direct header and
	// through the forwarded Android route).
	androidHeader := webPlaybackDo(handler, http.MethodGet, indexPath, "", map[string]string{"X-Mochil-Android-Video": "1"})
	if androidHeader.Code != http.StatusOK || !strings.Contains(androidHeader.Body.String(), "/api/android/v1/video-hls/"+escapedMovies+"/movie-1/1/high/p/") {
		t.Fatalf("android header master = %d %s", androidHeader.Code, androidHeader.Body.String())
	}
	if strings.Contains(androidHeader.Body.String(), `"/api/video-hls/`) {
		t.Fatalf("android header master mixed browser prefix: %s", androidHeader.Body.String())
	}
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
	androidRoute := webPlaybackDo(handler, http.MethodGet, "/api/android/v1/video-hls/"+escapedMovies+"/movie-1/1/high/index.m3u8", "", map[string]string{"Authorization": "Bearer " + token})
	if androidRoute.Code != http.StatusOK || !strings.Contains(androidRoute.Body.String(), "/api/android/v1/video-hls/"+escapedMovies+"/movie-1/1/high/p/") {
		t.Fatalf("android route master = %d %s", androidRoute.Code, androidRoute.Body.String())
	}

	// Variant playlist rewritten on the way through.
	m3u8Routes := make([]string, 0)
	for _, route := range routes {
		if strings.HasSuffix(route, ".m3u8") {
			m3u8Routes = append(m3u8Routes, route)
		}
	}
	if len(m3u8Routes) < 2 {
		t.Fatalf("master m3u8 routes = %v", m3u8Routes)
	}
	// Pick the second .m3u8 route (variant.m3u8; the first is audio.m3u8).
	variantRoute := m3u8Routes[1]
	variant := webPlaybackDo(handler, http.MethodGet, variantRoute, "", nil)
	if variant.Code != http.StatusOK {
		t.Fatalf("variant = %d %s", variant.Code, variant.Body.String())
	}
	variantBody := variant.Body.String()
	for _, forbidden := range []string{fake.server.URL, "127.0.0.1", "api_key", "Token=", "segment-secret", "segment-token"} {
		if strings.Contains(variantBody, forbidden) {
			t.Fatalf("variant leaked %q: %s", forbidden, variantBody)
		}
	}
	variantRoutes := jellyfinPlaylistRoutePattern.FindAllString(variantBody, -1)
	if len(variantRoutes) < 3 {
		t.Fatalf("variant did not rewrite URIs: %s", variantBody)
	}
	var segmentRoute string
	for _, route := range variantRoutes {
		if strings.HasSuffix(route, ".m4s") {
			segmentRoute = route
			break
		}
	}
	if segmentRoute == "" {
		t.Fatalf("variant routes = %v", variantRoutes)
	}
	segment := webPlaybackDo(handler, http.MethodGet, segmentRoute, "", map[string]string{"Range": "bytes=4-7", "If-Range": "etag-seg"})
	if segment.Code != http.StatusPartialContent || segment.Body.String() != "4567" {
		t.Fatalf("segment = %d %q", segment.Code, segment.Body.String())
	}
	if segment.Header().Get("Content-Range") != "bytes 4-7/20" || segment.Header().Get("Content-Type") != "video/iso.segment" ||
		segment.Header().Get("Cache-Control") != "private, max-age=3600" {
		t.Fatalf("segment headers = %v", segment.Header())
	}
	for _, forbidden := range []string{fake.token, "upstream-response-secret", "upstream-cookie"} {
		if strings.Contains(fmt.Sprint(segment.Header()), forbidden) || strings.Contains(segment.Body.String(), forbidden) {
			t.Fatalf("segment leaked %q", forbidden)
		}
	}
	lastUpstream := fake.snapshot("playlist")
	if len(lastUpstream) == 0 {
		t.Fatal("no upstream playlist requests")
	}
	lastPlaylist := lastUpstream[len(lastUpstream)-1]
	if lastPlaylist.Header.Get("Range") != "bytes=4-7" || lastPlaylist.Header.Get("If-Range") != "etag-seg" ||
		lastPlaylist.Query.Get("api_key") != "" || lastPlaylist.Query.Get("Token") != "" ||
		lastPlaylist.Query.Get("Keep") != "m4s" ||
		webHeaderValue(lastPlaylist.Header.Get("X-Emby-Authorization"), "Token") != fake.token {
		t.Fatalf("segment upstream request = %#v", lastPlaylist)
	}

	// Stop beacon (POST from navigator.sendBeacon) ends the playbacks and asks
	// Jellyfin to stop the active encoding.
	stop := webPlaybackDo(handler, http.MethodPost, indexPath, "", nil)
	if stop.Code != http.StatusNoContent {
		t.Fatalf("stop = %d %s", stop.Code, stop.Body.String())
	}
	encodingDeletes := fake.snapshot("encoding")
	if len(encodingDeletes) < 1 {
		t.Fatal("stop did not call ActiveEncodings")
	}
	for _, deletion := range encodingDeletes {
		if deletion.Method != http.MethodDelete || deletion.Query.Get("DeviceId") == "" ||
			deletion.Query.Get("PlaySessionId") == "" {
			t.Fatalf("ActiveEncodings = %#v", deletion)
		}
	}
	afterStop := webPlaybackDo(handler, http.MethodGet, variantRoute, "", nil)
	if afterStop.Code != http.StatusNotFound {
		t.Fatalf("variant after stop = %d %s, want 404", afterStop.Code, afterStop.Body.String())
	}
}

func TestJellyfinSourceHLSShortPathReturnsNotFound(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	path := "/api/video-hls/" + url.PathEscape(moviesLibrary) + "/movie-1"
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		response := webPlaybackDo(handler, method, path, "", nil)
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s %s = %d %s, want 404", method, path, response.Code, response.Body.String())
		}
	}
	if encodingDeletes := fake.snapshot("encoding"); len(encodingDeletes) != 0 {
		t.Fatalf("short path stop sent cleanup request: %#v", encodingDeletes)
	}
}

func TestJellyfinSourceStopLeavesOtherAudioTrackRunning(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	escapedMovies := url.PathEscape(moviesLibrary)
	firstPath := "/api/video-hls/" + escapedMovies + "/movie-1/1/index.m3u8"
	secondPath := "/api/video-hls/" + escapedMovies + "/movie-1/2/index.m3u8"

	first := webPlaybackDo(handler, http.MethodGet, firstPath, "", nil)
	if first.Code != http.StatusOK {
		t.Fatalf("track 1 master = %d %s", first.Code, first.Body.String())
	}
	second := webPlaybackDo(handler, http.MethodGet, secondPath, "", nil)
	if second.Code != http.StatusOK {
		t.Fatalf("track 2 master = %d %s", second.Code, second.Body.String())
	}
	m3u8Route := func(body string) string {
		for _, route := range jellyfinPlaylistRoutePattern.FindAllString(body, -1) {
			if strings.HasSuffix(route, ".m3u8") {
				return route
			}
		}
		return ""
	}
	firstRoute := m3u8Route(first.Body.String())
	secondRoute := m3u8Route(second.Body.String())
	if firstRoute == "" || secondRoute == "" {
		t.Fatalf("missing m3u8 routes: first=%q second=%q", firstRoute, secondRoute)
	}

	stop := webPlaybackDo(handler, http.MethodPost, firstPath, "", nil)
	if stop.Code != http.StatusNoContent {
		t.Fatalf("stop track 1 = %d %s", stop.Code, stop.Body.String())
	}
	if gone := webPlaybackDo(handler, http.MethodGet, firstRoute, "", nil); gone.Code != http.StatusNotFound {
		t.Fatalf("track 1 route after stop = %d %s, want 404", gone.Code, gone.Body.String())
	}
	if alive := webPlaybackDo(handler, http.MethodGet, secondRoute, "", nil); alive.Code != http.StatusOK {
		t.Fatalf("track 2 route after stopping track 1 = %d %s, want 200", alive.Code, alive.Body.String())
	}
}

func TestJellyfinSourceStopLeavesOtherQualityRunning(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	escapedMovies := url.PathEscape(moviesLibrary)
	highPath := "/api/video-hls/" + escapedMovies + "/movie-1/1/high/index.m3u8"
	mediumPath := "/api/video-hls/" + escapedMovies + "/movie-1/1/medium/index.m3u8"

	high := webPlaybackDo(handler, http.MethodGet, highPath, "", nil)
	if high.Code != http.StatusOK {
		t.Fatalf("high master = %d %s", high.Code, high.Body.String())
	}
	medium := webPlaybackDo(handler, http.MethodGet, mediumPath, "", nil)
	if medium.Code != http.StatusOK {
		t.Fatalf("medium master = %d %s", medium.Code, medium.Body.String())
	}
	m3u8Route := func(body string) string {
		for _, route := range jellyfinPlaylistRoutePattern.FindAllString(body, -1) {
			if strings.HasSuffix(route, ".m3u8") {
				return route
			}
		}
		return ""
	}
	highRoute := m3u8Route(high.Body.String())
	mediumRoute := m3u8Route(medium.Body.String())
	if highRoute == "" || mediumRoute == "" {
		t.Fatalf("missing m3u8 routes: high=%q medium=%q", highRoute, mediumRoute)
	}

	stop := webPlaybackDo(handler, http.MethodPost, highPath, "", nil)
	if stop.Code != http.StatusNoContent {
		t.Fatalf("stop high = %d %s", stop.Code, stop.Body.String())
	}
	if gone := webPlaybackDo(handler, http.MethodGet, highRoute, "", nil); gone.Code != http.StatusNotFound {
		t.Fatalf("high route after stop = %d %s, want 404", gone.Code, gone.Body.String())
	}
	if alive := webPlaybackDo(handler, http.MethodGet, mediumRoute, "", nil); alive.Code != http.StatusOK {
		t.Fatalf("medium route after stopping high = %d %s, want 200", alive.Code, alive.Body.String())
	}
}

func TestJellyfinSourceSubtitlesProxyAndImageTracksHidden(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	escapedMovies := url.PathEscape(moviesLibrary)
	path := "/api/video-subtitles/" + escapedMovies + "/movie-1/2.vtt"

	first := webPlaybackDo(handler, http.MethodGet, path, "", nil)
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), "Hello") {
		t.Fatalf("subtitle = %d %q", first.Code, first.Body.String())
	}
	if first.Header().Get("Content-Type") != "text/vtt; charset=utf-8" ||
		first.Header().Get("Cache-Control") != "private, max-age=86400" {
		t.Fatalf("subtitle headers = %v", first.Header())
	}
	second := webPlaybackDo(handler, http.MethodGet, path, "", nil)
	if second.Code != http.StatusOK {
		t.Fatalf("second subtitle = %d", second.Code)
	}
	subtitleRequests := fake.snapshot("subtitle")
	if len(subtitleRequests) != 2 || subtitleRequests[0].Path != "/Videos/movie-1/ms-movie-1/Subtitles/2/Stream.vtt" ||
		subtitleRequests[0].Query.Get("api_key") != "" || subtitleRequests[0].Query.Get("Token") != "" ||
		webHeaderValue(subtitleRequests[0].Header.Get("X-Emby-Authorization"), "Token") != fake.token {
		t.Fatalf("subtitle upstream = %#v", subtitleRequests)
	}
	if fake.itemLookupCount() != 1 {
		t.Fatalf("subtitle item lookup hits = %d, want 1", fake.itemLookupCount())
	}
	image := webPlaybackDo(handler, http.MethodGet, "/api/video-subtitles/"+escapedMovies+"/movie-1/3/manifest.json", "", nil)
	if image.Code != http.StatusNotFound {
		t.Fatalf("image subtitle = %d, want 404", image.Code)
	}
	for _, forbidden := range []string{fake.server.URL, fake.token, "api_key"} {
		if strings.Contains(first.Body.String(), forbidden) || strings.Contains(fmt.Sprint(first.Header()), forbidden) {
			t.Fatalf("subtitle leaked %q", forbidden)
		}
	}
}

func TestJellyfinSourcePlaybackReauthAndCaps(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	t.Run("reauth", func(t *testing.T) {
		fake := newWebPlaybackFake(t)
		fake.playbackInfoStatus = http.StatusUnauthorized
		handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
		moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
		path := "/api/video-hls/" + url.PathEscape(moviesLibrary) + "/movie-1/1/index.m3u8"
		response := webPlaybackDo(handler, http.MethodGet, path, "", nil)
		if response.Code == http.StatusUnauthorized || response.Code != http.StatusBadGateway {
			t.Fatalf("reauth playback = %d %s, want 502 (never 401)", response.Code, response.Body.String())
		}
		if !strings.Contains(response.Body.String(), `"code":"jellyfin_reauth"`) {
			t.Fatalf("reauth body = %s", response.Body.String())
		}
		for _, forbidden := range []string{fake.token, fake.server.URL, "upstream"} {
			if strings.Contains(response.Body.String(), forbidden) {
				t.Fatalf("reauth body leaked %q: %s", forbidden, response.Body.String())
			}
		}
		connections := webPlaybackDo(handler, http.MethodGet, "/api/jellyfin/connections", "", nil)
		if connections.Code != http.StatusOK || !strings.Contains(connections.Body.String(), `"status":"reauth"`) {
			t.Fatalf("connection status = %d %s", connections.Code, connections.Body.String())
		}
	})
	t.Run("direct_reauth", func(t *testing.T) {
		fake := newWebPlaybackFake(t)
		fake.directStatus = http.StatusForbidden
		handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
		moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
		response := webPlaybackDo(handler, http.MethodGet, "/videos/"+url.PathEscape(moviesLibrary)+"/movie-1/stream.mp4", "", nil)
		if response.Code != http.StatusBadGateway || !strings.Contains(response.Body.String(), `"code":"jellyfin_reauth"`) {
			t.Fatalf("direct reauth = %d %s", response.Code, response.Body.String())
		}
	})
	t.Run("caps", func(t *testing.T) {
		fake := newWebPlaybackFake(t)
		handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
		moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
		escapedMovies := url.PathEscape(moviesLibrary)
		for index := 0; index < 4; index++ {
			path := fmt.Sprintf("/api/video-hls/%s/movie-cap-%d/1/index.m3u8", escapedMovies, index)
			response := webPlaybackDo(handler, http.MethodGet, path, "", nil)
			if response.Code != http.StatusOK {
				t.Fatalf("stream %d = %d %s", index, response.Code, response.Body.String())
			}
		}
		fifth := webPlaybackDo(handler, http.MethodGet, "/api/video-hls/"+escapedMovies+"/movie-cap-5/1/index.m3u8", "", nil)
		if fifth.Code != http.StatusServiceUnavailable || !strings.Contains(fifth.Body.String(), "Too many Jellyfin streams are open") {
			t.Fatalf("5th stream = %d %q", fifth.Code, fifth.Body.String())
		}
	})
}

func TestJellyfinSourcePlaybackExpiryCleansUp(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{
		PlaybackIdleTTL:       time.Second,
		PlaybackSweepInterval: 10 * time.Millisecond,
	})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	path := "/api/video-hls/" + url.PathEscape(moviesLibrary) + "/movie-1/1/index.m3u8"
	response := webPlaybackDo(handler, http.MethodGet, path, "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("start = %d %s", response.Code, response.Body.String())
	}
	waitForCondition(t, "idle expiry to call ActiveEncodings", func() bool {
		return fake.encodingCount() >= 1
	})
}
