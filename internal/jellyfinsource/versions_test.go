package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func directOnlyVersionSources() []any {
	return []any{
		map[string]any{
			"Id":                  "src-qhd",
			"Name":                "✨ QHD\n🎬 Overdrive\n📦 1.36 GB\n🏷️ NFG",
			"Container":           "mkv",
			"RunTimeTicks":        int64(120 * ticksPerSecond),
			"SupportsDirectPlay":  true,
			"SupportsTranscoding": false,
			"TranscodingUrl":      "",
			"MediaStreams": []any{
				map[string]any{"Index": 0, "Type": "Video", "Codec": "hevc", "Width": 2560, "Height": 1440},
				map[string]any{"Index": 1, "Type": "Audio", "Codec": "truehd", "Channels": 8, "Language": "eng", "IsDefault": true},
				map[string]any{"Index": 2, "Type": "Audio", "Codec": "ac3", "Channels": 6, "Language": "eng"},
			},
		},
		map[string]any{
			"Id":                  "src-1080",
			"Name":                "1080p WEB-DL\n📦 2.10 GB",
			"Container":           "mp4",
			"RunTimeTicks":        int64(120 * ticksPerSecond),
			"SupportsDirectPlay":  true,
			"SupportsTranscoding": false,
			"TranscodingUrl":      "",
			"MediaStreams": []any{
				map[string]any{"Index": 0, "Type": "Video", "Codec": "h264", "Width": 1920, "Height": 1080},
				map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "Channels": 2, "Language": "eng", "IsDefault": true},
				map[string]any{"Index": 2, "Type": "Audio", "Codec": "aac", "Channels": 2, "Language": "jpn"},
			},
		},
		map[string]any{
			"Id":                  "src-720",
			"Name":                "",
			"Container":           "mkv",
			"RunTimeTicks":        int64(120 * ticksPerSecond),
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

func TestJellyfinItemDetailVersionsFromMediaSources(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.itemSources = directOnlyVersionSources()
	fake.itemType = "Movie"
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})

	item, err := service.Item(context.Background(), "acct", libraryID, "movie-versions")
	if err != nil {
		t.Fatalf("item lookup: %v", err)
	}
	if len(item.Versions) != 3 {
		t.Fatalf("versions = %#v, want 3", item.Versions)
	}
	want := []MediaSourceVersion{
		{ID: "src-qhd", Label: "✨ QHD · 🎬 Overdrive · 📦 1.36 GB · 🏷️ NFG"},
		{ID: "src-1080", Label: "1080p WEB-DL · 📦 2.10 GB"},
		{ID: "src-720", Label: "mkv"},
	}
	for index, expected := range want {
		if item.Versions[index] != expected {
			t.Fatalf("version[%d] = %#v, want %#v", index, item.Versions[index], expected)
		}
	}
	if len([]rune(item.Versions[0].Label)) > maximumVersionLabelRunes {
		t.Fatalf("label not bounded: %q", item.Versions[0].Label)
	}

	// A single MediaSource keeps the old default and exposes no picker list.
	fake.mu.Lock()
	fake.itemSources = directOnlyVersionSources()[:1]
	fake.mu.Unlock()
	single, err := service.Item(context.Background(), "acct", libraryID, "movie-single")
	if err != nil {
		t.Fatalf("single-source item lookup: %v", err)
	}
	if len(single.Versions) != 0 {
		t.Fatalf("single-source versions = %#v, want none", single.Versions)
	}
}

func TestMediaSourceVersionsBoundsLabelsAndSkipsEmptyIDs(t *testing.T) {
	sources := []mediaSourceDTO{
		{ID: "", Name: "missing id"},
		{ID: "a", Name: strings.Repeat("x", 200)},
		{ID: "b", Name: "second"},
		{ID: "b", Name: "duplicate"},
	}
	versions := mediaSourceVersions(sources)
	if len(versions) != 2 || versions[0].ID != "a" || versions[1].ID != "b" {
		t.Fatalf("versions = %#v", versions)
	}
	if length := utf8.RuneCountInString(versions[0].Label); length != maximumVersionLabelRunes {
		t.Fatalf("bounded label runes = %d, want %d (%q)", length, maximumVersionLabelRunes, versions[0].Label)
	}
	if !strings.HasSuffix(versions[0].Label, "…") {
		t.Fatalf("bounded label = %q, want ellipsis", versions[0].Label)
	}
	if versions[1].Label != "second" {
		t.Fatalf("duplicate id label = %q", versions[1].Label)
	}

	many := make([]mediaSourceDTO, 0, maximumMediaSourceSources+5)
	for index := 0; index < maximumMediaSourceSources+5; index++ {
		many = append(many, mediaSourceDTO{ID: "id-" + string(rune('a'+index%26)) + "-" + strings.Repeat("z", index%7), Name: "name"})
	}
	if capped := mediaSourceVersions(many); len(capped) != maximumMediaSourceSources {
		t.Fatalf("capped versions = %d, want %d", len(capped), maximumMediaSourceSources)
	}
	if mediaSourceVersions(sources[:1]) != nil {
		t.Fatal("single source should not produce versions")
	}
}

func TestJellyfinStartPlaylistChosenDirectSourceForwardsSource(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.directOnly = true
	fake.directSources = directOnlyVersionSources()
	encoder := newFakeEncoder(t, false)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})

	started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-versions", 1, "high", "src-1080", false)
	if err != nil {
		t.Fatalf("start chosen source: %v", err)
	}
	infoRequests := fake.snapshotRequests("playbackinfo")
	if len(infoRequests) != 1 {
		t.Fatalf("PlaybackInfo requests = %d, want 1", len(infoRequests))
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(infoRequests[0].Body), &body); err != nil {
		t.Fatalf("decode PlaybackInfo body: %v", err)
	}
	if body["MediaSourceId"] != "src-1080" {
		t.Fatalf("PlaybackInfo MediaSourceId = %#v, want src-1080", body["MediaSourceId"])
	}
	directRequests := fake.snapshotRequests("direct")
	if len(directRequests) == 0 {
		t.Fatal("direct fallback made no upstream request")
	}
	for _, request := range directRequests {
		if request.Query.Get("MediaSourceId") != "src-1080" {
			t.Fatalf("direct upstream request without chosen source: %#v", request)
		}
		if request.Query.Get("PlaySessionId") == "" {
			t.Fatalf("direct upstream request without play session: %#v", request)
		}
	}

	playlist := string(started.Data)
	if !strings.Contains(playlist, "?source=src-1080") {
		t.Fatalf("playlist routes lost source: %s", playlist)
	}
	for _, line := range strings.Split(playlist, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.Contains(trimmed, "/p/") && !strings.HasSuffix(trimmed, "?source=src-1080") {
			t.Fatalf("playlist resource route lacks source: %q", trimmed)
		}
	}
	matches := remoteSegmentRoute.FindAllStringSubmatch(playlist, -1)
	if len(matches) == 0 {
		t.Fatalf("rewritten playlist has no segment routes: %s", playlist)
	}
	resourceID := matches[0][2]

	// The playback identity includes the source: another source id cannot
	// read this playback, even with the right playback id.
	if _, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-versions", "src-qhd", 1, "high", started.PlaybackID, resourceID, "ts", "", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong-source segment error = %v, want ErrNotFound", err)
	}
	if _, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-versions", "", 1, "high", started.PlaybackID, resourceID, "ts", "", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("source-less segment error = %v, want ErrNotFound", err)
	}
	segment, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-versions", "src-1080", 1, "high", started.PlaybackID, resourceID, "ts", "", "")
	if err != nil {
		t.Fatalf("chosen-source segment: %v", err)
	}
	_, _ = io.ReadAll(segment.Body)
	segment.Close()

	// Stopping another version must not kill this playback.
	if err := service.StopPlayback("acct", libraryID, "movie-versions", "src-qhd", 1, "high"); err != nil {
		t.Fatalf("stop other source: %v", err)
	}
	if _, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-versions", "src-1080", 1, "high", started.PlaybackID, resourceID, "ts", "", ""); err != nil {
		t.Fatalf("playback died after stopping another source: %v", err)
	}
	if err := service.StopPlayback("acct", libraryID, "movie-versions", "src-1080", 1, "high"); err != nil {
		t.Fatalf("stop chosen source: %v", err)
	}
	if _, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, "movie-versions", "src-1080", 1, "high", started.PlaybackID, resourceID, "ts", "", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("segment after stop error = %v, want ErrNotFound", err)
	}
	_ = encoder.waitPid(t)
	waitFor(t, 5*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
}

func TestJellyfinStartPlaylistChosenTranscodeSourceRewritesResourceURLs(t *testing.T) {
	fake := newPlaybackFake(t)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{})
	sourceID := "ms-movie-transcode-src"
	started, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-transcode-src", 1, "high", sourceID, false)
	if err != nil {
		t.Fatalf("start chosen transcode source: %v", err)
	}
	infoRequests := fake.snapshotRequests("playbackinfo")
	var body map[string]any
	if err := json.Unmarshal([]byte(infoRequests[len(infoRequests)-1].Body), &body); err != nil {
		t.Fatal(err)
	}
	if body["MediaSourceId"] != sourceID {
		t.Fatalf("PlaybackInfo MediaSourceId = %#v, want %s", body["MediaSourceId"], sourceID)
	}
	master := string(started.Data)
	if !strings.Contains(master, "?source="+url.QueryEscape(sourceID)) {
		t.Fatalf("master playlist routes lost source: %s", master)
	}
	for _, line := range strings.Split(master, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !strings.HasSuffix(trimmed, "?source="+url.QueryEscape(sourceID)) {
			t.Fatalf("master resource route lacks source: %q", trimmed)
		}
	}
	prefix := "/api/video-hls/" + url.PathEscape(libraryID) + "/movie-transcode-src/1/high/p/" + started.PlaybackID + "/"
	m3u8 := regexp.MustCompile(regexp.QuoteMeta(prefix)+`([0-9a-f]+)\.m3u8`).FindAllStringSubmatch(master, -1)
	if len(m3u8) < 2 {
		t.Fatalf("m3u8 resources = %v (%s)", m3u8, master)
	}
	variantID := m3u8[1][1]
	variant, err := service.HLSPlaylist(context.Background(), "acct", libraryID, "movie-transcode-src", sourceID, 1, "high", started.PlaybackID, variantID, false)
	if err != nil {
		t.Fatalf("variant with source: %v", err)
	}
	if !strings.Contains(string(variant), "?source="+url.QueryEscape(sourceID)) {
		t.Fatalf("variant routes lost source: %s", variant)
	}
	if _, err := service.HLSPlaylist(context.Background(), "acct", libraryID, "movie-transcode-src", "other-source", 1, "high", started.PlaybackID, variantID, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong-source variant error = %v, want ErrNotFound", err)
	}
	if err := service.StopPlayback("acct", libraryID, "movie-transcode-src", sourceID, 1, "high"); err != nil {
		t.Fatal(err)
	}
}

func TestJellyfinUnknownSourceRejectedNeverFallsBack(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.directOnly = true
	fake.directSources = directOnlyVersionSources()
	fake.itemSources = directOnlyVersionSources()
	encoder := newFakeEncoder(t, false)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})

	if _, err := service.StartPlaylist(context.Background(), "acct", libraryID, "movie-versions", 1, "high", "missing-source", false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown source StartPlaylist error = %v, want ErrNotFound", err)
	}
	if requests := fake.snapshotRequests("direct"); len(requests) != 0 {
		t.Fatalf("unknown source made %d direct requests: %#v", len(requests), requests)
	}
	if _, err := os.Stat(encoder.capture); !os.IsNotExist(err) {
		t.Fatalf("unknown source launched ffmpeg: %v", err)
	}
	service.playbackMu.Lock()
	if len(service.playbacks) != 0 {
		service.playbackMu.Unlock()
		t.Fatalf("unknown source left playbacks: %d", len(service.playbacks))
	}
	service.playbackMu.Unlock()

	if _, err := service.OpenDirectStream(context.Background(), "acct", libraryID, "movie-versions", "missing-source", http.MethodGet, "", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown source OpenDirectStream error = %v, want ErrNotFound", err)
	}
	if requests := fake.snapshotRequests("direct"); len(requests) != 0 {
		t.Fatalf("unknown source OpenDirectStream made direct requests: %#v", requests)
	}
	stream, err := service.OpenDirectStream(context.Background(), "acct", libraryID, "movie-versions", "src-1080", http.MethodGet, "", "")
	if err != nil {
		t.Fatalf("known source OpenDirectStream: %v", err)
	}
	_, _ = io.ReadAll(stream.Body)
	stream.Close()
	direct := fake.snapshotRequests("direct")
	if len(direct) != 1 || direct[0].Query.Get("MediaSourceId") != "src-1080" {
		t.Fatalf("direct requests = %#v", direct)
	}
}

func TestJellyfinTwoSourcesGetSeparatePlaybacks(t *testing.T) {
	fake := newPlaybackFake(t)
	fake.directOnly = true
	fake.directSources = directOnlyVersionSources()
	encoder := newFakeEncoder(t, false)
	service, _, libraryID, _ := seedPlaybackService(t, fake, Options{HLS: encoder.hls})
	itemID := "movie-two-sources"
	first, err := service.StartPlaylist(context.Background(), "acct", libraryID, itemID, 1, "high", "src-qhd", false)
	if err != nil {
		t.Fatalf("start first source: %v", err)
	}
	second, err := service.StartPlaylist(context.Background(), "acct", libraryID, itemID, 1, "high", "src-1080", false)
	if err != nil {
		t.Fatalf("start second source: %v", err)
	}
	if first.PlaybackID == second.PlaybackID {
		t.Fatal("two sources shared one playback id")
	}
	if !strings.Contains(string(first.Data), "?source=src-qhd") || strings.Contains(string(first.Data), "src-1080") {
		t.Fatalf("first playlist = %s", first.Data)
	}
	if !strings.Contains(string(second.Data), "?source=src-1080") || strings.Contains(string(second.Data), "src-qhd") {
		t.Fatalf("second playlist = %s", second.Data)
	}
	service.playbackMu.Lock()
	count := len(service.playbacks)
	service.playbackMu.Unlock()
	if count != 2 {
		t.Fatalf("active playbacks = %d, want 2", count)
	}
	if err := service.StopPlayback("acct", libraryID, itemID, "src-qhd", 1, "high"); err != nil {
		t.Fatal(err)
	}
	service.playbackMu.Lock()
	remaining := 0
	remainingSource := ""
	for _, playback := range service.playbacks {
		remaining++
		remainingSource = playback.sourceID
	}
	service.playbackMu.Unlock()
	if remaining != 1 || remainingSource != "src-1080" {
		t.Fatalf("after stopping first source remaining=%d source=%q", remaining, remainingSource)
	}
	// The surviving playback can still stream media; the stopped one cannot.
	var secondResource string
	if matches := remoteSegmentRoute.FindAllStringSubmatch(string(second.Data), -1); len(matches) > 0 {
		secondResource = matches[0][2]
	}
	if secondResource == "" {
		t.Fatalf("second playlist has no segment route: %s", second.Data)
	}
	segment, err := service.OpenHLSMedia(context.Background(), "acct", libraryID, itemID, "src-1080", 1, "high", second.PlaybackID, secondResource, "ts", "", "")
	if err != nil {
		t.Fatalf("surviving source segment: %v", err)
	}
	_, _ = io.ReadAll(segment.Body)
	segment.Close()
	if err := service.StopPlayback("acct", libraryID, itemID, "src-1080", 1, "high"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, func() bool { return len(encoder.remoteDirectories(t)) == 0 })
	if leaked := activeProcessPlaybacks.Load(); leaked != 0 {
		t.Fatalf("activeProcessPlaybacks after cleanup = %d", leaked)
	}
}
