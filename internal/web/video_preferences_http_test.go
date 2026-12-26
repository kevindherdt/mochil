package web

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mochil/internal/accounts"
	"mochil/internal/jellyfinsource"
	"mochil/internal/video"
)

type preferenceProber struct{}

func (preferenceProber) Probe(path string) (video.ProbeResult, error) {
	base := filepath.Base(path)
	switch {
	case strings.Contains(base, "E01"):
		return video.ProbeResult{
			Duration: 100,
			Video:    []video.VideoStream{{Index: 0, Codec: "h264"}},
			Audio: []video.AudioStream{
				{Index: 1, Codec: "aac", Language: "eng", Title: "English", Default: true},
				{Index: 2, Codec: "aac", Language: "jpn", Title: "Japanese"},
			},
			Subtitles: []video.SubtitleStream{
				{Index: 3, Codec: "subrip", Language: "eng", Title: "English", Text: true},
				{Index: 4, Codec: "subrip", Language: "fra", Title: "French", Text: true},
				{Index: 5, Codec: "subrip", Language: "spa", Title: "Spanish", Text: true},
			},
		}, nil
	case strings.Contains(base, "E02"):
		return video.ProbeResult{
			Duration: 100,
			Video:    []video.VideoStream{{Index: 0, Codec: "h264"}},
			Audio: []video.AudioStream{
				{Index: 10, Codec: "aac", Language: "eng", Title: "English", Default: true},
				{Index: 11, Codec: "aac", Language: "jpn", Title: "Japanese"},
			},
			Subtitles: []video.SubtitleStream{
				{Index: 12, Codec: "subrip", Language: "eng", Title: "English", Text: true},
				{Index: 13, Codec: "subrip", Language: "spa", Title: "Spanish", Text: true},
			},
		}, nil
	default:
		return video.ProbeResult{
			Duration: 100,
			Video:    []video.VideoStream{{Index: 0, Codec: "h264"}},
			Audio: []video.AudioStream{
				{Index: 1, Codec: "aac", Language: "eng", Title: "English", Default: true},
				{Index: 2, Codec: "aac", Language: "jpn", Title: "Japanese"},
			},
			Subtitles: []video.SubtitleStream{
				{Index: 3, Codec: "subrip", Language: "eng", Title: "English", Text: true},
			},
		}, nil
	}
}

func newLocalPreferenceLibraries(t *testing.T) ([]Library, string, string) {
	t.Helper()
	root := t.TempDir()
	tvRoot := filepath.Join(root, "tv")
	moviesRoot := filepath.Join(root, "movies")
	for _, relative := range []string{
		"Show A/Season 1/Show A - S01E01.mkv",
		"Show A/Season 1/Show A - S01E02.mkv",
	} {
		path := filepath.Join(tvRoot, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("video"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(moviesRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(moviesRoot, "Film.mp4"), []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(moviesRoot, "Other.mkv"), []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	tvStore := video.NewStore("tv", tvRoot, filepath.Join(t.TempDir(), "tv-cache.json"))
	tvStore.SetProber(preferenceProber{})
	if _, err := tvStore.Scan(); err != nil {
		t.Fatal(err)
	}
	moviesStore := video.NewStore("movies", moviesRoot, filepath.Join(t.TempDir(), "movies-cache.json"))
	moviesStore.SetProber(preferenceProber{})
	if _, err := moviesStore.Scan(); err != nil {
		t.Fatal(err)
	}
	libraries := []Library{
		{ID: "tv", Name: "TV", Kind: "tv", Video: tvStore},
		{ID: "movies", Name: "Movies", Kind: "movies", Video: moviesStore},
	}
	episodeOneID := ""
	for _, item := range tvStore.Items() {
		if strings.Contains(item.Path, "E01") {
			episodeOneID = item.ID
		}
	}
	return libraries, episodeOneID, moviesStore.Items()[0].ID
}

func preferenceTestHandler(t *testing.T, config MultiConfig, libraries []Library) http.Handler {
	t.Helper()
	handler, err := NewMulti(config, libraries, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closable, ok := handler.(interface{ Close() }); ok {
			closable.Close()
		}
	})
	return handler
}

func preferenceDo(handler http.Handler, identity *accounts.Identity, method, target, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if identity != nil {
		request = request.WithContext(contextWithIdentity(request.Context(), *identity))
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func decodeVideoDetail(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if response.Code != http.StatusOK {
		t.Fatalf("detail = %d %s", response.Code, response.Body.String())
	}
	var items []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("detail items = %#v", items)
	}
	return items[0]
}

func numericField(value any) (int, bool) {
	number, ok := value.(float64)
	return int(number), ok
}

func TestVideoPreferencesRuleOrderLocalLibrary(t *testing.T) {
	libraries, episodeOneID, movieID := newLocalPreferenceLibraries(t)
	prefsPath := filepath.Join(t.TempDir(), "preferences.json")
	handler := preferenceTestHandler(t, MultiConfig{
		AllowOpen:               true,
		VideoPreferences:        prefsPath,
		DefaultVideoPreferences: video.LanguagePreferences{AudioLanguage: "eng", SubtitleLanguage: "fra"},
	}, libraries)

	detailPath := "/api/videos?library=tv&item=" + url.QueryEscape(episodeOneID)
	detail := decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, detailPath, ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 1 {
		t.Fatalf("server default audio = %v", detail["audio_track_index"])
	}
	if index, ok := numericField(detail["subtitle_track_index"]); !ok || index != 4 {
		t.Fatalf("server default subtitle = %v", detail["subtitle_track_index"])
	}

	// This account's default wins over the server-wide default.
	if response := preferenceDo(handler, nil, http.MethodPut, "/api/video-preferences", `{"audio_language":"japanese","subtitle_language":"off"}`); response.Code != http.StatusOK {
		t.Fatalf("set account defaults = %d %s", response.Code, response.Body.String())
	}
	detail = decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, detailPath, ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 2 {
		t.Fatalf("account default audio = %v", detail["audio_track_index"])
	}
	if _, present := detail["subtitle_track_index"]; present {
		t.Fatalf("off account default still chose a subtitle: %v", detail["subtitle_track_index"])
	}

	// This account's show choice wins over its own default.
	if response := preferenceDo(handler, nil, http.MethodPut, "/api/video-preferences?library=tv&show="+url.QueryEscape("Show A"), `{"audio_language":"English","subtitle_language":"Spanish"}`); response.Code != http.StatusOK {
		t.Fatalf("set show pick = %d %s", response.Code, response.Body.String())
	}
	detail = decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, detailPath, ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 1 {
		t.Fatalf("show pick audio = %v", detail["audio_track_index"])
	}
	if index, ok := numericField(detail["subtitle_track_index"]); !ok || index != 5 {
		t.Fatalf("show pick subtitle = %v", detail["subtitle_track_index"])
	}
	if detail["preference_key"] != "Show A" {
		t.Fatalf("preference_key = %v", detail["preference_key"])
	}

	// Movie choices use the film's own item id as their key.
	filmID := ""
	for _, item := range libraries[1].Video.Items() {
		if strings.HasSuffix(item.Path, ".mkv") {
			filmID = item.ID
		}
	}
	if response := preferenceDo(handler, nil, http.MethodPut, "/api/video-preferences?library=movies&show=film%3A"+url.QueryEscape(filmID), `{"audio_language":"jpn"}`); response.Code != http.StatusOK {
		t.Fatalf("set film pick = %d %s", response.Code, response.Body.String())
	}
	movie := decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, "/api/videos?library=movies&item="+url.QueryEscape(filmID), ""))
	if index, ok := numericField(movie["audio_track_index"]); !ok || index != 2 {
		t.Fatalf("film pick audio = %v", movie["audio_track_index"])
	}
	if movie["preference_key"] != "film:"+filmID {
		t.Fatalf("film preference_key = %v", movie["preference_key"])
	}
	_ = movieID
}

func TestVideoPreferencesSecondEpisodeResolvesItsOwnTrackNumbers(t *testing.T) {
	libraries, episodeOneID, _ := newLocalPreferenceLibraries(t)
	handler := preferenceTestHandler(t, MultiConfig{AllowOpen: true, VideoPreferences: filepath.Join(t.TempDir(), "preferences.json")}, libraries)
	if response := preferenceDo(handler, nil, http.MethodPut, "/api/video-preferences?library=tv&show="+url.QueryEscape("Show A"), `{"audio_language":"Japanese","subtitle_language":"Spanish"}`); response.Code != http.StatusOK {
		t.Fatalf("pick languages = %d %s", response.Code, response.Body.String())
	}
	detail := decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, "/api/videos?library=tv&item="+url.QueryEscape(episodeOneID), ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 2 {
		t.Fatalf("episode one audio = %v, want 2", detail["audio_track_index"])
	}
	if index, ok := numericField(detail["subtitle_track_index"]); !ok || index != 5 {
		t.Fatalf("episode one subtitle = %v, want 5", detail["subtitle_track_index"])
	}
	episodeTwoID := ""
	for _, item := range libraries[0].Video.Items() {
		if strings.Contains(item.Path, "E02") {
			episodeTwoID = item.ID
		}
	}
	detail = decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, "/api/videos?library=tv&item="+url.QueryEscape(episodeTwoID), ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 11 {
		t.Fatalf("episode two audio = %v, want its own index 11", detail["audio_track_index"])
	}
	if index, ok := numericField(detail["subtitle_track_index"]); !ok || index != 13 {
		t.Fatalf("episode two subtitle = %v, want its own index 13", detail["subtitle_track_index"])
	}
}

func TestVideoPreferencesBoundedShowsAndForget(t *testing.T) {
	libraries, episodeOneID, _ := newLocalPreferenceLibraries(t)
	handler := preferenceTestHandler(t, MultiConfig{AllowOpen: true, VideoPreferences: filepath.Join(t.TempDir(), "preferences.json")}, libraries)
	if response := preferenceDo(handler, nil, http.MethodPut, "/api/video-preferences?library=tv&show="+url.QueryEscape("Show A"), `{"subtitle_language":"off"}`); response.Code != http.StatusOK {
		t.Fatalf("pick off = %d %s", response.Code, response.Body.String())
	}
	summary := httptest.NewRecorder()
	handler.ServeHTTP(summary, httptest.NewRequest(http.MethodGet, "/api/video-preferences", nil))
	var listed struct {
		Defaults video.LanguagePreferences    `json:"defaults"`
		Shows    []video.RememberedPreference `json:"shows"`
	}
	if summary.Code != http.StatusOK || json.Unmarshal(summary.Body.Bytes(), &listed) != nil {
		t.Fatalf("summary = %d %s", summary.Code, summary.Body.String())
	}
	if len(listed.Shows) != 1 || listed.Shows[0].Show != "Show A" || listed.Shows[0].SubtitleLanguage != "off" {
		t.Fatalf("remembered = %#v", listed.Shows)
	}
	if response := preferenceDo(handler, nil, http.MethodDelete, "/api/video-preferences?library=tv&show="+url.QueryEscape("Show A"), ""); response.Code != http.StatusNoContent {
		t.Fatalf("forget = %d %s", response.Code, response.Body.String())
	}
	detail := decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, "/api/videos?library=tv&item="+url.QueryEscape(episodeOneID), ""))
	if _, present := detail["subtitle_track_index"]; present {
		t.Fatalf("forgotten off pick still chose subtitle: %v", detail["subtitle_track_index"])
	}
}

func TestVideoPreferencesTwoAccountsAndNonAdministrator(t *testing.T) {
	directory := t.TempDir()
	accountsPath := filepath.Join(directory, "accounts.json")
	accountStore, err := accounts.Open(accountsPath, "owner", "owner password")
	if err != nil {
		t.Fatal(err)
	}
	reader, err := accountStore.Create("reader", "reader password", accounts.RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	owner, _ := accountStore.IdentityByID("owner")
	libraries, episodeOneID, _ := newLocalPreferenceLibraries(t)
	prefsPath := filepath.Join(directory, "preferences.json")
	handler := preferenceTestHandler(t, MultiConfig{
		Username:         "owner",
		Password:         "owner password",
		AccountsState:    accountsPath,
		AllowOpen:        true,
		ReadingState:     filepath.Join(directory, "reading.json"),
		VideoPreferences: prefsPath,
	}, libraries)

	// An ordinary account can set its own default languages.
	if response := preferenceDo(handler, &reader, http.MethodPut, "/api/video-preferences", `{"audio_language":"Japanese"}`); response.Code != http.StatusOK {
		t.Fatalf("ordinary account defaults = %d %s", response.Code, response.Body.String())
	}
	if response := preferenceDo(handler, &reader, http.MethodPut, "/api/video-preferences?library=tv&show="+url.QueryEscape("Show A"), `{"audio_language":"Japanese"}`); response.Code != http.StatusOK {
		t.Fatalf("ordinary account pick = %d %s", response.Code, response.Body.String())
	}
	detailPath := "/api/videos?library=tv&item=" + url.QueryEscape(episodeOneID)
	readerDetail := decodeVideoDetail(t, preferenceDo(handler, &reader, http.MethodGet, detailPath, ""))
	if index, ok := numericField(readerDetail["audio_track_index"]); !ok || index != 2 {
		t.Fatalf("reader audio = %v, want 2", readerDetail["audio_track_index"])
	}
	ownerDetail := decodeVideoDetail(t, preferenceDo(handler, &owner, http.MethodGet, detailPath, ""))
	if index, ok := numericField(ownerDetail["audio_track_index"]); !ok || index != 1 {
		t.Fatalf("owner audio affected by reader: %v, want default 1", ownerDetail["audio_track_index"])
	}
	// The reader's first pick became its default; the owner has none.
	if defaults := readerDefaults(t, handler, &reader); defaults.AudioLanguage != "ja" {
		t.Fatalf("reader defaults = %#v", defaults)
	}
	if defaults := readerDefaults(t, handler, &owner); defaults.AudioLanguage != "" {
		t.Fatalf("owner defaults affected: %#v", defaults)
	}
}

func readerDefaults(t *testing.T, handler http.Handler, identity *accounts.Identity) video.LanguagePreferences {
	t.Helper()
	response := preferenceDo(handler, identity, http.MethodGet, "/api/video-preferences", "")
	if response.Code != http.StatusOK {
		t.Fatalf("preferences summary = %d %s", response.Code, response.Body.String())
	}
	var payload struct {
		Defaults video.LanguagePreferences `json:"defaults"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Defaults
}

func TestVideoPreferencesDirectPlayUsesConvertedStreamOnlyWhenWantedLanguageDiffers(t *testing.T) {
	libraries, _, movieID := newLocalPreferenceLibraries(t)
	prefsPath := filepath.Join(t.TempDir(), "preferences.json")
	hls, err := video.NewHLSStore(filepath.Join(t.TempDir(), "hls"), "true", 1<<20, 1, 1080, "")
	if err != nil {
		t.Fatal(err)
	}
	withHLS := preferenceTestHandler(t, MultiConfig{AllowOpen: true, VideoPreferences: prefsPath, HLS: hls}, libraries)
	if response := preferenceDo(withHLS, nil, http.MethodPut, "/api/video-preferences?library=movies&show=film%3A"+url.QueryEscape(movieID), `{"audio_language":"Japanese"}`); response.Code != http.StatusOK {
		t.Fatalf("pick japanese = %d %s", response.Code, response.Body.String())
	}
	detail := decodeVideoDetail(t, preferenceDo(withHLS, nil, http.MethodGet, "/api/videos?library=movies&item="+url.QueryEscape(movieID), ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 2 {
		t.Fatalf("converted audio_index = %v, want 2", detail["audio_track_index"])
	}
	if _, present := detail["stream_url"]; present {
		t.Fatalf("direct stream kept although another audio was wanted: %v", detail["stream_url"])
	}
	if hlsURL, _ := detail["hls_url"].(string); !strings.Contains(hlsURL, "/"+url.PathEscape(movieID)+"/2/index.m3u8") {
		t.Fatalf("hls_url = %q", hlsURL)
	}

	// Same preference on an install without a converted stream keeps direct play and its default audio.
	withoutHLS := preferenceTestHandler(t, MultiConfig{AllowOpen: true, VideoPreferences: prefsPath}, libraries)
	detail = decodeVideoDetail(t, preferenceDo(withoutHLS, nil, http.MethodGet, "/api/videos?library=movies&item="+url.QueryEscape(movieID), ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 1 {
		t.Fatalf("direct play audio_index = %v, want file default 1", detail["audio_track_index"])
	}
	if streamURL, _ := detail["stream_url"].(string); !strings.HasPrefix(streamURL, "/videos/movies/") {
		t.Fatalf("direct stream_url = %q", streamURL)
	}
}

func TestVideoPreferencesJellyfinLibraryRulesAndDirectPlay(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 1},
	}
	fake.itemDetailHandler = func(itemID string, query url.Values) (int, any) {
		if itemID != "movie-1" {
			return http.StatusNotFound, nil
		}
		item := webItemJSON("movie-1", "Overdrive", nil)
		item["Type"] = "Movie"
		item["MediaSources"] = []any{
			map[string]any{
				"Id": "source-1", "Container": "mp4",
				"MediaStreams": []any{
					map[string]any{"Index": 0, "Type": "Video", "Codec": "h264", "Width": 1920, "Height": 1080},
					map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "Language": "eng", "Title": "English", "IsDefault": true},
					map[string]any{"Index": 2, "Type": "Audio", "Codec": "aac", "Language": "jpn", "Title": "Japanese"},
					map[string]any{"Index": 3, "Type": "Subtitle", "Codec": "srt", "Language": "eng", "Title": "English", "IsTextSubtitleStream": true},
				},
			},
		}
		return http.StatusOK, item
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, true)
	libraryID := "jellyfin-srv:" + connectionID + ":view-movies"
	detailPath := "/api/videos?library=" + url.QueryEscape(libraryID) + "&item=movie-1"

	// No stored preference behaves as before: default audio, subtitles off, direct play kept.
	detail := decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, detailPath, ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 1 {
		t.Fatalf("jellyfin default audio = %v", detail["audio_track_index"])
	}
	if _, present := detail["subtitle_track_index"]; present {
		t.Fatalf("jellyfin default subtitles = %v", detail["subtitle_track_index"])
	}
	if streamURL, _ := detail["stream_url"].(string); !strings.Contains(streamURL, "/videos/") {
		t.Fatalf("jellyfin default direct stream_url = %q", streamURL)
	}

	// The same per-account preference store covers a Jellyfin library: account default first...
	if response := preferenceDo(handler, nil, http.MethodPut, "/api/video-preferences", `{"audio_language":"Japanese","subtitle_language":"eng"}`); response.Code != http.StatusOK {
		t.Fatalf("jellyfin account defaults = %d %s", response.Code, response.Body.String())
	}
	detail = decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, detailPath, ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 2 {
		t.Fatalf("jellyfin account default audio = %v, want 2", detail["audio_track_index"])
	}
	if index, ok := numericField(detail["subtitle_track_index"]); !ok || index != 3 {
		t.Fatalf("jellyfin account default subtitle = %v, want 3", detail["subtitle_track_index"])
	}
	// ...then this account's pick for the film wins over its own default.
	if response := preferenceDo(handler, nil, http.MethodPut, "/api/video-preferences?library="+url.QueryEscape(libraryID)+"&show=film%3Amovie-1", `{"audio_language":"English","subtitle_language":"off"}`); response.Code != http.StatusOK {
		t.Fatalf("jellyfin preference = %d %s", response.Code, response.Body.String())
	}
	detail = decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, detailPath, ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 1 {
		t.Fatalf("jellyfin chosen audio = %v, want 1", detail["audio_track_index"])
	}
	if _, present := detail["subtitle_track_index"]; present {
		t.Fatalf("jellyfin chosen off subtitle = %v", detail["subtitle_track_index"])
	}
	if streamURL, _ := detail["stream_url"].(string); !strings.Contains(streamURL, "/videos/") {
		t.Fatalf("jellyfin default audio did not keep direct stream_url = %q", streamURL)
	}
	// Picking another audio for the film uses the converted stream instead of direct play.
	if response := preferenceDo(handler, nil, http.MethodPut, "/api/video-preferences?library="+url.QueryEscape(libraryID)+"&show=film%3Amovie-1", `{"audio_language":"Japanese"}`); response.Code != http.StatusOK {
		t.Fatalf("jellyfin japanese pick = %d %s", response.Code, response.Body.String())
	}
	detail = decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, detailPath, ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 2 {
		t.Fatalf("jellyfin converted audio = %v, want 2", detail["audio_track_index"])
	}
	if _, present := detail["stream_url"]; present {
		t.Fatalf("jellyfin direct stream kept although another audio was wanted: %v", detail["stream_url"])
	}
	if hlsURL, _ := detail["hls_url"].(string); !strings.Contains(hlsURL, "/movie-1/2/index.m3u8") {
		t.Fatalf("jellyfin hls_url = %q", hlsURL)
	}

	// Picking a missing language falls back to the file default silently.
	if response := preferenceDo(handler, nil, http.MethodPut, "/api/video-preferences?library="+url.QueryEscape(libraryID)+"&show=film%3Amovie-1", `{"audio_language":"Klingon","subtitle_language":"Klingon"}`); response.Code != http.StatusOK {
		t.Fatalf("jellyfin missing language = %d %s", response.Code, response.Body.String())
	}
	detail = decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, detailPath, ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 1 {
		t.Fatalf("jellyfin fallback audio = %v, want default 1", detail["audio_track_index"])
	}
	if _, present := detail["subtitle_track_index"]; present {
		t.Fatalf("jellyfin fallback subtitle = %v", detail["subtitle_track_index"])
	}
}

func TestVideoPreferencesNoStoredPreferenceBehavesAsBefore(t *testing.T) {
	libraries, episodeOneID, movieID := newLocalPreferenceLibraries(t)
	hls, err := video.NewHLSStore(filepath.Join(t.TempDir(), "hls"), "true", 1<<20, 1, 1080, "")
	if err != nil {
		t.Fatal(err)
	}
	handler := preferenceTestHandler(t, MultiConfig{AllowOpen: true, HLS: hls}, libraries)
	detail := decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, "/api/videos?library=tv&item="+url.QueryEscape(episodeOneID), ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 1 {
		t.Fatalf("no-preference audio = %v, want file default 1", detail["audio_track_index"])
	}
	if _, present := detail["subtitle_track_index"]; present {
		t.Fatalf("no-preference subtitles = %v, want off", detail["subtitle_track_index"])
	}
	if hlsURL, _ := detail["hls_url"].(string); !strings.Contains(hlsURL, "/1/index.m3u8") {
		t.Fatalf("no-preference hls_url = %q", hlsURL)
	}
	film := decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, "/api/videos?library=movies&item="+url.QueryEscape(movieID), ""))
	if streamURL, _ := film["stream_url"].(string); !strings.HasPrefix(streamURL, "/videos/movies/") {
		t.Fatalf("no-preference direct stream_url = %q", streamURL)
	}
}

func TestVideoPreferencesAccountDeletionPurgesChoices(t *testing.T) {
	store, err := video.OpenPreferenceStore("", video.LanguagePreferences{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPick("alice", "tv", "Show A", video.PreferencePatch{AudioLanguage: stringPointer("jpn")}); err != nil {
		t.Fatal(err)
	}
	m := &multiServer{videoPreferences: store}
	if err := m.purgeAccountData("alice"); err != nil {
		t.Fatal(err)
	}
	effective, _ := store.Effective("alice", "tv", "Show A")
	if effective.AudioLanguage != "" {
		t.Fatalf("account deletion left preferences behind: %#v", effective)
	}
}

func stringPointer(value string) *string { return &value }

func TestVideoPreferencesJellyfinEpisodeResolvesEpisodeTracks(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "RecursiveItemCount": 1},
	}
	fake.itemDetailHandler = func(itemID string, query url.Values) (int, any) {
		if itemID != "episode-1" {
			return http.StatusNotFound, nil
		}
		item := webItemJSON("episode-1", "Pilot", nil)
		item["Type"] = "Episode"
		item["SeriesId"] = "series-1"
		item["SeriesName"] = "Show A"
		item["ParentIndexNumber"] = 1
		item["IndexNumber"] = 1
		item["MediaSources"] = []any{
			map[string]any{
				"Id": "source-1", "Container": "mkv",
				"MediaStreams": []any{
					map[string]any{"Index": 0, "Type": "Video", "Codec": "h264", "Width": 1920, "Height": 1080},
					map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "Language": "eng", "IsDefault": true},
					map[string]any{"Index": 2, "Type": "Audio", "Codec": "aac", "Language": "jpn"},
					map[string]any{"Index": 3, "Type": "Audio", "Codec": "aac", "Language": "eng", "Title": "Director Commentary"},
				},
			},
		}
		return http.StatusOK, item
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, true)
	libraryID := "jellyfin-srv:" + connectionID + ":view-tv"
	if response := preferenceDo(handler, nil, http.MethodPut, "/api/video-preferences?library="+url.QueryEscape(libraryID)+"&show=series-1", `{"audio_language":"Japanese"}`); response.Code != http.StatusOK {
		t.Fatalf("jellyfin episode pick = %d %s", response.Code, response.Body.String())
	}
	detail := decodeVideoDetail(t, preferenceDo(handler, nil, http.MethodGet, "/api/videos?library="+url.QueryEscape(libraryID)+"&item=episode-1", ""))
	if index, ok := numericField(detail["audio_track_index"]); !ok || index != 2 {
		t.Fatalf("jellyfin episode audio = %v, want 2", detail["audio_track_index"])
	}
	if detail["preference_key"] != "series-1" {
		t.Fatalf("jellyfin episode preference_key = %v", detail["preference_key"])
	}
}

func rememberedPreferenceSummary(t *testing.T, handler http.Handler) (video.LanguagePreferences, []video.RememberedPreference) {
	t.Helper()
	response := preferenceDo(handler, nil, http.MethodGet, "/api/video-preferences", "")
	if response.Code != http.StatusOK {
		t.Fatalf("preferences summary = %d %s", response.Code, response.Body.String())
	}
	var payload struct {
		Defaults video.LanguagePreferences    `json:"defaults"`
		Shows    []video.RememberedPreference `json:"shows"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Defaults, payload.Shows
}

func TestVideoPreferencesRememberedChoicesCarryTitlesAndPickListCodes(t *testing.T) {
	libraries, _, _ := newLocalPreferenceLibraries(t)
	preferencesPath := filepath.Join(t.TempDir(), "preferences.json")
	handler := preferenceTestHandler(t, MultiConfig{AllowOpen: true, VideoPreferences: preferencesPath}, libraries)
	showItem := libraries[0].Video.Items()[0]
	film := libraries[1].Video.Items()[0]
	for _, item := range libraries[1].Video.Items() {
		if strings.HasSuffix(item.Path, ".mkv") {
			film = item
		}
	}

	// The title comes from the library's own item data, not from the request.
	if response := preferenceDo(handler, nil, http.MethodPut, "/api/video-preferences?library=tv&show="+url.QueryEscape(showItem.Show), `{"audio_language":"jpn","subtitle_language":"off","title":"Spoofed Title"}`); response.Code != http.StatusOK {
		t.Fatalf("local show pick = %d %s", response.Code, response.Body.String())
	}
	if response := preferenceDo(handler, nil, http.MethodPut, "/api/video-preferences?library=movies&show="+url.QueryEscape("film:"+film.ID),
		`{"audio_language":"jpn","title":"Spoofed Film"}`); response.Code != http.StatusOK {
		t.Fatalf("film pick = %d %s", response.Code, response.Body.String())
	}
	_, shows := rememberedPreferenceSummary(t, handler)
	if len(shows) != 2 {
		t.Fatalf("remembered = %#v", shows)
	}
	byShow := map[string]video.RememberedPreference{}
	for _, show := range shows {
		byShow[show.Show] = show
	}
	showChoice := byShow[showItem.Show]
	if showChoice.Title != showItem.Show || showChoice.AudioLanguage != "ja" || showChoice.SubtitleLanguage != "off" {
		t.Fatalf("local show choice = %#v", showChoice)
	}
	movieChoice := byShow["film:"+film.ID]
	if movieChoice.Title != film.Title || movieChoice.AudioLanguage != "ja" {
		t.Fatalf("film choice = %#v, want title %q", movieChoice, film.Title)
	}
	if strings.HasPrefix(movieChoice.Title, "film:") || movieChoice.Title == film.ID {
		t.Fatalf("film title leaked an id: %q", movieChoice.Title)
	}
}

func TestVideoPreferencesLegacyStoredEntryGetsTitleLookedUpAndCanonicalCodes(t *testing.T) {
	libraries, _, _ := newLocalPreferenceLibraries(t)
	preferencesPath := filepath.Join(t.TempDir(), "preferences.json")
	raw := `{"version":1,"accounts":{"default":{"shows":{"tv\u0000Show A":{"audio_language":"jpn","subtitle_language":"off"}}}}}`
	if err := os.WriteFile(preferencesPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := preferenceTestHandler(t, MultiConfig{AllowOpen: true, VideoPreferences: preferencesPath}, libraries)
	_, shows := rememberedPreferenceSummary(t, handler)
	if len(shows) != 1 {
		t.Fatalf("remembered = %#v", shows)
	}
	if shows[0].Title != "Show A" || shows[0].AudioLanguage != "ja" || shows[0].SubtitleLanguage != "off" {
		t.Fatalf("legacy remembered choice = %#v", shows[0])
	}
}

func TestVideoPreferencesJellyfinRememberedChoiceUsesSeriesTitle(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "RecursiveItemCount": 1},
	}
	fake.itemDetailHandler = func(itemID string, query url.Values) (int, any) {
		if itemID == "series-1" {
			return http.StatusOK, map[string]any{
				"Id": "series-1", "Name": "Hunter x Hunter", "Type": "Series",
			}
		}
		return http.StatusNotFound, nil
	}
	handler, connectionID := newWebCatalogueHandler(t, fake, true)
	libraryID := "jellyfin-srv:" + connectionID + ":view-tv"
	if response := preferenceDo(handler, nil, http.MethodPut,
		"/api/video-preferences?library="+url.QueryEscape(libraryID)+"&show=series-1",
		`{"audio_language":"jpn","subtitle_language":"off","title":"Spoofed Show"}`); response.Code != http.StatusOK {
		t.Fatalf("jellyfin show pick = %d %s", response.Code, response.Body.String())
	}
	_, shows := rememberedPreferenceSummary(t, handler)
	if len(shows) != 1 || shows[0].Show != "series-1" || shows[0].Title != "Hunter x Hunter" ||
		shows[0].AudioLanguage != "ja" || shows[0].SubtitleLanguage != "off" {
		t.Fatalf("jellyfin remembered = %#v", shows)
	}
}

func newSeededJellyfinPreferencesHandler(t *testing.T, fake *webCatalogueFake, libraryID string) (http.Handler, string) {
	t.Helper()
	directory := t.TempDir()
	preferencesPath := filepath.Join(directory, "video-preferences.json")
	document := map[string]any{
		"version": 1,
		"accounts": map[string]any{
			"default": map[string]any{
				"shows": map[string]any{
					libraryID + "\x00series-1": map[string]any{
						"audio_language":    "jpn",
						"subtitle_language": "off",
					},
				},
			},
		},
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(preferencesPath, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	config := MultiConfig{
		AllowOpen:          true,
		ReadingState:       filepath.Join(directory, "reading.json"),
		VideoState:         filepath.Join(directory, "video-progress.json"),
		VideoMetadataState: filepath.Join(directory, "video-metadata.json"),
		VideoPreferences:   preferencesPath,
	}
	handler, err := NewMulti(config, []Library{{ID: "books", Name: "Books", Kind: "books", Store: staticBackend{}}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closable, ok := handler.(interface{ Close() }); ok {
			closable.Close()
		}
	})
	body := fmt.Sprintf(`{"server_url":%q,"username":"alice","password":"jellyfin-password"}`, fake.server.URL)
	created := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections", body, nil)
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

func TestVideoPreferencesJellyfinStoredEntryWithoutTitleLooksItUp(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newWebCatalogueFake(t)
	fake.views = []any{
		map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "RecursiveItemCount": 1},
	}
	fake.itemDetailHandler = func(itemID string, query url.Values) (int, any) {
		if itemID == "series-1" {
			return http.StatusOK, map[string]any{
				"Id": "series-1", "Name": "Hunter x Hunter", "Type": "Series",
			}
		}
		return http.StatusNotFound, nil
	}
	// The handler needs the connection id inside the stored library key.
	normalized, err := jellyfinsource.NormalizeURL(fake.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	connectionID := jellyfinsource.ConnectionID("default", normalized, fake.userID)
	libraryID := jellyfinsource.LibraryID(connectionID, "view-tv")
	seeded, _ := newSeededJellyfinPreferencesHandler(t, fake, libraryID)
	_, shows := rememberedPreferenceSummary(t, seeded)
	if len(shows) != 1 || shows[0].Show != "series-1" || shows[0].Title != "Hunter x Hunter" ||
		shows[0].AudioLanguage != "ja" || shows[0].SubtitleLanguage != "off" {
		t.Fatalf("looked-up jellyfin remembered = %#v", shows)
	}
}
