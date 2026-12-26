package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"mochil/internal/jellyfinsource"
)

func webAIOPlaybackSources(id string) []any {
	return []any{map[string]any{
		"Id":                  "ms-" + id,
		"Container":           "mkv",
		"RunTimeTicks":        int64(120 * 10_000_000),
		"SupportsDirectPlay":  true,
		"SupportsTranscoding": false,
		"TranscodingUrl":      "",
		"MediaStreams": []any{
			map[string]any{"Index": 0, "Type": "Video", "Codec": "hevc", "Width": 1920, "Height": 1080},
			map[string]any{"Index": 1, "Type": "Audio", "Codec": "ac3", "Channels": 6, "Language": "eng", "Title": "English"},
			map[string]any{"Index": 2, "Type": "Audio", "Codec": "aac", "Channels": 2, "Language": "jpn", "Title": "Japanese", "IsDefault": true},
		},
	}}
}

func TestJellyfinSourceDirectOnlyAudioIndexPlaybackHTTP(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	for _, tc := range []struct {
		name       string
		audioIndex int
		wantMap    string
	}{
		{"valid default audio index", 2, "-map 0:2"},
		{"missing audio index falls back to default", 0, "-map 0:2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := newWebPlaybackFake(t)
			fake.directOnly = true
			fake.directSources = webAIOPlaybackSources("movie-aio")
			encoder := newDirectOnlyEncoder(t, false)
			handler, connectionID := newWebPlaybackHandlerWithHLS(t, fake, jellyfinsource.Options{}, encoder.hls)
			moviesLibrary := "jellyfin-srv:" + connectionID + ":view-movies"
			escapedMovies := url.PathEscape(moviesLibrary)
			indexPath := fmt.Sprintf("/api/video-hls/%s/movie-aio/%d/index.m3u8", escapedMovies, tc.audioIndex)

			master := webPlaybackDo(handler, http.MethodGet, indexPath, "", nil)
			if master.Code != http.StatusOK {
				t.Fatalf("playback = %d %s", master.Code, master.Body.String())
			}
			playlist := master.Body.String()
			wantPrefix := fmt.Sprintf("/api/video-hls/%s/movie-aio/%d/high/p/", escapedMovies, tc.audioIndex)
			if !strings.Contains(playlist, wantPrefix) {
				t.Fatalf("playlist lacks prefix %q: %s", wantPrefix, playlist)
			}
			args := encoder.waitArgs(t)
			if argv := strings.Join(args, " "); !strings.Contains(argv, tc.wantMap) {
				t.Fatalf("ffmpeg argv missing %q: %s", tc.wantMap, argv)
			}
			routes := jellyfinPlaylistRoutePattern.FindAllString(playlist, -1)
			if len(routes) == 0 {
				t.Fatalf("playlist has no segment routes: %s", playlist)
			}
			segment := webPlaybackDo(handler, http.MethodGet, routes[0], "", nil)
			if segment.Code != http.StatusOK || segment.Body.String() != "fake-ts-bytes" {
				t.Fatalf("segment = %d %q", segment.Code, segment.Body.String())
			}
			pid := encoder.waitPid(t)
			stop := webPlaybackDo(handler, http.MethodPost, indexPath, "", nil)
			if stop.Code != http.StatusNoContent {
				t.Fatalf("stop = %d %s", stop.Code, stop.Body.String())
			}
			waitDirectOnlyProcessGone(t, pid)
			waitDirectOnly(t, 30*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
		})
	}
}
