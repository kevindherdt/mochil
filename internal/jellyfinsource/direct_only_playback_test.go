package jellyfinsource

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"mochil/internal/video"
)

type fakeEncoder struct {
	script   string
	capture  string
	pid      string
	launches string
	root     string
	hls      *video.HLSStore
}

func newFakeEncoder(t *testing.T, failing bool) *fakeEncoder {
	t.Helper()
	root := t.TempDir()
	capture := filepath.Join(root, "argv.txt")
	pid := filepath.Join(root, "pid.txt")
	launches := filepath.Join(root, "launches.txt")
	script := filepath.Join(root, "encoder.sh")
	failFlag := "0"
	if failing {
		failFlag = "1"
	}
	body := fmt.Sprintf(`#!/bin/sh
printf 'launch\n' >> %q
printf '%%s\n' "$@" > %q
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
if [ %q = "1" ]; then exit 1; fi
if [ -n "$seg" ]; then
  path=$(printf "$seg" "$start")
  dir=$(dirname "$path")
  printf 'fake-ts-bytes' > "$path"
  printf '#EXTM3U\n#EXT-X-VERSION:3\n#EXTINF:2.0,\nseg%%05d.ts\n#EXT-X-ENDLIST\n' "$start" > "$dir/_ffmpeg.m3u8"
fi
exec sleep 30
`, launches, capture, pid, failFlag)
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	hlsRoot := filepath.Join(root, "hls")
	hls, err := video.NewHLSStore(hlsRoot, script, 1<<20, 2, 1080, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hls.Close)
	return &fakeEncoder{script: script, capture: capture, pid: pid, launches: launches, root: hlsRoot, hls: hls}
}

func (e *fakeEncoder) launchCount(t *testing.T) int {
	t.Helper()
	data, err := os.ReadFile(e.launches)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(data), "launch\n")
}

func (e *fakeEncoder) args(t *testing.T) []string {
	t.Helper()
	waitFor(t, 2*time.Second, func() bool {
		_, err := os.Stat(e.capture)
		return err == nil
	})
	data, err := os.ReadFile(e.capture)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}

func (e *fakeEncoder) waitPid(t *testing.T) int {
	t.Helper()
	waitFor(t, 2*time.Second, func() bool {
		_, err := os.Stat(e.pid)
		return err == nil
	})
	data, err := os.ReadFile(e.pid)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("pid file %q: %v", data, err)
	}
	return pid
}

func (e *fakeEncoder) remoteDirectories(t *testing.T) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(e.root, "remote-*"))
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

func waitProcessGone(t *testing.T, pid int) {
	t.Helper()
	waitFor(t, 5*time.Second, func() bool {
		err := syscall.Kill(pid, 0)
		return errors.Is(err, syscall.ESRCH)
	})
}

func inputURL(t *testing.T, args []string) string {
	t.Helper()
	for index, arg := range args {
		if arg == "-i" && index+1 < len(args) {
			return args[index+1]
		}
	}
	t.Fatalf("no -i input in argv: %v", args)
	return ""
}

var remoteSegmentRoute = regexp.MustCompile(`/p/([0-9a-f]+)/([0-9a-f]+)\.ts`)

func TestJellyfinDirectOnlyPlaybackUsesMochilTranscodeAndKeepsTokenPrivate(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.directOnly = true
	fake.directBody = []byte("jellyfin-direct-stream-bytes")
	encoder := newFakeEncoder(t, false)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})

	started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-direct", 1, "high", "", false)
	if err != nil {
		t.Fatalf("start direct-only playlist: %v", err)
	}
	if started.PlaybackID == "" {
		t.Fatal("missing playback id")
	}
	playlist := string(started.Data)
	prefix := "/api/video-hls/" + url.PathEscape(libraryID) + "/movie-direct/1/high/p/" + started.PlaybackID + "/"
	if !strings.Contains(playlist, "#EXTM3U") || !strings.Contains(playlist, prefix) {
		t.Fatalf("rewritten playlist lacks route prefix %q: %s", prefix, playlist)
	}
	for _, forbidden := range []string{fake.server.URL, "127.0.0.1", fake.token, "static=true", "MediaSourceId", "PlaySessionId", "Token=", "api_key"} {
		if strings.Contains(playlist, forbidden) {
			t.Fatalf("playlist leaked %q: %s", forbidden, playlist)
		}
	}
	matches := remoteSegmentRoute.FindAllStringSubmatch(playlist, -1)
	if len(matches) == 0 {
		t.Fatalf("playlist has no segment routes: %s", playlist)
	}
	resourceID := matches[0][2]

	args := encoder.args(t)
	argv := strings.Join(args, " ")
	for _, forbidden := range []string{fake.token, fake.server.URL, "Token=", "api_key", "X-Emby-Authorization"} {
		if strings.Contains(argv, forbidden) {
			t.Fatalf("ffmpeg argv leaked %q: %v", forbidden, args)
		}
	}
	proxyURL := inputURL(t, args)
	if !strings.HasPrefix(proxyURL, "http://127.0.0.1:") || !strings.Contains(proxyURL, "/stream/") {
		t.Fatalf("ffmpeg input is not the loopback proxy: %q", proxyURL)
	}
	if !strings.Contains(argv, "-map 0:1") || !strings.Contains(argv, "-c:v libx264") {
		t.Fatalf("ffmpeg argv does not use the high quality profile/audio map: %v", args)
	}

	// The loopback proxy injects the Jellyfin auth header server-side and
	// streams the direct bytes without any whole-file buffering.
	response, err := http.Get(proxyURL)
	if err != nil {
		t.Fatalf("fetch loopback proxy: %v", err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "jellyfin-direct-stream-bytes" {
		t.Fatalf("proxy response = %d %q", response.StatusCode, body)
	}
	directRequests := fake.snapshotRequests("direct")
	if len(directRequests) < 2 {
		t.Fatalf("direct stream requests = %d, want preflight + proxy", len(directRequests))
	}
	for _, request := range directRequests {
		if request.Query.Get("static") != "true" || request.Query.Get("api_key") != "" || request.Query.Get("Token") != "" ||
			headerValue(request.Header.Get("X-Emby-Authorization"), "Token") != fake.token {
			t.Fatalf("direct stream upstream request = %#v", request)
		}
	}
	if directRequests[0].Header.Get("Range") != "bytes=0-0" {
		t.Fatalf("preflight range = %q", directRequests[0].Header.Get("Range"))
	}
	lastDirect := directRequests[len(directRequests)-1]
	if lastDirect.Query.Get("MediaSourceId") != "ms-movie-direct" || lastDirect.Query.Get("PlaySessionId") == "" {
		t.Fatalf("proxy direct query = %v", lastDirect.Query)
	}

	segment, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-direct", "", 1, "high", started.PlaybackID, resourceID, "ts", "", "")
	if err != nil {
		t.Fatalf("open fallback segment: %v", err)
	}
	segmentBody, _ := io.ReadAll(segment.Body)
	if segment.StatusCode != http.StatusOK || string(segmentBody) != "fake-ts-bytes" ||
		segment.Header.Get("Content-Type") != "video/mp2t" || segment.Header.Get("Accept-Ranges") != "bytes" {
		t.Fatalf("fallback segment = %d %q %#v", segment.StatusCode, segmentBody, segment.Header)
	}
	segment.Close()

	pid := encoder.waitPid(t)
	if err := service.StopPlayback("acct", libraryID, "movie-direct", "", 1, "high"); err != nil {
		t.Fatalf("stop playback: %v", err)
	}
	waitProcessGone(t, pid)
	waitFor(t, 5*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
	if fake.encodingDeleteCount() != 0 {
		t.Fatalf("fallback stop called Jellyfin ActiveEncodings %d times", fake.encodingDeleteCount())
	}
	if _, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-direct", "", 1, "high", started.PlaybackID, resourceID, "ts", "", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("segment after stop error = %v, want ErrNotFound", err)
	}
}

func TestJellyfinDirectOnlyIdleExpiryTerminatesAndCleansUp(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.directOnly = true
	encoder := newFakeEncoder(t, false)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{
		HLS:                   encoder.hls,
		PlaybackIdleTTL:       50 * time.Millisecond,
		PlaybackSweepInterval: 10 * time.Millisecond,
	})
	if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-expire", 1, "high", "", false); err != nil {
		t.Fatalf("start: %v", err)
	}
	pid := encoder.waitPid(t)
	waitProcessGone(t, pid)
	waitFor(t, 5*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
	service.playbackMu.Lock()
	active := len(service.playbacks)
	service.playbackMu.Unlock()
	if active != 0 {
		t.Fatalf("playbacks after idle expiry = %d", active)
	}
	if leaked := activeProcessPlaybacks.Load(); leaked != 0 {
		t.Fatalf("activeProcessPlaybacks after idle expiry = %d", leaked)
	}
}

func TestJellyfinDirectOnlyEncoderFailureCleansUpTempSegments(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.directOnly = true
	encoder := newFakeEncoder(t, true)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})
	started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-fail", 1, "high", "", false)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	args := encoder.args(t)
	if strings.Contains(strings.Join(args, " "), fake.token) {
		t.Fatalf("failing encoder argv leaked token: %v", args)
	}
	matches := remoteSegmentRoute.FindAllStringSubmatch(string(started.Data), -1)
	if len(matches) == 0 {
		t.Fatalf("playlist has no segment routes: %s", started.Data)
	}
	resourceID := matches[0][2]
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, openErr := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-fail", "", 1, "high", started.PlaybackID, resourceID, "ts", "", "")
		if openErr != nil {
			if !errors.Is(openErr, ErrNotReady) {
				t.Fatalf("failed segment error = %v, want ErrNotReady", openErr)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("failed encoder never surfaced an error")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if launches := encoder.launchCount(t); launches != 1 {
		t.Fatalf("failed encoder launches = %d, want 1", launches)
	}
	// Repeated segment requests during the failure backoff must fail fast
	// without respawning ffmpeg for every request.
	for attempt := 0; attempt < 5; attempt++ {
		if _, openErr := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-fail", "", 1, "high", started.PlaybackID, resourceID, "ts", "", ""); !errors.Is(openErr, ErrNotReady) {
			t.Fatalf("retry %d error = %v, want ErrNotReady", attempt, openErr)
		}
	}
	if launches := encoder.launchCount(t); launches != 1 {
		t.Fatalf("failed encoder relaunched %d times during backoff, want 1 total", launches)
	}
	waitFor(t, 5*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
	if err := service.StopPlayback("acct", libraryID, "movie-fail", "", 1, "high"); err != nil {
		t.Fatal(err)
	}
}

func TestJellyfinDirectOnlyFeatureLengthPlaylistStarts(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.directOnly = true
	const durationSeconds = 2 * 60 * 60
	itemID := "movie-feature-" + strings.Repeat("x", 50)
	if len(itemID) != 64 {
		t.Fatalf("feature item id length = %d, want 64", len(itemID))
	}
	fake.directRunTimeTicks = int64(durationSeconds * ticksPerSecond)
	encoder := newFakeEncoder(t, false)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})
	started, err := service.StartPlaylist(context.Background(), "acct", libraryID, itemID, 1, "high", "", false)
	if err != nil {
		t.Fatalf("feature-length direct-only playlist failed: %v", err)
	}
	playlist := string(started.Data)
	if len(playlist) <= maximumPlaylistBytes {
		t.Fatalf("feature-length playlist = %d bytes, expected more than the upstream cap %d", len(playlist), maximumPlaylistBytes)
	}
	prefix := "/api/video-hls/" + url.PathEscape(libraryID) + "/" + itemID + "/1/high/p/" + started.PlaybackID + "/"
	wantSegments := durationSeconds / 2
	if got := strings.Count(playlist, prefix); got != wantSegments {
		t.Fatalf("feature-length playlist routes = %d, want %d", got, wantSegments)
	}
	matches := remoteSegmentRoute.FindAllStringSubmatch(playlist, -1)
	if len(matches) != wantSegments {
		t.Fatalf("feature-length segment routes = %d, want %d", len(matches), wantSegments)
	}
	var lastResource, firstResource string
	service.playbackMu.Lock()
	if playback := service.playbacks[started.PlaybackID]; playback != nil {
		for id, resource := range playback.resources {
			switch resource.URL {
			case fmt.Sprintf("seg%05d.ts", wantSegments-1):
				lastResource = id
			case "seg00000.ts":
				firstResource = id
			}
		}
	}
	service.playbackMu.Unlock()
	if firstResource == "" || lastResource == "" {
		t.Fatalf("feature-length resource map first=%q last=%q", firstResource, lastResource)
	}
	first, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, itemID, "", 1, "high", started.PlaybackID, firstResource, "ts", "", "")
	if err != nil {
		t.Fatalf("open first feature segment: %v", err)
	}
	firstBody, _ := io.ReadAll(first.Body)
	first.Close()
	if string(firstBody) != "fake-ts-bytes" {
		t.Fatalf("first feature segment = %q", firstBody)
	}
	last, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, itemID, "", 1, "high", started.PlaybackID, lastResource, "ts", "", "")
	if err != nil {
		t.Fatalf("open last feature segment: %v", err)
	}
	lastBody, _ := io.ReadAll(last.Body)
	last.Close()
	if string(lastBody) != "fake-ts-bytes" {
		t.Fatalf("last feature segment = %q", lastBody)
	}
	if err := service.StopPlayback("acct", libraryID, itemID, "", 1, "high"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
}

func TestJellyfinDirectOnlyMidPlaybackReauthDoesNotRelaunch(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.directOnly = true
	fake.directRunTimeTicks = int64(120 * ticksPerSecond)
	encoder := newFakeEncoder(t, false)
	service, store, libraryID, connectionID := seedPlaybackService(t, fake, Options{HLS: encoder.hls})
	started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-reauth-mid", 1, "high", "", false)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	args := encoder.args(t)
	proxyURL := inputURL(t, args)
	if launches := encoder.launchCount(t); launches != 1 {
		t.Fatalf("initial launches = %d, want 1", launches)
	}
	fake.mu.Lock()
	fake.directStatus = http.StatusUnauthorized
	fake.mu.Unlock()
	response, err := http.Get(proxyURL)
	if err != nil {
		t.Fatalf("probe rejected proxy: %v", err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusBadGateway {
		t.Fatalf("rejected proxy status = %d, want 502", response.StatusCode)
	}
	connection, _ := store.Get("acct", connectionID)
	if !connection.NeedsReauth {
		t.Fatal("needs_reauth was not set after rejected direct stream")
	}
	var resourceID string
	service.playbackMu.Lock()
	if playback := service.playbacks[started.PlaybackID]; playback != nil {
		for id, resource := range playback.resources {
			if resource.URL == "seg00030.ts" {
				resourceID = id
				break
			}
		}
	}
	service.playbackMu.Unlock()
	if resourceID == "" {
		t.Fatal("seek segment was not registered in fallback playlist")
	}
	// The proxy observed Jellyfin rejecting the token. The first segment
	// request maps to reauth and drops the playback; later requests must fail
	// as gone without ever launching another encoder or upstream token use.
	if _, openErr := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-reauth-mid", "", 1, "high", started.PlaybackID, resourceID, "ts", "", ""); !errors.Is(openErr, ErrReauth) {
		t.Fatalf("segment after rejected token error = %v, want ErrReauth", openErr)
	}
	for attempt := 0; attempt < 4; attempt++ {
		if _, openErr := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-reauth-mid", "", 1, "high", started.PlaybackID, resourceID, "ts", "", ""); !errors.Is(openErr, ErrNotFound) {
			t.Fatalf("repeated segment after rejected token error = %v, want ErrNotFound", openErr)
		}
	}
	if launches := encoder.launchCount(t); launches != 1 {
		t.Fatalf("rejected token relaunched encoder: launches = %d, want 1", launches)
	}
	service.playbackMu.Lock()
	active := len(service.playbacks)
	service.playbackMu.Unlock()
	if active != 0 {
		t.Fatalf("playbacks after rejected token = %d, want 0", active)
	}
	waitFor(t, 5*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
}

func TestJellyfinDirectOnlyProxyAuthFlagStopsBeforeLaunch(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.directOnly = true
	fake.directRunTimeTicks = int64(120 * ticksPerSecond)
	encoder := newFakeEncoder(t, false)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})
	started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-proxy-auth", 1, "high", "", false)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	_ = encoder.args(t)
	var resourceID string
	var proxy *streamProxy
	service.playbackMu.Lock()
	if playback := service.playbacks[started.PlaybackID]; playback != nil {
		proxy = playback.proxy
		for id, resource := range playback.resources {
			if resource.URL == "seg00030.ts" {
				resourceID = id
				break
			}
		}
	}
	service.playbackMu.Unlock()
	if proxy == nil || resourceID == "" {
		t.Fatalf("missing proxy=%v resource=%q", proxy, resourceID)
	}
	// Simulate the window where the loopback proxy has already seen 401/403
	// but the connection flag has not been persisted yet.
	proxy.authFailed.Store(true)
	if _, openErr := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-proxy-auth", "", 1, "high", started.PlaybackID, resourceID, "ts", "", ""); !errors.Is(openErr, ErrReauth) {
		t.Fatalf("segment after proxy auth failure error = %v, want ErrReauth", openErr)
	}
	if launches := encoder.launchCount(t); launches != 1 {
		t.Fatalf("proxy auth failure launched encoder: launches = %d, want 1", launches)
	}
	service.playbackMu.Lock()
	active := len(service.playbacks)
	service.playbackMu.Unlock()
	if active != 0 {
		t.Fatalf("playbacks after proxy auth failure = %d, want 0", active)
	}
	waitFor(t, 5*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
}

func TestJellyfinDirectOnlyCapsErrorsAndTranscodingPreference(t *testing.T) {
	t.Run("caps", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.directOnly = true
		encoder := newFakeEncoder(t, false)
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})
		for index := 0; index < maximumStreamsPerConnection; index++ {
			itemID := fmt.Sprintf("movie-cap-%d", index)
			if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, itemID, 1, "high", "", false); err != nil {
				t.Fatalf("start %s: %v", itemID, err)
			}
		}
		if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-cap-over", 1, "high", "", false); !errors.Is(err, ErrTooManyStreams) {
			t.Fatalf("5th fallback stream error = %v, want ErrTooManyStreams", err)
		}
		for index := 0; index < maximumStreamsPerConnection; index++ {
			if err := service.StopPlayback("acct", libraryID, fmt.Sprintf("movie-cap-%d", index), "", 1, "high"); err != nil {
				t.Fatal(err)
			}
		}
		waitFor(t, 5*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
	})
	t.Run("reauth", func(t *testing.T) {
		fake := newPlaybackFake(t)
		fake.directOnly = true
		fake.directStatus = http.StatusUnauthorized
		encoder := newFakeEncoder(t, false)
		service, store, libraryID, connectionID := seedPlaybackService(t, fake, Options{HLS: encoder.hls})
		if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-reauth", 1, "high", "", false); !errors.Is(err, ErrReauth) {
			t.Fatalf("direct stream reauth error = %v, want ErrReauth", err)
		}
		connection, _ := store.Get("acct", connectionID)
		if !connection.NeedsReauth {
			t.Fatal("needs_reauth was not set")
		}
		if len(encoder.remoteDirectories(t)) != 0 {
			t.Fatal("failed preflight left a remote transcode directory")
		}
		service.playbackMu.Lock()
		defer service.playbackMu.Unlock()
		if len(service.playbacks) != 0 {
			t.Fatalf("playbacks after reauth = %d", len(service.playbacks))
		}
	})
	t.Run("upstream_errors", func(t *testing.T) {
		for _, tc := range []struct {
			status int
			want   error
		}{
			{http.StatusNotFound, ErrBadResponse},
			{http.StatusInternalServerError, ErrUnreachable},
		} {
			fake := newPlaybackFake(t)
			fake.directOnly = true
			fake.directStatus = tc.status
			encoder := newFakeEncoder(t, false)
			service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})
			if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-error", 1, "high", "", false); !errors.Is(err, tc.want) {
				t.Fatalf("direct status %d error = %v, want %v", tc.status, err, tc.want)
			}
			if len(encoder.remoteDirectories(t)) != 0 {
				t.Fatalf("status %d left a remote directory", tc.status)
			}
		}
	})
	t.Run("transcoding_url_still_preferred", func(t *testing.T) {
		fake := newPlaybackFake(t)
		encoder := newFakeEncoder(t, false)
		service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})
		started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-transcode", 1, "high", "", false)
		if err != nil {
			t.Fatalf("start: %v", err)
		}
		if !strings.Contains(string(started.Data), "/movie-transcode/1/high/p/") {
			t.Fatalf("playlist did not use the Jellyfin HLS proxy path: %s", started.Data)
		}
		if len(fake.snapshotRequests("direct")) != 0 {
			t.Fatal("Jellyfin transcoding server was sent a direct stream request")
		}
		if _, err := os.Stat(encoder.capture); !os.IsNotExist(err) {
			t.Fatalf("fallback ffmpeg ran even though Jellyfin offered TranscodingUrl: %v", err)
		}
	})
}

func TestJellyfinDirectOnlySegmentSeekRestartsTranscode(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.directOnly = true
	fake.directRunTimeTicks = int64(120 * ticksPerSecond)
	encoder := newFakeEncoder(t, false)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})
	started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-seek", 1, "high", "", false)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	_ = encoder.args(t)
	var resourceID string
	service.playbackMu.Lock()
	if playback := service.playbacks[started.PlaybackID]; playback != nil {
		for id, resource := range playback.resources {
			if resource.URL == "seg00030.ts" {
				resourceID = id
				break
			}
		}
	}
	service.playbackMu.Unlock()
	if resourceID == "" {
		t.Fatal("segment 30 was not registered in the fallback playlist")
	}
	response, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-seek", "", 1, "high", started.PlaybackID, resourceID, "ts", "", "")
	if err != nil {
		t.Fatalf("open seeked segment: %v", err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Close()
	if string(body) != "fake-ts-bytes" {
		t.Fatalf("seeked segment body = %q", body)
	}
	waitFor(t, 2*time.Second, func() bool {
		data, err := os.ReadFile(encoder.capture)
		return err == nil && strings.Contains(string(data), "-start_number\n30") && strings.Contains(string(data), "-ss\n60")
	})
	if err := service.StopPlayback("acct", libraryID, "movie-seek", "", 1, "high"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
}

func TestJellyfinDirectOnlyPlaybackConcurrentAccess(t *testing.T) {
	if base := activeProcessPlaybacks.Load(); base != 0 {
		t.Fatalf("activeProcessPlaybacks before test = %d, want 0", base)
	}
	fake := newPlaybackFake(t)
	fake.directOnly = true
	encoder := newFakeEncoder(t, false)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{
		HLS:                   encoder.hls,
		PlaybackIdleTTL:       120 * time.Millisecond,
		PlaybackSweepInterval: 10 * time.Millisecond,
	})
	items := []string{"movie-race-0", "movie-race-1", "movie-race-2"}
	allowed := func(err error) bool {
		return err == nil || errors.Is(err, ErrTooManyStreams) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrNotReady)
	}
	var failuresMu sync.Mutex
	var failures []string
	fail := func(format string, args ...any) {
		failuresMu.Lock()
		failures = append(failures, fmt.Sprintf(format, args...))
		failuresMu.Unlock()
	}
	var started atomic.Int64
	var workers sync.WaitGroup
	for worker := 0; worker < 6; worker++ {
		workers.Add(1)
		go func(index int) {
			defer workers.Done()
			for iteration := 0; iteration < 5; iteration++ {
				itemID := items[(index+iteration)%len(items)]
				playlist, err := service.StartPlaylist(context.Background(), "acct", libraryID, itemID, 1, "high", "", index%2 == 0)
				if !allowed(err) {
					fail("StartPlaylist(%s): %v", itemID, err)
					continue
				}
				if err != nil {
					continue
				}
				started.Add(1)
				var resourceID string
				service.playbackMu.Lock()
				if playback := service.playbacks[playlist.PlaybackID]; playback != nil {
					for id, resource := range playback.resources {
						if resource.Ext == "ts" {
							resourceID = id
							break
						}
					}
				}
				service.playbackMu.Unlock()
				if resourceID != "" {
					response, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, itemID, "", 1, "high", playlist.PlaybackID, resourceID, "ts", "", "")
					if !allowed(err) {
						fail("OpenHLSMedia(%s): %v", itemID, err)
					} else if err == nil {
						_, _ = io.Copy(io.Discard, response.Body)
						response.Close()
					}
				}
				if iteration%2 == 0 {
					if err := service.StopPlayback("acct", libraryID, itemID, "", 1, "high"); !allowed(err) {
						fail("StopPlayback(%s): %v", itemID, err)
					}
				}
			}
		}(worker)
	}
	workers.Wait()
	failuresMu.Lock()
	if len(failures) > 0 {
		t.Fatalf("concurrent fallback failures: %s", strings.Join(failures, "; "))
	}
	failuresMu.Unlock()
	if started.Load() == 0 {
		t.Fatal("concurrent workload never started a fallback transcode")
	}
	waitFor(t, 10*time.Second, func() bool {
		service.playbackMu.Lock()
		defer service.playbackMu.Unlock()
		return len(service.playbacks) == 0
	})
	if leaked := activeProcessPlaybacks.Load(); leaked != 0 {
		t.Fatalf("activeProcessPlaybacks after cleanup = %d, want 0", leaked)
	}
	waitFor(t, 10*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
}
