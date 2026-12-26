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
	"sync"
	"testing"

	"mochil/internal/video"
)

type webProgItem struct {
	ID            string
	Name          string
	SeriesID      string
	Etag          string
	MediaSourceID string
	RunTimeTicks  int64
	PositionTicks int64
	Played        bool
	Hidden        bool
}

type webProgCall struct {
	Method     string
	Path       string
	Query      url.Values
	Body       map[string]any
	AuthHeader string
}

type webProgFailure struct {
	Method string
	Prefix string
	Status int
}

type webProgResume struct {
	Status int
	Items  []map[string]any
}

type webProgFake struct {
	mu       sync.Mutex
	server   *httptest.Server
	userID   string
	token    string
	items    map[string]*webProgItem
	views    []any
	calls    []webProgCall
	failures []webProgFailure
	resume   map[string]webProgResume
}

func newWebProgFake(t *testing.T) *webProgFake {
	t.Helper()
	fake := &webProgFake{
		userID: "jf-user-1",
		token:  "web-progress-token",
		items:  map[string]*webProgItem{},
		views: []any{
			map[string]any{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": 3},
			map[string]any{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "RecursiveItemCount": 2},
		},
		resume: map[string]webProgResume{},
	}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *webProgFake) addItem(item webProgItem) {
	f.mu.Lock()
	defer f.mu.Unlock()
	copied := item
	f.items[item.ID] = &copied
}

func (f *webProgFake) item(id string) webProgItem {
	f.mu.Lock()
	defer f.mu.Unlock()
	if found := f.items[id]; found != nil {
		return *found
	}
	return webProgItem{}
}

func (f *webProgFake) updateItem(id string, update func(*webProgItem)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if found := f.items[id]; found != nil {
		update(found)
	}
}

func (f *webProgFake) addFailure(method, prefix string, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures = append(f.failures, webProgFailure{Method: method, Prefix: prefix, Status: status})
}

func (f *webProgFake) clearFailures() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures = nil
}

func (f *webProgFake) setResume(viewID string, response webProgResume) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resume[viewID] = response
}

func (f *webProgFake) callsCopy() []webProgCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]webProgCall, len(f.calls))
	copy(out, f.calls)
	return out
}

func (f *webProgFake) writeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, call := range f.calls {
		switch {
		case strings.HasPrefix(call.Path, "/Sessions/Playing"),
			strings.HasPrefix(call.Path, "/Users/"+f.userID+"/PlayedItems/"),
			strings.HasSuffix(call.Path, "/HideFromResume"):
			count++
		}
	}
	return count
}

func (f *webProgFake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var body map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	if r.Method == http.MethodPost && r.URL.Path == "/Users/AuthenticateByName" {
		var credentials struct {
			Username string `json:"Username"`
			Pw       string `json:"Pw"`
		}
		raw, _ := json.Marshal(body)
		_ = json.Unmarshal(raw, &credentials)
		if credentials.Username != "alice" || credentials.Pw != "password" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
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
	f.calls = append(f.calls, webProgCall{
		Method:     r.Method,
		Path:       r.URL.Path,
		Query:      r.URL.Query(),
		Body:       body,
		AuthHeader: r.Header.Get("X-Emby-Authorization"),
	})
	for _, failure := range f.failures {
		if (failure.Method == "" || failure.Method == r.Method) && strings.HasPrefix(r.URL.Path, failure.Prefix) {
			w.WriteHeader(failure.Status)
			return
		}
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/Sessions/Logout":
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && r.URL.Path == "/Users/"+f.userID+"/Views":
		_ = json.NewEncoder(w).Encode(map[string]any{"Items": f.views})
	case r.Method == http.MethodGet && r.URL.Path == "/Users/"+f.userID+"/Items":
		_ = json.NewEncoder(w).Encode(map[string]any{"Items": []any{}, "TotalRecordCount": 0})
	case r.Method == http.MethodGet && r.URL.Path == "/Users/"+f.userID+"/Items/Resume":
		response := f.resume[r.URL.Query().Get("ParentId")]
		if response.Status != 0 && response.Status != http.StatusOK {
			w.WriteHeader(response.Status)
			return
		}
		items := response.Items
		if items == nil {
			items = []map[string]any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Items": items, "TotalRecordCount": len(items)})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/Users/"+f.userID+"/Items/"):
		itemID := strings.TrimPrefix(r.URL.Path, "/Users/"+f.userID+"/Items/")
		found := f.items[itemID]
		if found == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(webProgItemJSON(*found))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/Shows/") && strings.HasSuffix(r.URL.Path, "/Episodes"):
		seriesID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/Shows/"), "/Episodes")
		items := []map[string]any{}
		for _, found := range f.items {
			if found.SeriesID == seriesID {
				items = append(items, webProgItemJSON(*found))
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Items": items, "TotalRecordCount": len(items)})
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/Sessions/Playing"):
		itemID, _ := body["ItemId"].(string)
		ticks := int64(0)
		if value, ok := body["PositionTicks"].(float64); ok {
			ticks = int64(value)
		}
		if found := f.items[itemID]; found != nil {
			found.PositionTicks = ticks
		}
		w.WriteHeader(http.StatusNoContent)
	case strings.HasPrefix(r.URL.Path, "/Users/"+f.userID+"/PlayedItems/"):
		itemID := strings.TrimPrefix(r.URL.Path, "/Users/"+f.userID+"/PlayedItems/")
		if found := f.items[itemID]; found != nil {
			found.Played = r.Method == http.MethodPost
			if r.Method == http.MethodDelete {
				// Jellyfin's UserItemData.MarkUnplayed clears the playback position.
				found.PositionTicks = 0
			}
		}
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/HideFromResume"):
		rest := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/Users/"+f.userID+"/Items/"), "/HideFromResume")
		if found := f.items[rest]; found != nil {
			found.Hidden = true
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

func webProgItemJSON(item webProgItem) map[string]any {
	mediaSourceID := item.MediaSourceID
	if mediaSourceID == "" {
		mediaSourceID = "source-" + item.ID
	}
	name := item.Name
	if name == "" {
		name = item.ID
	}
	return map[string]any{
		"Id":           item.ID,
		"Name":         name,
		"SeriesId":     item.SeriesID,
		"Etag":         item.Etag,
		"RunTimeTicks": item.RunTimeTicks,
		"MediaSources": []any{map[string]any{
			"Id":        mediaSourceID,
			"Container": "mp4",
			"MediaStreams": []any{
				map[string]any{"Index": 0, "Type": "Video", "Codec": "h264", "Width": 1920, "Height": 1080},
				map[string]any{"Index": 1, "Type": "Audio", "Codec": "aac", "Channels": 2, "IsDefault": true},
			},
		}},
		"UserData": map[string]any{
			"PlaybackPositionTicks": item.PositionTicks,
			"Played":                item.Played,
		},
	}
}

type webProgEnv struct {
	handler      http.Handler
	localStore   *video.Store
	connectionID string
	progressFile string
	moviesLib    string
	tvLib        string
}

func newWebProgEnv(t *testing.T, fake *webProgFake) webProgEnv {
	t.Helper()
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	directory := t.TempDir()
	videos := filepath.Join(directory, "videos")
	if err := os.MkdirAll(videos, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Film One.mp4", "Film Two.mp4"} {
		if err := os.WriteFile(filepath.Join(videos, name), []byte("video"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	localStore := video.NewStore("movies", videos, filepath.Join(directory, "video-cache.json"))
	if _, err := localStore.Scan(); err != nil {
		t.Fatal(err)
	}
	progressFile := filepath.Join(directory, "video-progress.json")
	handler, err := NewMulti(MultiConfig{
		AllowOpen:    true,
		ReadingState: filepath.Join(directory, "reading.json"),
		VideoState:   progressFile,
	}, []Library{{ID: "movies", Name: "Movies", Kind: "movies", Video: localStore}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closable, ok := handler.(interface{ Close() }); ok {
			closable.Close()
		}
	})
	created := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections",
		fmt.Sprintf(`{"server_url":%q,"username":"alice","password":"password"}`, fake.server.URL), nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create connection = %d %s", created.Code, created.Body.String())
	}
	var summary struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	return webProgEnv{
		handler:      handler,
		localStore:   localStore,
		connectionID: summary.ID,
		progressFile: progressFile,
		moviesLib:    "jellyfin-srv:" + summary.ID + ":view-movies",
		tvLib:        "jellyfin-srv:" + summary.ID + ":view-tv",
	}
}

func (e webProgEnv) progressRequest(t *testing.T, method, libraryID, itemID, body string) *httptest.ResponseRecorder {
	t.Helper()
	path := "/api/video-progress/" + url.PathEscape(libraryID) + "/" + url.PathEscape(itemID)
	return jellyfinAPIRequest(e.handler, method, path, body, nil)
}

func (e webProgEnv) assertNoLocalJellyfinProgress(t *testing.T) {
	t.Helper()
	store, err := video.OpenProgressStore(e.progressFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, progress := range store.List("default") {
		if strings.HasPrefix(progress.LibraryID, "jellyfin-srv:") {
			t.Fatalf("Jellyfin item persisted in local progress store: %+v", progress)
		}
	}
}

type webProgResponse struct {
	PositionSeconds float64 `json:"position_seconds"`
	DurationSeconds float64 `json:"duration_seconds"`
	Finished        bool    `json:"finished"`
	Revision        uint64  `json:"revision"`
}

type webProgView struct {
	ID        string `json:"id"`
	LibraryID string `json:"library_id"`
	Title     string `json:"title"`
	Progress  *struct {
		PositionSeconds float64 `json:"position_seconds"`
		DurationSeconds float64 `json:"duration_seconds"`
		Finished        bool    `json:"finished"`
		Revision        uint64  `json:"revision"`
	} `json:"progress"`
}

func webResumeItem(id, itemType string, positionSeconds, durationSeconds float64) map[string]any {
	item := map[string]any{
		"Id":           id,
		"Name":         "Title " + id,
		"Type":         itemType,
		"RunTimeTicks": int64(durationSeconds * 10_000_000),
		"UserData": map[string]any{
			"PlaybackPositionTicks": int64(positionSeconds * 10_000_000),
			"Played":                false,
		},
	}
	if itemType == "Episode" {
		item["SeriesId"] = "series-1"
	}
	return item
}

func TestJellyfinSourceProgressRoutesReadWritePatchDelete(t *testing.T) {
	fake := newWebProgFake(t)
	fake.addItem(webProgItem{
		ID: "movie-1", Etag: "etag-1", MediaSourceID: "source-1",
		RunTimeTicks: 5400 * 10_000_000, PositionTicks: 15_000_000,
	})
	env := newWebProgEnv(t, fake)
	movies := env.moviesLib

	read := env.progressRequest(t, http.MethodGet, movies, "movie-1", "")
	if read.Code != http.StatusOK || !strings.Contains(read.Body.String(), `"finished":false`) || !strings.Contains(read.Body.String(), `"revision":0`) {
		t.Fatalf("GET progress = %d %s", read.Code, read.Body.String())
	}
	var progress webProgResponse
	if err := json.Unmarshal(read.Body.Bytes(), &progress); err != nil {
		t.Fatal(err)
	}
	if progress.PositionSeconds != 1.5 || progress.DurationSeconds != 5400 || progress.Finished || progress.Revision != 0 {
		t.Fatalf("GET progress body = %+v", progress)
	}
	unknown := env.progressRequest(t, http.MethodGet, movies, "missing-1", "")
	if unknown.Code != http.StatusOK || !strings.Contains(unknown.Body.String(), `"position_seconds":0`) ||
		!strings.Contains(unknown.Body.String(), `"duration_seconds":0`) || !strings.Contains(unknown.Body.String(), `"finished":false`) ||
		!strings.Contains(unknown.Body.String(), `"revision":0`) {
		t.Fatalf("GET unknown = %d %s", unknown.Code, unknown.Body.String())
	}

	first := env.progressRequest(t, http.MethodPut, movies, "movie-1",
		`{"position_seconds":12.5,"duration_seconds":5400,"expected_media_revision":"etag-1","expected_revision":99}`)
	if first.Code != http.StatusOK {
		t.Fatalf("PUT 1 = %d %s", first.Code, first.Body.String())
	}
	second := env.progressRequest(t, http.MethodPut, movies, "movie-1", `{"position_seconds":25,"duration_seconds":5400}`)
	if second.Code != http.StatusOK {
		t.Fatalf("PUT 2 = %d %s", second.Code, second.Body.String())
	}
	finished := env.progressRequest(t, http.MethodPut, movies, "movie-1", `{"position_seconds":30,"duration_seconds":5400,"finished":true}`)
	if finished.Code != http.StatusOK {
		t.Fatalf("PUT finished = %d %s", finished.Code, finished.Body.String())
	}
	if err := json.Unmarshal(finished.Body.Bytes(), &progress); err != nil {
		t.Fatal(err)
	}
	if !progress.Finished || progress.PositionSeconds != 30 || progress.Revision != 0 {
		t.Fatalf("finished progress = %+v", progress)
	}

	unplayed := env.progressRequest(t, http.MethodPatch, movies, "movie-1", `{"finished":false}`)
	if unplayed.Code != http.StatusOK || !strings.Contains(unplayed.Body.String(), `"finished":false`) {
		t.Fatalf("PATCH finished=false = %d %s", unplayed.Code, unplayed.Body.String())
	}
	writesBefore := fake.writeCount()
	dismiss := env.progressRequest(t, http.MethodPatch, movies, "movie-1", `{"dismissed":true}`)
	if dismiss.Code != http.StatusOK || fake.writeCount() != writesBefore+1 {
		t.Fatalf("PATCH dismissed=true = %d %s", dismiss.Code, dismiss.Body.String())
	}
	writesBefore = fake.writeCount()
	noop := env.progressRequest(t, http.MethodPatch, movies, "movie-1", `{"dismissed":false}`)
	if noop.Code != http.StatusOK || fake.writeCount() != writesBefore {
		t.Fatalf("PATCH dismissed=false = %d %s writes %d->%d", noop.Code, noop.Body.String(), writesBefore, fake.writeCount())
	}

	start := env.progressRequest(t, http.MethodPut, movies, "movie-1", `{"position_seconds":40,"duration_seconds":5400,"explicit_seek":true}`)
	if start.Code != http.StatusOK {
		t.Fatalf("PUT before delete = %d %s", start.Code, start.Body.String())
	}
	deleted := env.progressRequest(t, http.MethodDelete, movies, "movie-1", "")
	if deleted.Code != http.StatusOK {
		t.Fatalf("DELETE = %d %s", deleted.Code, deleted.Body.String())
	}
	var after webProgResponse
	if err := json.Unmarshal(deleted.Body.Bytes(), &after); err != nil || after.PositionSeconds != 0 || after.Finished {
		t.Fatalf("DELETE response = %s (%v)", deleted.Body.String(), err)
	}

	var calls []webProgCall
	for _, call := range fake.callsCopy() {
		if strings.HasPrefix(call.Path, "/Sessions/Playing") || strings.Contains(call.Path, "/PlayedItems/") || strings.HasSuffix(call.Path, "/HideFromResume") {
			calls = append(calls, call)
		}
	}
	var actions []string
	for _, call := range calls {
		action := call.Method + " " + call.Path
		if strings.HasSuffix(call.Path, "/HideFromResume") {
			action += "?hide=" + call.Query.Get("hide")
		}
		actions = append(actions, action)
	}
	joined := strings.Join(actions, "|")
	for _, want := range []string{
		"POST /Sessions/Playing",
		"POST /Sessions/Playing/Progress",
		"POST /Sessions/Playing/Stopped",
		"POST /Users/jf-user-1/PlayedItems/movie-1",
		"DELETE /Users/jf-user-1/PlayedItems/movie-1",
		"POST /Users/jf-user-1/Items/movie-1/HideFromResume?hide=true",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing Jellyfin call %q in %s", want, joined)
		}
	}
	if fake.item("movie-1").Hidden != true {
		t.Fatal("HideFromResume did not reach Jellyfin")
	}
	env.assertNoLocalJellyfinProgress(t)

	// A stale media revision is the existing 412 video_media_changed contract.
	stale := env.progressRequest(t, http.MethodPut, movies, "movie-1",
		`{"position_seconds":10,"duration_seconds":5400,"expected_media_revision":"old-etag","explicit_seek":true}`)
	if stale.Code != http.StatusPreconditionFailed || !strings.Contains(stale.Body.String(), "video_media_changed") {
		t.Fatalf("stale media revision = %d %s", stale.Code, stale.Body.String())
	}
}

func TestJellyfinSourceProgressPatchEpisodeWatchedAndUnwatched(t *testing.T) {
	fake := newWebProgFake(t)
	fake.addItem(webProgItem{
		ID: "episode-1", Name: "Pilot", Etag: "etag-episode-1", MediaSourceID: "source-episode-1",
		RunTimeTicks: 1500 * 10_000_000,
	})
	env := newWebProgEnv(t, fake)
	tv := env.tvLib

	watched := env.progressRequest(t, http.MethodPatch, tv, "episode-1", `{"finished":true}`)
	if watched.Code != http.StatusOK {
		t.Fatalf("PATCH episode finished=true = %d %s", watched.Code, watched.Body.String())
	}
	var progress webProgResponse
	if err := json.Unmarshal(watched.Body.Bytes(), &progress); err != nil {
		t.Fatal(err)
	}
	if !progress.Finished || !fake.item("episode-1").Played {
		t.Fatalf("watched episode progress = %+v, Jellyfin item = %+v", progress, fake.item("episode-1"))
	}

	unwatched := env.progressRequest(t, http.MethodPatch, tv, "episode-1", `{"finished":false}`)
	if unwatched.Code != http.StatusOK {
		t.Fatalf("PATCH episode finished=false = %d %s", unwatched.Code, unwatched.Body.String())
	}
	if err := json.Unmarshal(unwatched.Body.Bytes(), &progress); err != nil {
		t.Fatal(err)
	}
	if progress.Finished || fake.item("episode-1").Played {
		t.Fatalf("unwatched episode progress = %+v, Jellyfin item = %+v", progress, fake.item("episode-1"))
	}

	var playedCalls []string
	for _, call := range fake.callsCopy() {
		if call.Query.Get("api_key") != "" || call.Query.Get("Token") != "" || strings.Contains(call.Path, fake.token) {
			t.Fatalf("Jellyfin call leaked token into URL: %+v", call)
		}
		if strings.HasPrefix(call.Path, "/Users/"+fake.userID+"/PlayedItems/") {
			playedCalls = append(playedCalls, call.Method+" "+call.Path)
			if !strings.Contains(call.AuthHeader, fake.token) {
				t.Fatalf("PlayedItems call lacks auth header: %+v", call)
			}
		}
	}
	want := []string{
		"POST /Users/" + fake.userID + "/PlayedItems/episode-1",
		"DELETE /Users/" + fake.userID + "/PlayedItems/episode-1",
	}
	if strings.Join(playedCalls, "|") != strings.Join(want, "|") {
		t.Fatalf("PlayedItems calls = %v, want %v", playedCalls, want)
	}
	env.assertNoLocalJellyfinProgress(t)
}

func TestJellyfinSourceProgressUnwatchClearsNearEndEpisode(t *testing.T) {
	fake := newWebProgFake(t)
	fake.addItem(webProgItem{
		ID: "episode-1", Name: "Pilot", SeriesID: "series-1", Etag: "etag-episode-1", MediaSourceID: "source-episode-1",
		RunTimeTicks: 100 * 10_000_000, PositionTicks: 96 * 10_000_000, Played: true,
	})
	env := newWebProgEnv(t, fake)
	tv := env.tvLib
	cataloguePath := "/api/videos?library=" + url.QueryEscape(tv) + "&show=series-1"

	var before webProgResponse
	beforeRead := env.progressRequest(t, http.MethodGet, tv, "episode-1", "")
	if beforeRead.Code != http.StatusOK || json.Unmarshal(beforeRead.Body.Bytes(), &before) != nil ||
		!before.Finished || before.PositionSeconds != 96 {
		t.Fatalf("positioned episode progress before = %d %+v %s", beforeRead.Code, before, beforeRead.Body.String())
	}
	beforeCatalogue := jellyfinAPIRequest(env.handler, http.MethodGet, cataloguePath, "", nil)
	if beforeCatalogue.Code != http.StatusOK || !strings.Contains(beforeCatalogue.Body.String(), `"finished":true`) ||
		!strings.Contains(beforeCatalogue.Body.String(), `"position_seconds":96`) {
		t.Fatalf("catalogue before = %d %s", beforeCatalogue.Code, beforeCatalogue.Body.String())
	}

	unwatched := env.progressRequest(t, http.MethodPatch, tv, "episode-1", `{"finished":false}`)
	if unwatched.Code != http.StatusOK {
		t.Fatalf("PATCH episode finished=false = %d %s", unwatched.Code, unwatched.Body.String())
	}
	var progress webProgResponse
	if err := json.Unmarshal(unwatched.Body.Bytes(), &progress); err != nil {
		t.Fatal(err)
	}
	if progress.Finished || progress.PositionSeconds != 0 || progress.DurationSeconds != 100 {
		t.Fatalf("unwatched positioned episode progress = %+v", progress)
	}
	if found := fake.item("episode-1"); found.Played || found.PositionTicks != 0 {
		t.Fatalf("Jellyfin item after unwatch = %+v", found)
	}

	afterRead := env.progressRequest(t, http.MethodGet, tv, "episode-1", "")
	if afterRead.Code != http.StatusOK || json.Unmarshal(afterRead.Body.Bytes(), &progress) != nil ||
		progress.Finished || progress.PositionSeconds != 0 {
		t.Fatalf("GET after unwatch = %d %+v %s", afterRead.Code, progress, afterRead.Body.String())
	}
	afterCatalogue := jellyfinAPIRequest(env.handler, http.MethodGet, cataloguePath, "", nil)
	if afterCatalogue.Code != http.StatusOK {
		t.Fatalf("catalogue after = %d %s", afterCatalogue.Code, afterCatalogue.Body.String())
	}
	var views []struct {
		Progress *webProgResponse `json:"progress"`
	}
	if err := json.Unmarshal(afterCatalogue.Body.Bytes(), &views); err != nil || len(views) != 1 ||
		views[0].Progress == nil || views[0].Progress.Finished || views[0].Progress.PositionSeconds != 0 {
		t.Fatalf("catalogue after views = %+v (%v)", views, err)
	}

	var deletes int
	for _, call := range fake.callsCopy() {
		if call.Query.Get("api_key") != "" || call.Query.Get("Token") != "" || strings.Contains(call.Path, fake.token) {
			t.Fatalf("Jellyfin call leaked token into URL: %+v", call)
		}
		if call.Method == http.MethodDelete && call.Path == "/Users/"+fake.userID+"/PlayedItems/episode-1" {
			deletes++
			if !strings.Contains(call.AuthHeader, fake.token) {
				t.Fatalf("PlayedItems DELETE lacks auth header: %+v", call)
			}
		}
	}
	if deletes != 1 {
		t.Fatalf("PlayedItems DELETE calls = %d, want 1", deletes)
	}
	env.assertNoLocalJellyfinProgress(t)
}

func TestJellyfinSourceProgressPassiveGuard409AndExplicitSeek(t *testing.T) {
	fake := newWebProgFake(t)
	fake.addItem(webProgItem{
		ID: "movie-1", Etag: "etag-1", MediaSourceID: "source-1",
		RunTimeTicks: 100 * 10_000_000,
	})
	env := newWebProgEnv(t, fake)
	movies := env.moviesLib

	if response := env.progressRequest(t, http.MethodPut, movies, "movie-1", `{"position_seconds":20,"duration_seconds":100}`); response.Code != http.StatusOK {
		t.Fatalf("forward PUT = %d %s", response.Code, response.Body.String())
	}
	writes := fake.writeCount()
	backward := env.progressRequest(t, http.MethodPut, movies, "movie-1", `{"position_seconds":10,"duration_seconds":100}`)
	if backward.Code != http.StatusConflict || !strings.Contains(backward.Body.String(), video.ErrProgressConflict.Error()) {
		t.Fatalf("passive backward = %d %q", backward.Code, backward.Body.String())
	}
	if fake.writeCount() != writes {
		t.Fatal("409 still wrote to Jellyfin")
	}
	seek := env.progressRequest(t, http.MethodPut, movies, "movie-1",
		`{"position_seconds":10,"duration_seconds":100,"explicit_seek":true,"expected_revision":0}`)
	if seek.Code != http.StatusOK {
		t.Fatalf("explicit seek = %d %s", seek.Code, seek.Body.String())
	}

	// Un-finishing a played item below 95% is passive 409.
	fake.updateItem("movie-1", func(item *webProgItem) { item.Played = true; item.PositionTicks = 10 * 10_000_000 })
	unfinish := env.progressRequest(t, http.MethodPut, movies, "movie-1", `{"position_seconds":20,"duration_seconds":100}`)
	if unfinish.Code != http.StatusConflict {
		t.Fatalf("passive un-finish = %d %s", unfinish.Code, unfinish.Body.String())
	}
	// The >=95% rule wins before the un-finish check.
	finished := env.progressRequest(t, http.MethodPut, movies, "movie-1", `{"position_seconds":96,"duration_seconds":100}`)
	if finished.Code != http.StatusOK || !strings.Contains(finished.Body.String(), `"finished":true`) {
		t.Fatalf("95%% checkpoint = %d %s", finished.Code, finished.Body.String())
	}
}

func TestJellyfinSourceProgressFailuresReturn502AndNeverPersistLocally(t *testing.T) {
	fake := newWebProgFake(t)
	fake.addItem(webProgItem{
		ID: "movie-1", Etag: "etag-1", MediaSourceID: "source-1",
		RunTimeTicks: 300 * 10_000_000,
	})
	env := newWebProgEnv(t, fake)
	movies := env.moviesLib

	fake.addFailure(http.MethodPost, "/Sessions/Playing", http.StatusInternalServerError)
	failed := env.progressRequest(t, http.MethodPut, movies, "movie-1", `{"position_seconds":10,"duration_seconds":300}`)
	if failed.Code != http.StatusBadGateway && failed.Code != http.StatusServiceUnavailable {
		t.Fatalf("failed session write = %d %s", failed.Code, failed.Body.String())
	}
	env.assertNoLocalJellyfinProgress(t)

	fake.clearFailures()
	fake.addFailure(http.MethodPost, "/Users/jf-user-1/PlayedItems/", http.StatusInternalServerError)
	failed = env.progressRequest(t, http.MethodPut, movies, "movie-1", `{"position_seconds":96,"duration_seconds":100}`)
	if failed.Code != http.StatusBadGateway && failed.Code != http.StatusServiceUnavailable {
		t.Fatalf("failed PlayedItems = %d %s", failed.Code, failed.Body.String())
	}
	env.assertNoLocalJellyfinProgress(t)

	if _, err := os.Stat(env.progressFile); err == nil {
		env.assertNoLocalJellyfinProgress(t)
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestJellyfinSourceProgressAuthFailureMapsReauth(t *testing.T) {
	fake := newWebProgFake(t)
	fake.addItem(webProgItem{
		ID: "movie-1", Etag: "etag-1", MediaSourceID: "source-1",
		RunTimeTicks: 300 * 10_000_000,
	})
	env := newWebProgEnv(t, fake)
	movies := env.moviesLib

	fake.addFailure(http.MethodGet, "/Users/jf-user-1/Items/movie-1", http.StatusUnauthorized)
	response := env.progressRequest(t, http.MethodGet, movies, "movie-1", "")
	if response.Code != http.StatusBadGateway || !strings.Contains(response.Body.String(), `"code":"jellyfin_reauth"`) {
		t.Fatalf("401 progress = %d %s", response.Code, response.Body.String())
	}
	listed := jellyfinAPIRequest(env.handler, http.MethodGet, "/api/jellyfin/connections", "", nil)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"status":"reauth"`) {
		t.Fatalf("connections after 401 = %d %s", listed.Code, listed.Body.String())
	}
	fake.clearFailures()
	callsBefore := len(fake.callsCopy())
	write := env.progressRequest(t, http.MethodPatch, movies, "movie-1", `{"finished":true}`)
	if write.Code != http.StatusBadGateway || !strings.Contains(write.Body.String(), `"code":"jellyfin_reauth"`) {
		t.Fatalf("flagged write = %d %s", write.Code, write.Body.String())
	}
	if len(fake.callsCopy()) != callsBefore {
		t.Fatal("flagged connection still called Jellyfin")
	}
}

func TestJellyfinSourceContinueMergesLocalThenJellyfinResume(t *testing.T) {
	fake := newWebProgFake(t)
	env := newWebProgEnv(t, fake)
	localItem := env.localStore.Items()[0]
	if response := env.progressRequest(t, http.MethodPut, "movies", localItem.ID, `{"position_seconds":30,"duration_seconds":100}`); response.Code != http.StatusOK {
		t.Fatalf("seed local progress = %d %s", response.Code, response.Body.String())
	}

	fake.setResume("view-movies", webProgResume{Items: []map[string]any{
		webResumeItem("jf-movie-1", "Movie", 30, 100),
		webResumeItem("jf-movie-1", "Movie", 30, 100),
		webResumeItem("jf-movie-zero", "Movie", 0, 100),
		webResumeItem("jf-movie-done", "Movie", 96, 100),
		webResumeItem("jf-movie-2", "Movie", 40, 100),
	}})
	fake.setResume("view-tv", webProgResume{Items: []map[string]any{
		webResumeItem("jf-episode-1", "Episode", 20, 100),
	}})

	first := jellyfinAPIRequest(env.handler, http.MethodGet, "/api/video-progress?continue=1&limit=3", "", nil)
	if first.Code != http.StatusOK {
		t.Fatalf("continue=1 = %d %s", first.Code, first.Body.String())
	}
	var views []webProgView
	if err := json.Unmarshal(first.Body.Bytes(), &views); err != nil {
		t.Fatalf("continue body %s: %v", first.Body.String(), err)
	}
	if len(views) != 3 {
		t.Fatalf("continue views = %+v, want 3", views)
	}
	if views[0].LibraryID != "movies" || views[0].ID != localItem.ID || views[0].Progress == nil || views[0].Progress.PositionSeconds != 30 {
		t.Fatalf("first continue view = %+v, want local row first", views[0])
	}
	if views[1].LibraryID != env.moviesLib || views[1].ID != "jf-movie-1" || views[1].Progress == nil || views[1].Progress.PositionSeconds != 30 {
		t.Fatalf("second continue view = %+v", views[1])
	}
	if views[2].LibraryID != env.moviesLib || views[2].ID != "jf-movie-2" || views[2].Progress == nil || views[2].Progress.PositionSeconds != 40 {
		t.Fatalf("third continue view = %+v", views[2])
	}
	// Local row count reduces the Jellyfin request Limit to the remaining need.
	var resumeCalls []webProgCall
	for _, call := range fake.callsCopy() {
		if call.Path == "/Users/jf-user-1/Items/Resume" {
			resumeCalls = append(resumeCalls, call)
		}
	}
	if len(resumeCalls) != 1 || resumeCalls[0].Query.Get("ParentId") != "view-movies" ||
		resumeCalls[0].Query.Get("MediaTypes") != "Video" || resumeCalls[0].Query.Get("Limit") != "2" {
		t.Fatalf("resume calls = %+v", resumeCalls)
	}

	wider := jellyfinAPIRequest(env.handler, http.MethodGet, "/api/video-progress?continue=1&limit=4", "", nil)
	if wider.Code != http.StatusOK {
		t.Fatalf("continue limit 4 = %d %s", wider.Code, wider.Body.String())
	}
	views = nil
	if err := json.Unmarshal(wider.Body.Bytes(), &views); err != nil || len(views) != 4 {
		t.Fatalf("continue limit 4 views = %+v (%v)", views, err)
	}
	if views[3].LibraryID != env.tvLib || views[3].ID != "jf-episode-1" {
		t.Fatalf("fourth continue view = %+v", views[3])
	}

	// A failed view is skipped without breaking the local row.
	fake.setResume("view-movies", webProgResume{Status: http.StatusInternalServerError})
	failed := jellyfinAPIRequest(env.handler, http.MethodGet, "/api/video-progress?continue=1&limit=3", "", nil)
	if failed.Code != http.StatusOK {
		t.Fatalf("continue with failed view = %d %s", failed.Code, failed.Body.String())
	}
	views = nil
	if err := json.Unmarshal(failed.Body.Bytes(), &views); err != nil || len(views) != 2 || views[0].LibraryID != "movies" {
		t.Fatalf("continue with failed view = %+v (%v)", views, err)
	}

	// A 401 view is skipped too; local rows survive and the connection is flagged.
	fake.setResume("view-movies", webProgResume{Status: http.StatusUnauthorized})
	unauthorized := jellyfinAPIRequest(env.handler, http.MethodGet, "/api/video-progress?continue=1&limit=3", "", nil)
	if unauthorized.Code != http.StatusOK {
		t.Fatalf("continue with 401 = %d %s", unauthorized.Code, unauthorized.Body.String())
	}
	views = nil
	if err := json.Unmarshal(unauthorized.Body.Bytes(), &views); err != nil || len(views) != 1 || views[0].LibraryID != "movies" {
		t.Fatalf("continue with 401 view = %+v (%v)", views, err)
	}
	listed := jellyfinAPIRequest(env.handler, http.MethodGet, "/api/jellyfin/connections", "", nil)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"status":"reauth"`) {
		t.Fatalf("connections after 401 resume = %d %s", listed.Code, listed.Body.String())
	}
	env.assertNoLocalJellyfinProgress(t)
}
