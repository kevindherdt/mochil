package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type playbackRequest struct {
	Method string
	Path   string
	Query  url.Values
	Header http.Header
	Body   string
}

type playbackFake struct {
	mu     sync.Mutex
	server *httptest.Server
	userID string
	token  string

	requests             []playbackRequest
	playbackInfoRequests []playbackRequest
	playlistRequests     []playbackRequest
	directRequests       []playbackRequest
	subtitleRequests     []playbackRequest
	encodingDeletes      []playbackRequest

	playbackInfoHits   int
	itemLookupHits     int
	encodingDeleteHits int
	sessionSequence    int

	playbackInfoStatus int
	playlistStatus     int
	directStatus       int
	itemLookupStatus   int
	subtitleStatus     int

	transcodingURL       string
	directOnly           bool
	directRunTimeTicks   int64
	directSources        []any
	itemSources          []any
	itemType             string
	playlistDelay        time.Duration
	subtitleDelay        time.Duration
	playlistBody         func(path string, query url.Values) (int, []byte)
	subtitleBody         []byte
	subtitleContentType  string
	directBody           []byte
	directLocation       string
	directBeforeRedirect func()
	lastPlaySessionID    string
}

func newPlaybackFake(t *testing.T) *playbackFake {
	t.Helper()
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := &playbackFake{userID: "jf-user-1", token: "playback-jellyfin-token"}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *playbackFake) serve(w http.ResponseWriter, r *http.Request) {
	record := playbackRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone()}
	if r.Body != nil && r.Method == http.MethodPost {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		record.Body = string(body)
	}
	f.mu.Lock()
	f.requests = append(f.requests, record)
	tokenOK := headerValue(r.Header.Get("X-Emby-Authorization"), "Token") == f.token
	f.mu.Unlock()
	if !tokenOK {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch {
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
				directRunTimeTicks = int64(2 * ticksPerSecond)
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
		f.encodingDeleteHits++
		f.encodingDeletes = append(f.encodingDeletes, record)
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/Users/"+f.userID+"/Items/"):
		itemID := strings.TrimPrefix(r.URL.Path, "/Users/"+f.userID+"/Items/")
		f.mu.Lock()
		f.itemLookupHits++
		status := f.itemLookupStatus
		sources := append([]any(nil), f.itemSources...)
		itemType := f.itemType
		f.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			return
		}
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
	case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/Subtitles/") && strings.HasSuffix(r.URL.Path, "/Stream.vtt"):
		f.mu.Lock()
		f.subtitleRequests = append(f.subtitleRequests, record)
		status := f.subtitleStatus
		delay := f.subtitleDelay
		body := f.subtitleBody
		contentType := f.subtitleContentType
		f.mu.Unlock()
		if delay > 0 {
			time.Sleep(delay)
		}
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		if contentType == "" {
			contentType = "text/vtt; charset=utf-8"
		}
		if body == nil {
			body = []byte("WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nHello\n")
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(body)
	case (r.Method == http.MethodGet || r.Method == http.MethodHead) && strings.HasPrefix(r.URL.Path, "/Videos/") && strings.HasSuffix(r.URL.Path, "/stream"):
		f.mu.Lock()
		f.directRequests = append(f.directRequests, record)
		status := f.directStatus
		body := f.directBody
		location := f.directLocation
		beforeRedirect := f.directBeforeRedirect
		f.mu.Unlock()
		if location != "" {
			if beforeRedirect != nil {
				beforeRedirect()
			}
			w.Header().Set("Location", location)
			http.SetCookie(w, &http.Cookie{Name: "jellyfin-session", Value: "upstream-cookie", Path: "/"})
			if status == 0 {
				status = http.StatusFound
			}
			w.WriteHeader(status)
			return
		}
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		if body == nil {
			body = []byte("0123456789abcdefghij")
		}
		servePlaybackBytes(w, r, body, "video/mp4")
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		f.mu.Lock()
		status := f.playlistStatus
		delay := f.playlistDelay
		custom := f.playlistBody
		f.mu.Unlock()
		lowered := strings.ToLower(r.URL.Path)
		if strings.HasSuffix(lowered, ".m3u8") {
			f.mu.Lock()
			f.playlistRequests = append(f.playlistRequests, record)
			f.mu.Unlock()
			if delay > 0 {
				time.Sleep(delay)
			}
			if status != 0 {
				w.WriteHeader(status)
				return
			}
			var body []byte
			code := http.StatusOK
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
			f.mu.Unlock()
			if status != 0 {
				w.WriteHeader(status)
				return
			}
			contentType := "video/mp2t"
			if strings.HasSuffix(lowered, ".m4s") {
				contentType = "video/iso.segment"
			}
			servePlaybackBytes(w, r, []byte("0123456789abcdefghij"), contentType)
			return
		}
		http.NotFound(w, r)
	default:
		http.NotFound(w, r)
	}
}

func servePlaybackBytes(w http.ResponseWriter, r *http.Request, body []byte, contentType string) {
	start, end := 0, len(body)-1
	status := http.StatusOK
	if rangeHeader := r.Header.Get("Range"); strings.HasPrefix(rangeHeader, "bytes=") {
		spec := strings.TrimPrefix(rangeHeader, "bytes=")
		pieces := strings.SplitN(spec, "-", 2)
		if len(pieces) == 2 {
			if parsedStart, err := strconv.Atoi(pieces[0]); err == nil && parsedStart >= 0 && parsedStart < len(body) {
				start = parsedStart
			}
			if parsedEnd, err := strconv.Atoi(pieces[1]); err == nil && parsedEnd >= start && parsedEnd < len(body) {
				end = parsedEnd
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

func seedPlaybackService(t *testing.T, fake *playbackFake, options Options) (*Service, *Store, string, string) {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	views := []View{
		{ID: "view-movies", Name: "Movies", CollectionType: "movies", Count: 1},
		{ID: "view-tv", Name: "TV", CollectionType: "tvshows", Count: 1},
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
		ViewsUpdatedAt:   time.Now(),
	}
	if _, err := store.Upsert("acct", connection, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	service := NewServiceWithOptions(store, options)
	t.Cleanup(service.Close)
	return service, store, LibraryID(connection.ID, "view-movies"), connection.ID
}

func (f *playbackFake) snapshotRequests(kind string) []playbackRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var source []playbackRequest
	switch kind {
	case "playlist":
		source = f.playlistRequests
	case "direct":
		source = f.directRequests
	case "playbackinfo":
		source = f.playbackInfoRequests
	case "subtitle":
		source = f.subtitleRequests
	case "encoding":
		source = f.encodingDeletes
	default:
		source = f.requests
	}
	out := make([]playbackRequest, len(source))
	copy(out, source)
	return out
}

func (f *playbackFake) encodingDeleteCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.encodingDeleteHits
}

func (f *playbackFake) itemLookupCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.itemLookupHits
}

func (f *playbackFake) lastSessionID() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastPlaySessionID
}

func (f *playbackFake) requestSnapshot() []playbackRequest {
	return f.snapshotRequests("all")
}

func TestJellyfinDirectStreamProxiesRangeHeadAndPlaybackInfo(t *testing.T) {
	fake := newPlaybackFake(t)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})

	head, err := service.OpenDirectStream(context.Background(), "acct", libraryID, "movie-1", "", http.MethodHead, "", "")
	if err != nil {
		t.Fatalf("HEAD direct stream: %v", err)
	}
	if head.StatusCode != http.StatusOK || head.Header.Get("Content-Type") != "video/mp4" ||
		head.Header.Get("Accept-Ranges") != "bytes" || head.Header.Get("Content-Length") == "" {
		head.Close()
		t.Fatalf("HEAD headers = %d %#v", head.StatusCode, head.Header)
	}
	if head.Header.Get("Set-Cookie") != "" || head.Header.Get("X-Upstream-Secret") != "" {
		head.Close()
		t.Fatalf("upstream headers leaked: %#v", head.Header)
	}
	body, _ := io.ReadAll(head.Body)
	head.Close()
	if len(body) != 0 {
		t.Fatalf("HEAD body = %q", body)
	}
	directRequests := fake.snapshotRequests("direct")
	if len(directRequests) != 1 || directRequests[0].Method != http.MethodHead ||
		directRequests[0].Query.Get("static") != "true" ||
		directRequests[0].Query.Get("MediaSourceId") != "" || directRequests[0].Query.Get("PlaySessionId") != "" {
		t.Fatalf("direct HEAD request = %#v", directRequests)
	}
	if headerValue(directRequests[0].Header.Get("X-Emby-Authorization"), "Token") != fake.token {
		t.Fatalf("missing upstream auth header: %q", directRequests[0].Header.Get("X-Emby-Authorization"))
	}

	started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-1", 1, "high", "", false)
	if err != nil {
		t.Fatalf("start playlist: %v", err)
	}
	if started.PlaybackID == "" {
		t.Fatal("missing playback id")
	}
	var playSession string
	service.playbackMu.Lock()
	if playback := service.playbacks[started.PlaybackID]; playback != nil {
		playSession = playback.playSessionID
	}
	service.playbackMu.Unlock()
	if playSession == "" {
		t.Fatal("missing play session id")
	}

	partial, err := service.OpenDirectStream(context.Background(), "acct", libraryID, "movie-1", "", http.MethodGet, "bytes=5-9", "etag-1")
	if err != nil {
		t.Fatalf("GET direct stream: %v", err)
	}
	defer partial.Close()
	data, _ := io.ReadAll(partial.Body)
	if partial.StatusCode != http.StatusPartialContent || string(data) != "56789" ||
		partial.Header.Get("Content-Range") != "bytes 5-9/20" || partial.Header.Get("Content-Length") != "5" {
		t.Fatalf("partial = %d %q %#v", partial.StatusCode, data, partial.Header)
	}
	directRequests = fake.snapshotRequests("direct")
	last := directRequests[len(directRequests)-1]
	if last.Header.Get("Range") != "bytes=5-9" || last.Header.Get("If-Range") != "etag-1" {
		t.Fatalf("range headers = %#v", last.Header)
	}
	if last.Query.Get("MediaSourceId") != "ms-movie-1" || last.Query.Get("PlaySessionId") != playSession ||
		last.Query.Get("static") != "true" || last.Query.Get("api_key") != "" || last.Query.Get("Token") != "" {
		t.Fatalf("direct GET query = %v", last.Query)
	}
}

func TestJellyfinHLSProxyRewritesPlaylistsAndStreamsSegments(t *testing.T) {
	fake := newPlaybackFake(t)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
	playlist, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-1", 1, "high", "", false)
	if err != nil {
		t.Fatalf("start playlist: %v", err)
	}
	playlistText := string(playlist.Data)
	for _, forbidden := range []string{fake.server.URL, "127.0.0.1", fake.token, "upstream-token", "upstream-api-key", "api_key", "Token="} {
		if strings.Contains(playlistText, forbidden) {
			t.Fatalf("playlist leaked %q: %s", forbidden, playlistText)
		}
	}
	routePrefix := "/api/video-hls/" + url.PathEscape(libraryID) + "/movie-1/1/high/p/" + playlist.PlaybackID + "/"
	if !strings.Contains(playlistText, `#EXT-X-MAP:URI=""`) {
		t.Fatalf("empty URI attribute changed: %s", playlistText)
	}
	if strings.Count(playlistText, routePrefix) < 2 {
		t.Fatalf("master URIs were not rewritten to %q: %s", routePrefix, playlistText)
	}
	if !strings.Contains(playlistText, `URI="`+routePrefix) {
		t.Fatalf("URI attribute was not rewritten: %s", playlistText)
	}
	if strings.Contains(playlistText, "variant.m3u8") || strings.Contains(playlistText, "audio.m3u8") {
		t.Fatalf("upstream playlist names survived: %s", playlistText)
	}
	masterRequests := fake.snapshotRequests("playlist")
	if len(masterRequests) != 1 || masterRequests[0].Query.Get("api_key") != "" || masterRequests[0].Query.Get("Token") != "" ||
		masterRequests[0].Query.Get("foo") != "bar" || masterRequests[0].Query.Get("PlaySessionId") == "" {
		t.Fatalf("master upstream request = %#v", masterRequests)
	}
	if headerValue(masterRequests[0].Header.Get("X-Emby-Authorization"), "Token") != fake.token {
		t.Fatalf("master request auth = %q", masterRequests[0].Header.Get("X-Emby-Authorization"))
	}

	// Pick the variant .m3u8 resource from the rewritten master.
	service.playbackMu.Lock()
	playback := service.playbacks[playlist.PlaybackID]
	var variantResource string
	for id, resource := range playback.resources {
		if resource.Ext == "m3u8" && strings.Contains(resource.URL, "variant.m3u8") {
			variantResource = id
			break
		}
	}
	service.playbackMu.Unlock()
	if variantResource == "" {
		t.Fatal("variant resource was not registered")
	}
	variant, err := service.HLSPlaylist(context.Background(), "acct", libraryID, "movie-1", "", 1, "high", playlist.PlaybackID, variantResource, false)
	if err != nil {
		t.Fatalf("variant playlist: %v", err)
	}
	variantText := string(variant)
	for _, forbidden := range []string{fake.server.URL, "127.0.0.1", "api_key", "Token=", "segment-secret", "segment-token"} {
		if strings.Contains(variantText, forbidden) {
			t.Fatalf("variant playlist leaked %q: %s", forbidden, variantText)
		}
	}
	if strings.Count(variantText, routePrefix) < 3 {
		t.Fatalf("variant URIs were not rewritten: %s", variantText)
	}

	service.playbackMu.Lock()
	var segmentResource string
	for id, resource := range playback.resources {
		if resource.Ext == "m4s" && strings.Contains(resource.URL, "seg1.m4s") {
			segmentResource = id
			break
		}
	}
	service.playbackMu.Unlock()
	if segmentResource == "" {
		t.Fatal("m4s segment resource was not registered")
	}
	segment, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-1", "", 1, "high", playlist.PlaybackID, segmentResource, "m4s", "bytes=4-7", "etag-seg")
	if err != nil {
		t.Fatalf("open segment: %v", err)
	}
	defer segment.Close()
	segmentBody, _ := io.ReadAll(segment.Body)
	if segment.StatusCode != http.StatusPartialContent || string(segmentBody) != "4567" ||
		segment.Header.Get("Content-Range") != "bytes 4-7/20" || segment.Header.Get("Content-Type") != "video/iso.segment" {
		t.Fatalf("segment response = %d %q %#v", segment.StatusCode, segmentBody, segment.Header)
	}
	if segment.Header.Get("Set-Cookie") != "" || segment.Header.Get("X-Upstream-Secret") != "" {
		t.Fatalf("segment leaked headers: %#v", segment.Header)
	}
	playlistRequests := fake.snapshotRequests("playlist")
	lastRequest := playlistRequests[len(playlistRequests)-1]
	if lastRequest.Header.Get("Range") != "bytes=4-7" || lastRequest.Header.Get("If-Range") != "etag-seg" {
		t.Fatalf("segment range headers = %#v", lastRequest.Header)
	}
	if lastRequest.Query.Get("api_key") != "" || lastRequest.Query.Get("Token") != "" || lastRequest.Query.Get("Keep") != "m4s" {
		t.Fatalf("segment query = %v", lastRequest.Query)
	}
	if headerValue(lastRequest.Header.Get("X-Emby-Authorization"), "Token") != fake.token {
		t.Fatalf("segment auth = %q", lastRequest.Header.Get("X-Emby-Authorization"))
	}
}

func TestJellyfinHLSPlaybackInfoQualityMappingAndAndroidPrefix(t *testing.T) {
	fake := newPlaybackFake(t)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
	qualities := []struct {
		quality string
		bitrate float64
	}{
		{quality: "maximum", bitrate: 0},
		{quality: "high", bitrate: 8_000_000},
		{quality: "medium", bitrate: 4_000_000},
		{quality: "low", bitrate: 1_500_000},
	}
	for index, entry := range qualities {
		itemID := fmt.Sprintf("movie-q%d", index)
		playlist, err := service.StartPlaylist(context.Background(), "acct", libraryID, itemID, index, entry.quality, "", true)
		if err != nil {
			t.Fatalf("start %s: %v", entry.quality, err)
		}
		if !strings.Contains(string(playlist.Data), "/api/android/v1/video-hls/") {
			t.Fatalf("%s android playlist did not use android prefix: %s", entry.quality, playlist.Data)
		}
		if strings.Contains(string(playlist.Data), "/api/video-hls/") && !strings.Contains(string(playlist.Data), "/api/android/v1/video-hls/") {
			t.Fatalf("mixed prefixes: %s", playlist.Data)
		}
	}
	infoRequests := fake.snapshotRequests("playbackinfo")
	if len(infoRequests) != len(qualities) {
		t.Fatalf("playback info requests = %d", len(infoRequests))
	}
	for index, entry := range qualities {
		var body map[string]any
		if err := json.Unmarshal([]byte(infoRequests[index].Body), &body); err != nil {
			t.Fatalf("decode playback info body: %v", err)
		}
		if body["UserId"] != fake.userID || body["AudioStreamIndex"] != float64(index) ||
			body["EnableDirectPlay"] != false || body["EnableDirectStream"] != false || body["EnableTranscoding"] != true {
			t.Fatalf("%s playback info body = %#v", entry.quality, body)
		}
		wantBitrate := entry.bitrate
		gotBitrate, hasBitrate := body["MaxStreamingBitrate"].(float64)
		if wantBitrate == 0 {
			if hasBitrate && gotBitrate != 0 {
				t.Fatalf("maximum sent MaxStreamingBitrate=%v", gotBitrate)
			}
		} else if !hasBitrate || gotBitrate != wantBitrate {
			t.Fatalf("%s MaxStreamingBitrate = %v, want %v", entry.quality, body["MaxStreamingBitrate"], wantBitrate)
		}
		profile, _ := body["DeviceProfile"].(map[string]any)
		profiles, _ := profile["TranscodingProfiles"].([]any)
		if len(profiles) != 1 {
			t.Fatalf("%s DeviceProfile = %#v", entry.quality, profile)
		}
		transcoding, _ := profiles[0].(map[string]any)
		if transcoding["Protocol"] != "hls" || transcoding["Container"] != "ts" || transcoding["Type"] != "Video" {
			t.Fatalf("%s transcoding profile = %#v", entry.quality, transcoding)
		}
	}
}

func TestJellyfinStopAndIdleExpiryCleanUpPlayback(t *testing.T) {
	fake := newPlaybackFake(t)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
	started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-stop", 1, "high", "", false)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	playSession := fake.lastSessionID()
	if err := service.StopPlayback("acct", libraryID, "movie-stop", "", 1, "high"); err != nil {
		t.Fatalf("stop: %v", err)
	}
	encodingRequests := fake.snapshotRequests("encoding")
	if len(encodingRequests) != 1 {
		t.Fatalf("ActiveEncodings calls = %d", len(encodingRequests))
	}
	deleteRequest := encodingRequests[0]
	if deleteRequest.Method != http.MethodDelete || deleteRequest.Query.Get("DeviceId") == "" ||
		deleteRequest.Query.Get("PlaySessionId") != playSession {
		t.Fatalf("ActiveEncodings request = %#v", deleteRequest)
	}
	if headerValue(deleteRequest.Header.Get("X-Emby-Authorization"), "DeviceId") == "" ||
		headerValue(deleteRequest.Header.Get("X-Emby-Authorization"), "Token") != fake.token {
		t.Fatalf("ActiveEncodings auth = %q", deleteRequest.Header.Get("X-Emby-Authorization"))
	}
	service.playbackMu.Lock()
	_, stillThere := service.playbacks[started.PlaybackID]
	service.playbackMu.Unlock()
	if stillThere {
		t.Fatal("stop did not drop playback")
	}

	// Idle expiry after ten minutes does the same cleanup.
	second, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-expire", 1, "high", "", false)
	if err != nil {
		t.Fatalf("second start: %v", err)
	}
	clock := time.Now()
	baseNow := service.now
	service.now = func() time.Time { return clock }
	t.Cleanup(func() { service.now = baseNow })
	clock = clock.Add(11 * time.Minute)
	if err := service.pruneExpiredPlaybacks(); err != nil {
		t.Fatalf("prune: %v", err)
	}
	service.playbackMu.Lock()
	_, expiredStillThere := service.playbacks[second.PlaybackID]
	service.playbackMu.Unlock()
	if expiredStillThere {
		t.Fatal("idle playback was not dropped")
	}
	if got := fake.encodingDeleteCount(); got != 2 {
		t.Fatalf("ActiveEncodings calls after expiry = %d, want 2", got)
	}
}

func TestJellyfinHSLSweeperExpiresIdlePlayback(t *testing.T) {
	fake := newPlaybackFake(t)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{
		PlaybackIdleTTL:       40 * time.Millisecond,
		PlaybackSweepInterval: 10 * time.Millisecond,
	})
	if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-sweep", 1, "high", "", false); err != nil {
		t.Fatalf("start: %v", err)
	}
	waitFor(t, 2*time.Second, func() bool { return fake.encodingDeleteCount() >= 1 })
	service.playbackMu.Lock()
	defer service.playbackMu.Unlock()
	if len(service.playbacks) != 0 {
		t.Fatalf("playbacks after sweep = %d", len(service.playbacks))
	}
}

func TestJellyfinStartPlaylistAuthFailureSkipsCleanup(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(fmt.Sprintf("playlist_%d", status), func(t *testing.T) {
			fake := newPlaybackFake(t)
			fake.playlistStatus = status
			service, store, libraryID, connectionID := seedPlaybackService(t, fake, Options{})
			if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-1", 1, "high", "", false); !errors.Is(err, ErrReauth) {
				t.Fatalf("start error = %v, want ErrReauth", err)
			}
			if got := fake.encodingDeleteCount(); got != 0 {
				t.Fatalf("ActiveEncodings cleanup calls = %d, want 0 after rejected token", got)
			}
			for _, request := range fake.requestSnapshot() {
				if request.Method == http.MethodDelete && request.Path == "/Videos/ActiveEncodings" {
					t.Fatalf("playlist auth failure sent cleanup request: %#v", request)
				}
			}
			connection, ok := store.Get("acct", connectionID)
			if !ok || !connection.NeedsReauth {
				t.Fatalf("connection needs_reauth = %#v", connection)
			}
			service.playbackMu.Lock()
			defer service.playbackMu.Unlock()
			if len(service.playbacks) != 0 {
				t.Fatalf("playbacks left after playlist reauth: %d", len(service.playbacks))
			}
		})
	}
}

func TestJellyfinPlaybackReauthMapsAndDropsPlayback(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(fmt.Sprintf("playbackinfo_%d", status), func(t *testing.T) {
			fake := newPlaybackFake(t)
			fake.playbackInfoStatus = status
			service, store, libraryID, connectionID := seedPlaybackService(t, fake, Options{})
			if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-1", 1, "high", "", false); !errors.Is(err, ErrReauth) {
				t.Fatalf("start error = %v, want ErrReauth", err)
			}
			connection, ok := store.Get("acct", connectionID)
			if !ok || !connection.NeedsReauth {
				t.Fatalf("connection needs_reauth = %#v", connection)
			}
			service.playbackMu.Lock()
			defer service.playbackMu.Unlock()
			if len(service.playbacks) != 0 {
				t.Fatalf("playbacks left after reauth: %d", len(service.playbacks))
			}
		})
	}
	t.Run("playlist_resource", func(t *testing.T) {
		fake := newPlaybackFake(t)
		service, store, libraryID, connectionID := seedPlaybackService(t, fake, Options{})
		started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-1", 1, "high", "", false)
		if err != nil {
			t.Fatal(err)
		}
		fake.mu.Lock()
		fake.playlistStatus = http.StatusForbidden
		fake.mu.Unlock()
		service.playbackMu.Lock()
		var variant string
		for id, resource := range service.playbacks[started.PlaybackID].resources {
			if resource.Ext == "m3u8" {
				variant = id
				break
			}
		}
		service.playbackMu.Unlock()
		if _, err := service.HLSPlaylist(context.Background(), "acct", libraryID, "movie-1", "", 1, "high", started.PlaybackID, variant, false); !errors.Is(err, ErrReauth) {
			t.Fatalf("variant error = %v, want ErrReauth", err)
		}
		connection, _ := store.Get("acct", connectionID)
		if !connection.NeedsReauth {
			t.Fatal("needs_reauth was not set")
		}
		if _, err := service.HLSPlaylist(context.Background(), "acct", libraryID, "movie-1", "", 1, "high", started.PlaybackID, variant, false); !errors.Is(err, ErrNotFound) {
			t.Fatalf("dropped playback error = %v, want ErrNotFound", err)
		}
	})
	t.Run("direct_stream", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.directStatus = http.StatusUnauthorized
		service, store, libraryID, connectionID := seedPlaybackService(t, fake, Options{})
		if _, err := service.OpenDirectStream(context.Background(), "acct", libraryID, "movie-1", "", http.MethodGet, "", ""); !errors.Is(err, ErrReauth) {
			t.Fatalf("direct error = %v, want ErrReauth", err)
		}
		connection, _ := store.Get("acct", connectionID)
		if !connection.NeedsReauth {
			t.Fatal("needs_reauth was not set")
		}
	})
}

func TestJellyfinPlaybackCapsAndCrossOriginAndBounds(t *testing.T) {
	t.Run("per_connection_cap", func(t *testing.T) {
		fake := newPlaybackFake(t)
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
		for index := 0; index < maximumStreamsPerConnection; index++ {
			itemID := fmt.Sprintf("movie-cap-%d", index)
			if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, itemID, 1, "high", "", false); err != nil {
				t.Fatalf("start %d: %v", index, err)
			}
		}
		if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-cap-over", 1, "high", "", false); !errors.Is(err, ErrTooManyStreams) {
			t.Fatalf("5th stream error = %v, want ErrTooManyStreams", err)
		}
		if err := service.StopPlayback("acct", libraryID, "movie-cap-0", "", 1, "high"); err != nil {
			t.Fatal(err)
		}
		if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-cap-after", 1, "high", "", false); err != nil {
			t.Fatalf("stream after stop: %v", err)
		}
	})
	t.Run("process_cap", func(t *testing.T) {
		fake := newPlaybackFake(t)
		var services []*Service
		var libraryIDs []string
		for index := 0; index < 4; index++ {
			service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
			services = append(services, service)
			libraryIDs = append(libraryIDs, libraryID)
			for item := 0; item < maximumStreamsPerConnection; item++ {
				itemID := fmt.Sprintf("proc-%d-%d", index, item)
				if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, itemID, 1, "high", "", false); err != nil {
					t.Fatalf("start %s: %v", itemID, err)
				}
			}
		}
		extra, _, extraLibrary, _ := seedPlaybackService(t, fake, Options{})
		if _, err := extra.StartPlaylist(context.Background(), "acct", extraLibrary, "proc-over", 1, "high", "", false); !errors.Is(err, ErrTooManyStreams) {
			t.Fatalf("17th stream error = %v, want ErrTooManyStreams", err)
		}
		_ = services
		_ = libraryIDs
	})
	t.Run("cross_origin_transcoding", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.transcodingURL = "https://evil.example/videos/{item}/main.m3u8"
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
		if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-cross", 1, "high", "", false); !errors.Is(err, ErrBadResponse) {
			t.Fatalf("cross-origin transcode error = %v, want ErrBadResponse", err)
		}
		for _, request := range fake.requestSnapshot() {
			if strings.Contains(request.Path, "main.m3u8") {
				t.Fatalf("cross-origin upstream URL was fetched: %#v", request)
			}
		}
	})
	t.Run("cross_origin_playlist_uri", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.playlistBody = func(path string, query url.Values) (int, []byte) {
			return http.StatusOK, []byte("#EXTM3U\nhttps://evil.example/segment.ts?api_key=x\n")
		}
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
		if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-evil", 1, "high", "", false); !errors.Is(err, ErrBadResponse) {
			t.Fatalf("cross-origin playlist error = %v, want ErrBadResponse", err)
		}
	})
	t.Run("playlist_size_and_timeout", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.playlistBody = func(path string, query url.Values) (int, []byte) {
			return http.StatusOK, []byte("#EXTM3U\n" + strings.Repeat("#EXT-X-COMMENT:0123456789abcdef\n", 40000))
		}
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
		if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-big", 1, "high", "", false); !errors.Is(err, ErrBadResponse) {
			t.Fatalf("oversize playlist error = %v, want ErrBadResponse", err)
		}

		fake2 := newPlaybackFake(t)
		fake2.playlistDelay = 150 * time.Millisecond
		service2, _, libraryID2, _ := seedPlaybackService(t, fake2, Options{PlaylistTimeout: 25 * time.Millisecond})
		started := time.Now()
		_, err := service2.StartPlaylist(context.Background(), "acct", libraryID2, "movie-slow", 1, "high", "", false)
		if err == nil || time.Since(started) > time.Second {
			t.Fatalf("timeout error = %v after %s", err, time.Since(started))
		}
	})
	t.Run("resource_cross_origin", func(t *testing.T) {
		fake := newPlaybackFake(t)
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
		started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-1", 1, "high", "", false)
		if err != nil {
			t.Fatal(err)
		}
		service.playbackMu.Lock()
		playback := service.playbacks[started.PlaybackID]
		playback.resources["bogus"] = jellyfinResource{URL: "https://evil.example/seg.ts", Ext: "ts"}
		service.playbackMu.Unlock()
		before := len(fake.requestSnapshot())
		if _, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-1", "", 1, "high", started.PlaybackID, "bogus", "ts", "", ""); !errors.Is(err, ErrNotFound) {
			t.Fatalf("cross-origin resource error = %v, want ErrNotFound", err)
		}
		for _, request := range fake.requestSnapshot()[before:] {
			if request.Path != "/Videos/ActiveEncodings" {
				t.Fatalf("cross-origin resource triggered upstream request %#v", request)
			}
		}
	})
}

func TestJellyfinSubtitlesCachingBoundsAndReauth(t *testing.T) {
	fake := newPlaybackFake(t)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
	clock := time.Unix(1000, 0)
	service.now = func() time.Time { return clock }
	data, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 2)
	if err != nil {
		t.Fatalf("subtitle: %v", err)
	}
	if !strings.Contains(string(data), "Hello") {
		t.Fatalf("subtitle body = %q", data)
	}
	subtitleRequests := fake.snapshotRequests("subtitle")
	if len(subtitleRequests) != 1 || subtitleRequests[0].Path != "/Videos/movie-1/ms-movie-1/Subtitles/2/Stream.vtt" ||
		subtitleRequests[0].Query.Get("api_key") != "" || subtitleRequests[0].Query.Get("Token") != "" {
		t.Fatalf("subtitle request = %#v", subtitleRequests)
	}
	if headerValue(subtitleRequests[0].Header.Get("X-Emby-Authorization"), "Token") != fake.token {
		t.Fatalf("subtitle auth = %q", subtitleRequests[0].Header.Get("X-Emby-Authorization"))
	}
	if fake.itemLookupCount() != 1 {
		t.Fatalf("item lookup hits = %d, want 1", fake.itemLookupCount())
	}
	if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 3); err != nil {
		t.Fatalf("second subtitle: %v", err)
	}
	if fake.itemLookupCount() != 1 {
		t.Fatalf("item lookup was not cached: %d", fake.itemLookupCount())
	}
	clock = clock.Add(6 * time.Minute)
	if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 2); err != nil {
		t.Fatalf("third subtitle: %v", err)
	}
	if fake.itemLookupCount() != 2 {
		t.Fatalf("item lookup after TTL = %d, want 2", fake.itemLookupCount())
	}

	t.Run("size_bound", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.subtitleBody = append([]byte("WEBVTT\n"), []byte(strings.Repeat("x", maximumSubtitleBytes+10))...)
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
		if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-big", 1); !errors.Is(err, ErrBadResponse) {
			t.Fatalf("oversize subtitle error = %v, want ErrBadResponse", err)
		}
	})
	t.Run("timeout_bound", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.subtitleDelay = 150 * time.Millisecond
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{SubtitleTimeout: 25 * time.Millisecond})
		started := time.Now()
		if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-slow", 1); err == nil || time.Since(started) > time.Second {
			t.Fatalf("subtitle timeout error = %v after %s", err, time.Since(started))
		}
	})
	t.Run("reauth", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.subtitleStatus = http.StatusUnauthorized
		service, store, libraryID, connectionID := seedPlaybackService(t, fake, Options{})
		if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 1); !errors.Is(err, ErrReauth) {
			t.Fatalf("subtitle reauth error = %v, want ErrReauth", err)
		}
		connection, _ := store.Get("acct", connectionID)
		if !connection.NeedsReauth {
			t.Fatal("needs_reauth was not set by subtitle 401")
		}
	})
	t.Run("image_content_type_rejected", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.subtitleContentType = "text/html"
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
		if _, err := service.Subtitle(context.Background(), "acct", libraryID, "movie-1", 1); !errors.Is(err, ErrBadResponse) {
			t.Fatalf("wrong subtitle content type error = %v, want ErrBadResponse", err)
		}
	})
}

// TestJellyfinPlaybackMapConcurrentAccessAndCaps drives the per-service
// playback map and the process-wide active playback counter from many
// goroutines so `go test -race` catches any unlocked map/entry access. It also
// checks the per-connection and per-process caps hold under contention and that
// stop, idle expiry and close return len(playbacks) and activeProcessPlaybacks
// to zero.
func TestJellyfinPlaybackMapConcurrentAccessAndCaps(t *testing.T) {
	// allowedError reports whether err is nil or one of the expected outcomes
	// (a cap, a playback dropped by a concurrent stop/expiry, or nothing to stop).
	allowedError := func(err error, expected ...error) bool {
		if err == nil {
			return true
		}
		for _, candidate := range expected {
			if errors.Is(err, candidate) {
				return true
			}
		}
		return false
	}

	t.Run("same_connection", func(t *testing.T) {
		if base := activeProcessPlaybacks.Load(); base != 0 {
			t.Fatalf("activeProcessPlaybacks before test = %d, want 0", base)
		}
		fake := newPlaybackFake(t)
		service, store, libraryID, connectionID := seedPlaybackService(t, fake, Options{
			PlaybackIdleTTL:       200 * time.Millisecond,
			PlaybackSweepInterval: 5 * time.Millisecond,
		})
		connection, ok := store.Get("acct", connectionID)
		if !ok {
			t.Fatal("seeded connection missing")
		}

		items := []string{"movie-race", "movie-race", "movie-race-1", "movie-race-2", "movie-race-3"}
		var failuresMu sync.Mutex
		var failures []string
		fail := func(format string, args ...any) {
			failuresMu.Lock()
			failures = append(failures, fmt.Sprintf(format, args...))
			failuresMu.Unlock()
		}
		reportFailures := func() {
			failuresMu.Lock()
			defer failuresMu.Unlock()
			if len(failures) > 0 {
				t.Fatalf("concurrent playback failures: %s", strings.Join(failures, "; "))
			}
		}

		var starts, variants, segments, capped atomic.Int64
		stop := make(chan struct{})

		var workers sync.WaitGroup
		for workerIndex := 0; workerIndex < 8; workerIndex++ {
			workers.Add(1)
			go func(index int) {
				defer workers.Done()
				android := index%2 == 0
				for iteration := 0; iteration < 12; iteration++ {
					itemID := items[(index+iteration)%len(items)]
					started, err := service.StartPlaylist(context.Background(), "acct", libraryID, itemID, 1, "high", "", android)
					if !allowedError(err, ErrTooManyStreams, ErrNotFound) {
						fail("StartPlaylist(%s) unexpected error: %v", itemID, err)
						continue
					}
					if err != nil {
						if errors.Is(err, ErrTooManyStreams) {
							capped.Add(1)
						}
						continue
					}
					starts.Add(1)

					// Read the opaque resource ids under the map's own lock, then
					// use them without holding it so other workers can race us.
					var variantID string
					service.playbackMu.Lock()
					if playback := service.playbacks[started.PlaybackID]; playback != nil {
						for id, resource := range playback.resources {
							if resource.Ext != "m3u8" {
								continue
							}
							if variantID == "" || strings.Contains(resource.URL, "variant.m3u8") {
								variantID = id
							}
							if strings.Contains(resource.URL, "variant.m3u8") {
								break
							}
						}
					}
					service.playbackMu.Unlock()

					if variantID != "" {
						_, err := service.HLSPlaylist(context.Background(), "acct", libraryID, itemID, "", 1, "high", started.PlaybackID, variantID, android)
						if !allowedError(err, ErrNotFound) {
							fail("HLSPlaylist(%s) unexpected error: %v", itemID, err)
						} else if err == nil {
							variants.Add(1)
						}
					}

					// Fetching the variant playlist registers its segments, so
					// look them up now and race media reads against stops.
					var segmentID, segmentExt string
					service.playbackMu.Lock()
					if playback := service.playbacks[started.PlaybackID]; playback != nil {
						for id, resource := range playback.resources {
							if resource.Ext != "ts" && resource.Ext != "m4s" {
								continue
							}
							// Skip the fMP4 init segment (URI="init.mp4"), which
							// shares the default "ts" resource extension.
							resourcePath := resource.URL
							if index := strings.IndexByte(resourcePath, '?'); index >= 0 {
								resourcePath = resourcePath[:index]
							}
							if strings.HasSuffix(resourcePath, ".ts") || strings.HasSuffix(resourcePath, ".m4s") {
								segmentID, segmentExt = id, resource.Ext
								break
							}
						}
					}
					service.playbackMu.Unlock()
					if segmentID != "" {
						response, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, itemID, "", 1, "high", started.PlaybackID, segmentID, segmentExt, "bytes=0-3", "")
						if !allowedError(err, ErrNotFound) {
							fail("OpenHLSMedia(%s) unexpected error: %v", itemID, err)
						} else if err == nil {
							_, _ = io.Copy(io.Discard, response.Body)
							response.Close()
							segments.Add(1)
						}
					}
					if iteration%3 == 0 {
						if err := service.StopPlayback("acct", libraryID, itemID, "", 1, "high"); !allowedError(err, ErrNotFound) {
							fail("StopPlayback(%s) unexpected error: %v", itemID, err)
						}
					}
				}
			}(workerIndex)
		}

		var loops sync.WaitGroup
		// Stop beacon loop: drops playbacks other goroutines are reading.
		loops.Add(1)
		go func() {
			defer loops.Done()
			for index := 0; index < 25; index++ {
				select {
				case <-stop:
					return
				default:
				}
				itemID := items[index%len(items)]
				if err := service.StopPlayback("acct", libraryID, itemID, "", 1, "high"); !allowedError(err, ErrNotFound) {
					fail("concurrent StopPlayback(%s) unexpected error: %v", itemID, err)
				}
				time.Sleep(time.Millisecond)
			}
		}()
		// Explicit prune alongside the sweeper goroutine started by reservePlayback.
		loops.Add(1)
		go func() {
			defer loops.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				if err := service.pruneExpiredPlaybacks(); err != nil {
					fail("pruneExpiredPlaybacks unexpected error: %v", err)
				}
				time.Sleep(time.Millisecond)
			}
		}()
		// cachedPlaybackInfo reads the same map for the direct-stream proxy.
		loops.Add(1)
		go func() {
			defer loops.Done()
			for counter := 0; ; counter++ {
				select {
				case <-stop:
					return
				default:
				}
				itemID := items[counter%len(items)]
				_, _ = service.cachedPlaybackInfo("acct", connection, libraryID, itemID, "")
				time.Sleep(time.Millisecond)
			}
		}()
		// Cap sampler: per-connection count and process count stay within bounds.
		loops.Add(1)
		go func() {
			defer loops.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				service.playbackMu.Lock()
				active := len(service.playbacks)
				perConnection := 0
				for _, playback := range service.playbacks {
					if playback.account == "acct" && playback.connectionID == connectionID {
						perConnection++
					}
				}
				service.playbackMu.Unlock()
				global := activeProcessPlaybacks.Load()
				if active > maximumStreamsPerConnection || perConnection > maximumStreamsPerConnection {
					fail("active playbacks = %d (connection %d), cap %d", active, perConnection, maximumStreamsPerConnection)
				}
				if global < 0 || global > maximumStreamsPerProcess {
					fail("active process playbacks = %d, cap %d", global, maximumStreamsPerProcess)
				}
				time.Sleep(time.Millisecond)
			}
		}()

		workers.Wait()
		close(stop)
		loops.Wait()
		reportFailures()

		if starts.Load() == 0 || capped.Load() == 0 {
			t.Fatalf("concurrent starts=%d capped=%d, want both > 0", starts.Load(), capped.Load())
		}
		if variants.Load() == 0 || segments.Load() == 0 {
			t.Fatalf("concurrent workload did not exercise playlists/segments: variants=%d segments=%d", variants.Load(), segments.Load())
		}

		// The sweeper (and the explicit prunes) expire whatever remains idle.
		waitFor(t, 5*time.Second, func() bool {
			service.playbackMu.Lock()
			defer service.playbackMu.Unlock()
			return len(service.playbacks) == 0
		})
		if leaked := activeProcessPlaybacks.Load(); leaked != 0 {
			t.Fatalf("activeProcessPlaybacks after idle expiry = %d, want 0", leaked)
		}
		if got := fake.encodingDeleteCount(); got == 0 {
			t.Fatal("stop or expiry never called ActiveEncodings")
		}
	})

	t.Run("process_cap_across_services", func(t *testing.T) {
		if base := activeProcessPlaybacks.Load(); base != 0 {
			t.Fatalf("activeProcessPlaybacks before subtest = %d, want 0", base)
		}
		fake := newPlaybackFake(t)
		const serviceCount = 5
		const startsPerService = 8
		services := make([]*Service, 0, serviceCount)
		libraries := make([]string, 0, serviceCount)
		for index := 0; index < serviceCount; index++ {
			service, _, libraryID, _ := seedPlaybackService(t, fake, Options{
				PlaybackIdleTTL:       30 * time.Second,
				PlaybackSweepInterval: 10 * time.Millisecond,
			})
			services = append(services, service)
			libraries = append(libraries, libraryID)
		}

		var failuresMu sync.Mutex
		var failures []string
		fail := func(format string, args ...any) {
			failuresMu.Lock()
			failures = append(failures, fmt.Sprintf(format, args...))
			failuresMu.Unlock()
		}
		var successes, capped atomic.Int64
		gate := make(chan struct{})
		var workers sync.WaitGroup
		for serviceIndex := 0; serviceIndex < serviceCount; serviceIndex++ {
			for workerIndex := 0; workerIndex < startsPerService; workerIndex++ {
				workers.Add(1)
				go func(si, wi int) {
					defer workers.Done()
					<-gate
					itemID := fmt.Sprintf("movie-cap-%d-%d", si, wi)
					_, err := services[si].StartPlaylist(context.Background(), "acct", libraries[si], itemID, 1, "high", "", false)
					switch {
					case err == nil:
						successes.Add(1)
					case errors.Is(err, ErrTooManyStreams):
						capped.Add(1)
					default:
						fail("StartPlaylist(%s) unexpected error: %v", itemID, err)
					}
				}(serviceIndex, workerIndex)
			}
		}
		close(gate)
		workers.Wait()

		failuresMu.Lock()
		if len(failures) > 0 {
			t.Fatalf("concurrent process-cap failures: %s", strings.Join(failures, "; "))
		}
		failuresMu.Unlock()

		// Every service gets its own per-connection cap of 4, so 20 calls pass
		// that gate; the process-wide cap of 16 lets exactly 16 through.
		if got := successes.Load(); got != maximumStreamsPerProcess {
			t.Fatalf("concurrent starts succeeded = %d, want %d", got, maximumStreamsPerProcess)
		}
		wantCapped := int64(serviceCount*startsPerService - maximumStreamsPerProcess)
		if got := capped.Load(); got != wantCapped {
			t.Fatalf("ErrTooManyStreams results = %d, want %d", got, wantCapped)
		}
		totalActive := 0
		for index, service := range services {
			service.playbackMu.Lock()
			active := len(service.playbacks)
			service.playbackMu.Unlock()
			if active > maximumStreamsPerConnection {
				t.Fatalf("service %d active playbacks = %d, cap %d", index, active, maximumStreamsPerConnection)
			}
			totalActive += active
		}
		if totalActive != maximumStreamsPerProcess {
			t.Fatalf("active playbacks across services = %d, want %d", totalActive, maximumStreamsPerProcess)
		}
		if global := activeProcessPlaybacks.Load(); global != maximumStreamsPerProcess {
			t.Fatalf("activeProcessPlaybacks = %d, want %d", global, maximumStreamsPerProcess)
		}

		for _, service := range services {
			service.Close()
		}
		for index, service := range services {
			service.playbackMu.Lock()
			active := len(service.playbacks)
			service.playbackMu.Unlock()
			if active != 0 {
				t.Fatalf("service %d playbacks after cleanup = %d, want 0", index, active)
			}
		}
		if leaked := activeProcessPlaybacks.Load(); leaked != 0 {
			t.Fatalf("activeProcessPlaybacks after cleanup = %d, want 0", leaked)
		}
	})
}
