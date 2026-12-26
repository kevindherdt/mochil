package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"mochil/internal/jellyfinsource"
	"mochil/internal/video"
)

type directOnlyEncoder struct {
	capture string
	pid     string
	root    string
	hls     *video.HLSStore
}

func newDirectOnlyEncoder(t *testing.T, failing bool) *directOnlyEncoder {
	t.Helper()
	root := t.TempDir()
	capture := filepath.Join(root, "argv.txt")
	pid := filepath.Join(root, "pid.txt")
	script := filepath.Join(root, "encoder.sh")
	failFlag := "0"
	if failing {
		failFlag = "1"
	}
	// The recorded argv and pid are written to a temporary name and renamed into place: a plain
	// redirection creates the target file before its contents are complete, so a reader that only
	// waits for the path to appear can observe a half-written argument list.
	body := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %q
mv %q %q
start=0
seg=""
while [ $# -gt 0 ]; do
  case "$1" in
    -start_number) start="$2"; shift 2 ;;
    -hls_segment_filename) seg="$2"; shift 2 ;;
    *) shift ;;
  esac
done
echo $$ > %q
mv %q %q
if [ %q = "1" ]; then exit 1; fi
if [ -n "$seg" ]; then
  path=$(printf "$seg" "$start")
  dir=$(dirname "$path")
  printf 'fake-ts-bytes' > "$path"
  printf '#EXTM3U\n#EXT-X-VERSION:3\n#EXTINF:2.0,\nseg%%05d.ts\n#EXT-X-ENDLIST\n' "$start" > "$dir/_ffmpeg.m3u8"
fi
exec sleep 30
`, capture+".tmp", capture+".tmp", capture, pid+".tmp", pid+".tmp", pid, failFlag)
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	hlsRoot := filepath.Join(root, "hls")
	hls, err := video.NewHLSStore(hlsRoot, script, 1<<20, 2, 1080, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hls.Close)
	return &directOnlyEncoder{capture: capture, pid: pid, root: hlsRoot, hls: hls}
}

func waitDirectOnly(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if condition() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("condition was not met before timeout (%s)", timeout)
		}
		// Poll interval inside this wait-for-condition helper, not a fixed
		// wait for the process to have finished something.
		time.Sleep(10 * time.Millisecond)
	}
}

func (e *directOnlyEncoder) waitArgs(t *testing.T) []string {
	t.Helper()
	waitDirectOnly(t, 30*time.Second, func() bool {
		_, err := os.Stat(e.capture)
		return err == nil
	})
	data, err := os.ReadFile(e.capture)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}

func (e *directOnlyEncoder) waitPid(t *testing.T) int {
	t.Helper()
	waitDirectOnly(t, 30*time.Second, func() bool {
		_, err := os.Stat(e.pid)
		return err == nil
	})
	data, err := os.ReadFile(e.pid)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

func (e *directOnlyEncoder) remoteDirectories(t *testing.T) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(e.root, "remote-*"))
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

func waitDirectOnlyProcessGone(t *testing.T, pid int) {
	t.Helper()
	waitDirectOnly(t, 30*time.Second, func() bool {
		return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
	})
}

func directOnlyInputURL(t *testing.T, args []string) string {
	t.Helper()
	for index, arg := range args {
		if arg == "-i" && index+1 < len(args) {
			return args[index+1]
		}
	}
	t.Fatalf("no -i input in argv: %v", args)
	return ""
}

func TestJellyfinSourceDirectOnlyFallbackPlaybackStopAndNoLeak(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	fake.directOnly = true
	encoder := newDirectOnlyEncoder(t, false)
	handler, connectionID := newWebPlaybackHandlerWithHLS(t, fake, jellyfinsource.Options{}, encoder.hls)
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	escapedMovies := url.PathEscape(moviesLibrary)
	indexPath := "/api/video-hls/" + escapedMovies + "/movie-direct/1/index.m3u8"

	master := webPlaybackDo(handler, http.MethodGet, indexPath, "", nil)
	if master.Code != http.StatusOK {
		t.Fatalf("direct-only playlist = %d %s", master.Code, master.Body.String())
	}
	if master.Header().Get("Content-Type") != "application/vnd.apple.mpegurl" ||
		master.Header().Get("Cache-Control") != "no-store, max-age=0" {
		t.Fatalf("direct-only playlist headers = %v", master.Header())
	}
	playlist := master.Body.String()
	for _, forbidden := range []string{fake.server.URL, "127.0.0.1", fake.token, "static=true", "api_key", "Token=", "MediaSourceId", "PlaySessionId"} {
		if strings.Contains(playlist, forbidden) || strings.Contains(fmt.Sprint(master.Header()), forbidden) {
			t.Fatalf("direct-only playlist leaked %q: body=%s headers=%v", forbidden, playlist, master.Header())
		}
	}
	wantPrefix := "/api/video-hls/" + escapedMovies + "/movie-direct/1/high/p/"
	if !strings.Contains(playlist, wantPrefix) {
		t.Fatalf("playlist lacks fallback route prefix %q: %s", wantPrefix, playlist)
	}
	routes := jellyfinPlaylistRoutePattern.FindAllString(playlist, -1)
	if len(routes) == 0 {
		t.Fatalf("playlist has no segment routes: %s", playlist)
	}
	segmentRoute := routes[0]

	args := encoder.waitArgs(t)
	argv := strings.Join(args, " ")
	for _, forbidden := range []string{fake.token, fake.server.URL, "Token=", "api_key", "X-Emby-Authorization"} {
		if strings.Contains(argv, forbidden) {
			t.Fatalf("ffmpeg argv leaked %q: %v", forbidden, args)
		}
	}
	proxyURL := directOnlyInputURL(t, args)
	if !strings.HasPrefix(proxyURL, "http://127.0.0.1:") || !strings.Contains(proxyURL, "/stream/") {
		t.Fatalf("ffmpeg input is not the loopback proxy: %q", proxyURL)
	}
	proxyResponse, err := http.Get(proxyURL)
	if err != nil {
		t.Fatalf("fetch proxy: %v", err)
	}
	proxyBody, _ := io.ReadAll(proxyResponse.Body)
	proxyResponse.Body.Close()
	if proxyResponse.StatusCode != http.StatusOK || string(proxyBody) != "0123456789abcdefghij" {
		t.Fatalf("proxy response = %d %q", proxyResponse.StatusCode, proxyBody)
	}
	directRequests := fake.snapshot("direct")
	if len(directRequests) < 2 {
		t.Fatalf("direct requests = %d, want preflight + proxy", len(directRequests))
	}
	lastDirect := directRequests[len(directRequests)-1]
	if lastDirect.Query.Get("static") != "true" || lastDirect.Query.Get("api_key") != "" ||
		lastDirect.Query.Get("Token") != "" ||
		webHeaderValue(lastDirect.Header.Get("X-Emby-Authorization"), "Token") != fake.token {
		t.Fatalf("direct upstream request = %#v", lastDirect)
	}

	// Fallback segments are local temp files, served with Range support.
	segment := webPlaybackDo(handler, http.MethodGet, segmentRoute, "", map[string]string{"Range": "bytes=0-3"})
	if segment.Code != http.StatusPartialContent || segment.Body.String() != "fake" {
		t.Fatalf("fallback segment range = %d %q", segment.Code, segment.Body.String())
	}
	if segment.Header().Get("Content-Type") != "video/mp2t" ||
		segment.Header().Get("Cache-Control") != "private, max-age=3600" {
		t.Fatalf("fallback segment headers = %v", segment.Header())
	}
	for _, forbidden := range []string{fake.token, fake.server.URL, "127.0.0.1", "upstream-cookie", "upstream-response-secret"} {
		if strings.Contains(segment.Body.String(), forbidden) || strings.Contains(fmt.Sprint(segment.Header()), forbidden) {
			t.Fatalf("fallback segment leaked %q", forbidden)
		}
	}

	// Android requests keep their own prefix for the same fallback transcode.
	android := webPlaybackDo(handler, http.MethodGet, indexPath, "", map[string]string{"X-Mochil-Android-Video": "1"})
	if android.Code != http.StatusOK || !strings.Contains(android.Body.String(), "/api/android/v1/video-hls/"+escapedMovies+"/movie-direct/1/high/p/") {
		t.Fatalf("android fallback playlist = %d %s", android.Code, android.Body.String())
	}
	if strings.Contains(android.Body.String(), `"/api/video-hls/`) {
		t.Fatalf("android fallback playlist mixed browser prefix: %s", android.Body.String())
	}

	pid := encoder.waitPid(t)
	stop := webPlaybackDo(handler, http.MethodPost, indexPath, "", nil)
	if stop.Code != http.StatusNoContent {
		t.Fatalf("stop beacon = %d %s", stop.Code, stop.Body.String())
	}
	waitDirectOnlyProcessGone(t, pid)
	waitDirectOnly(t, 30*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
	if fake.encodingCount() != 0 {
		t.Fatalf("fallback stop called Jellyfin ActiveEncodings %d times", fake.encodingCount())
	}
	afterStop := webPlaybackDo(handler, http.MethodGet, segmentRoute, "", nil)
	if afterStop.Code != http.StatusNotFound {
		t.Fatalf("segment after stop = %d %s, want 404", afterStop.Code, afterStop.Body.String())
	}
}

func TestJellyfinSourceDirectOnlyFallbackExpiryReauthAndCaps(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	t.Run("idle_expiry", func(t *testing.T) {
		fake := newWebPlaybackFake(t)
		fake.directOnly = true
		encoder := newDirectOnlyEncoder(t, false)
		handler, connectionID := newWebPlaybackHandlerWithHLS(t, fake, jellyfinsource.Options{
			PlaybackIdleTTL:       time.Second,
			PlaybackSweepInterval: 10 * time.Millisecond,
		}, encoder.hls)
		path := "/api/video-hls/" + url.PathEscape("jellyfin-srv:"+connectionID+":view-movies") + "/movie-expire/1/index.m3u8"
		response := webPlaybackDo(handler, http.MethodGet, path, "", nil)
		if response.Code != http.StatusOK {
			t.Fatalf("start = %d %s", response.Code, response.Body.String())
		}
		pid := encoder.waitPid(t)
		waitDirectOnlyProcessGone(t, pid)
		waitDirectOnly(t, 30*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
	})
	t.Run("reauth", func(t *testing.T) {
		fake := newWebPlaybackFake(t)
		fake.directOnly = true
		fake.directStatus = http.StatusUnauthorized
		encoder := newDirectOnlyEncoder(t, false)
		handler, connectionID := newWebPlaybackHandlerWithHLS(t, fake, jellyfinsource.Options{}, encoder.hls)
		path := "/api/video-hls/" + url.PathEscape("jellyfin-srv:"+connectionID+":view-movies") + "/movie-reauth/1/index.m3u8"
		response := webPlaybackDo(handler, http.MethodGet, path, "", nil)
		if response.Code != http.StatusBadGateway || !strings.Contains(response.Body.String(), `"code":"jellyfin_reauth"`) {
			t.Fatalf("fallback reauth = %d %s", response.Code, response.Body.String())
		}
		for _, forbidden := range []string{fake.token, fake.server.URL, "upstream"} {
			if strings.Contains(response.Body.String(), forbidden) {
				t.Fatalf("fallback reauth leaked %q: %s", forbidden, response.Body.String())
			}
		}
		connections := webPlaybackDo(handler, http.MethodGet, "/api/jellyfin/connections", "", nil)
		if connections.Code != http.StatusOK || !strings.Contains(connections.Body.String(), `"status":"reauth"`) {
			t.Fatalf("connection status = %d %s", connections.Code, connections.Body.String())
		}
		if _, err := os.Stat(encoder.capture); !os.IsNotExist(err) {
			t.Fatalf("ffmpeg ran despite rejected direct stream: %v", err)
		}
	})
	t.Run("caps", func(t *testing.T) {
		fake := newWebPlaybackFake(t)
		fake.directOnly = true
		encoder := newDirectOnlyEncoder(t, false)
		handler, connectionID := newWebPlaybackHandlerWithHLS(t, fake, jellyfinsource.Options{}, encoder.hls)
		escaped := url.PathEscape("jellyfin-srv:" + connectionID + ":view-movies")
		for index := 0; index < 4; index++ {
			path := fmt.Sprintf("/api/video-hls/%s/movie-cap-%d/1/index.m3u8", escaped, index)
			response := webPlaybackDo(handler, http.MethodGet, path, "", nil)
			if response.Code != http.StatusOK {
				t.Fatalf("fallback stream %d = %d %s", index, response.Code, response.Body.String())
			}
		}
		fifth := webPlaybackDo(handler, http.MethodGet, "/api/video-hls/"+escaped+"/movie-cap-5/1/index.m3u8", "", nil)
		if fifth.Code != http.StatusServiceUnavailable || !strings.Contains(fifth.Body.String(), "Too many Jellyfin streams are open") {
			t.Fatalf("5th fallback stream = %d %q", fifth.Code, fifth.Body.String())
		}
		for index := 0; index < 4; index++ {
			path := fmt.Sprintf("/api/video-hls/%s/movie-cap-%d/1/index.m3u8", escaped, index)
			if stop := webPlaybackDo(handler, http.MethodPost, path, "", nil); stop.Code != http.StatusNoContent {
				t.Fatalf("stop %d = %d", index, stop.Code)
			}
		}
		waitDirectOnly(t, 30*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
	})
	t.Run("feature_length", func(t *testing.T) {
		fake := newWebPlaybackFake(t)
		fake.directOnly = true
		const durationSeconds = 2 * 60 * 60
		fake.directRunTimeTicks = int64(durationSeconds * 10_000_000)
		encoder := newDirectOnlyEncoder(t, false)
		handler, connectionID := newWebPlaybackHandlerWithHLS(t, fake, jellyfinsource.Options{}, encoder.hls)
		escaped := url.PathEscape("jellyfin-srv:" + connectionID + ":view-movies")
		itemID := "movie-feature-" + strings.Repeat("x", 50)
		path := "/api/video-hls/" + escaped + "/" + itemID + "/1/index.m3u8"
		response := webPlaybackDo(handler, http.MethodGet, path, "", nil)
		if response.Code != http.StatusOK {
			t.Fatalf("feature-length fallback playlist = %d %s", response.Code, response.Body.String())
		}
		playlist := response.Body.String()
		if len(playlist) <= 512<<10 {
			t.Fatalf("feature-length playlist = %d bytes, expected over the upstream cap", len(playlist))
		}
		routes := jellyfinPlaylistRoutePattern.FindAllString(playlist, -1)
		if len(routes) != durationSeconds/2 {
			t.Fatalf("feature-length fallback routes = %d, want %d", len(routes), durationSeconds/2)
		}
		if stop := webPlaybackDo(handler, http.MethodPost, path, "", nil); stop.Code != http.StatusNoContent {
			t.Fatalf("stop feature-length fallback = %d %s", stop.Code, stop.Body.String())
		}
		waitDirectOnly(t, 30*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
	})
}

func TestJellyfinSourceDirectOnlyVideoViewsKeepIOSRule(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebPlaybackFake(t)
	fake.itemHandler = func(query url.Values) (int, any) {
		return 200, map[string]any{
			"Items": []any{
				webItemJSON("movie-direct-only", "Direct Only", map[string]any{
					"MediaSources": []any{
						map[string]any{
							"Id":        "source-direct",
							"Container": "mkv",
							"MediaStreams": []any{
								map[string]any{"Index": 0, "Type": "Video", "Codec": "hevc"},
								map[string]any{"Index": 1, "Type": "Audio", "Codec": "truehd", "IsDefault": true},
							},
						},
					},
				}),
			},
			"TotalRecordCount": 1,
		}
	}
	handler, connectionID := newWebPlaybackHandler(t, fake, jellyfinsource.Options{})
	moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
	path := "/api/videos?library=" + url.QueryEscape(moviesLibrary)
	wantHLS := "/api/video-hls/" + moviesLibrary + "/movie-direct-only/1/index.m3u8"
	for _, userAgent := range []string{
		"",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Safari/604.1",
	} {
		headers := map[string]string{}
		if userAgent != "" {
			headers["User-Agent"] = userAgent
		}
		response := webPlaybackDo(handler, http.MethodGet, path, "", headers)
		if response.Code != http.StatusOK {
			t.Fatalf("videos = %d %s", response.Code, response.Body.String())
		}
		var items []map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
			t.Fatal(err)
		}
		if len(items) != 1 {
			t.Fatalf("items = %d", len(items))
		}
		if _, present := items[0]["stream_url"]; present {
			t.Fatalf("UA %q received stream_url for MKV/HEVC direct-only item: %#v", userAgent, items[0])
		}
		if items[0]["hls_url"] != wantHLS {
			t.Fatalf("UA %q hls_url = %#v, want %q", userAgent, items[0]["hls_url"], wantHLS)
		}
	}
}
