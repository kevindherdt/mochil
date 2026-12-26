package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mochil/internal/video"
)

type progressFakeItem struct {
	ID            string
	Name          string
	Etag          string
	MediaSourceID string
	RunTimeTicks  int64
	PositionTicks int64
	Played        bool
	Hidden        bool
}

type progressCall struct {
	Method string
	Path   string
	Query  url.Values
	Body   map[string]any
}

type progressFailure struct {
	Method string
	Prefix string
	Status int
}

type progressResumeResponse struct {
	Status int
	Items  []map[string]any
}

type progressFake struct {
	mu       sync.Mutex
	server   *httptest.Server
	userID   string
	token    string
	items    map[string]*progressFakeItem
	views    []map[string]any
	calls    []progressCall
	failures []progressFailure
	resume   map[string]progressResumeResponse
}

func newProgressFake(t *testing.T) *progressFake {
	t.Helper()
	fake := &progressFake{
		userID: "jf-user-1",
		token:  "progress-secret-token",
		items:  map[string]*progressFakeItem{},
		views: []map[string]any{
			{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": len("0")},
			{"Id": "view-tv", "Name": "TV", "CollectionType": "tvshows", "RecursiveItemCount": len("0")},
		},
		resume: map[string]progressResumeResponse{},
	}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *progressFake) addItem(item progressFakeItem) {
	f.mu.Lock()
	defer f.mu.Unlock()
	copied := item
	f.items[item.ID] = &copied
}

func (f *progressFake) item(id string) progressFakeItem {
	f.mu.Lock()
	defer f.mu.Unlock()
	if found := f.items[id]; found != nil {
		return *found
	}
	return progressFakeItem{}
}

func (f *progressFake) updateItem(id string, update func(*progressFakeItem)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if found := f.items[id]; found != nil {
		update(found)
	}
}

func (f *progressFake) addFailure(method, prefix string, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures = append(f.failures, progressFailure{Method: method, Prefix: prefix, Status: status})
}

func (f *progressFake) clearFailures() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures = nil
}

func (f *progressFake) setResume(viewID string, response progressResumeResponse) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resume[viewID] = response
}

func (f *progressFake) callsCopy() []progressCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]progressCall, len(f.calls))
	copy(out, f.calls)
	return out
}

func (f *progressFake) countMethodPath(method, prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, call := range f.calls {
		if call.Method == method && strings.HasPrefix(call.Path, prefix) {
			count++
		}
	}
	return count
}

func (f *progressFake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var body map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	call := progressCall{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Body: body}

	if r.Method == http.MethodPost && r.URL.Path == "/Users/AuthenticateByName" {
		var credentials struct {
			Username string `json:"Username"`
			Pw       string `json:"Pw"`
		}
		if encode, err := json.Marshal(body); err == nil {
			_ = json.Unmarshal(encode, &credentials)
		}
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
	if headerValue(r.Header.Get("X-Emby-Authorization"), "Token") != f.token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.calls = append(f.calls, call)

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
		if strings.Contains(itemID, "/") {
			http.NotFound(w, r)
			return
		}
		found := f.items[itemID]
		if found == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(progressItemJSON(*found))
	case (r.Method == http.MethodPost || r.Method == http.MethodDelete) && strings.HasPrefix(r.URL.Path, "/Sessions/Playing"):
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

func progressItemJSON(item progressFakeItem) map[string]any {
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
		"Etag":         item.Etag,
		"RunTimeTicks": item.RunTimeTicks,
		"MediaSources": []any{map[string]any{
			"Id":           mediaSourceID,
			"Container":    "mp4",
			"MediaStreams": []any{},
		}},
		"UserData": map[string]any{
			"PlaybackPositionTicks": item.PositionTicks,
			"Played":                item.Played,
		},
	}
}

func newProgressTestService(t *testing.T, fake *progressFake, options Options) (*Service, *Store, string, string, string) {
	t.Helper()
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewServiceWithOptions(store, options)
	t.Cleanup(service.Close)
	summary, err := service.AddPassword(context.Background(), "acct", fake.server.URL, "alice", "password")
	if err != nil {
		t.Fatalf("AddPassword: %v", err)
	}
	return service, store, summary.ID, LibraryID(summary.ID, "view-movies"), LibraryID(summary.ID, "view-tv")
}

func TestJellyfinProgressGetTickMathAndUnknownItem(t *testing.T) {
	fake := newProgressFake(t)
	fake.addItem(progressFakeItem{
		ID: "movie-1", Etag: "etag-1", MediaSourceID: "source-1",
		RunTimeTicks: 5400 * 10_000_000, PositionTicks: 15_000_000,
	})
	service, _, _, movies, _ := newProgressTestService(t, fake, Options{})

	progress, err := service.GetProgress(context.Background(), "acct", movies, "movie-1")
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if progress.PositionSeconds != 1.5 || progress.DurationSeconds != 5400 || progress.Finished || progress.Revision != 0 {
		t.Fatalf("progress = %+v", progress)
	}
	var itemFields string
	for _, call := range fake.callsCopy() {
		if call.Method == http.MethodGet && call.Path == "/Users/jf-user-1/Items/movie-1" {
			itemFields = call.Query.Get("Fields")
		}
	}
	if itemFields != "UserData,RunTimeTicks" {
		t.Fatalf("GET item Fields = %q, want UserData,RunTimeTicks", itemFields)
	}

	unknown, err := service.GetProgress(context.Background(), "acct", movies, "missing-1")
	if err != nil {
		t.Fatalf("GetProgress unknown: %v", err)
	}
	if unknown != (Progress{}) {
		t.Fatalf("unknown progress = %+v, want zeros", unknown)
	}

	// Tick maths: round(position * 10,000,000), first Playing then Progress.
	if _, err := service.SaveProgress(context.Background(), "acct", movies, "movie-1", ProgressInput{PositionSeconds: 2.23456781, DurationSeconds: 5400}); err != nil {
		t.Fatalf("SaveProgress 1: %v", err)
	}
	if _, err := service.SaveProgress(context.Background(), "acct", movies, "movie-1", ProgressInput{PositionSeconds: 2.23456789, DurationSeconds: 5400}); err != nil {
		t.Fatalf("SaveProgress 2: %v", err)
	}
	var ticks []int64
	for _, call := range fake.callsCopy() {
		if call.Method == http.MethodPost && strings.HasPrefix(call.Path, "/Sessions/Playing") {
			ticks = append(ticks, int64(call.Body["PositionTicks"].(float64)))
		}
	}
	if len(ticks) != 2 || ticks[0] != 22_345_678 || ticks[1] != 22_345_679 {
		t.Fatalf("session ticks = %v, want [22345678 22345679]", ticks)
	}
}

func TestJellyfinProgress95RuleBeforeUnfinishAndPassiveGuard(t *testing.T) {
	fake := newProgressFake(t)
	fake.addItem(progressFakeItem{
		ID: "movie-1", Etag: "etag-1", MediaSourceID: "source-1",
		RunTimeTicks: 100 * 10_000_000,
	})
	service, _, _, movies, _ := newProgressTestService(t, fake, Options{})
	ctx := context.Background()

	if _, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{PositionSeconds: 20, DurationSeconds: 100}); err != nil {
		t.Fatalf("initial forward save: %v", err)
	}
	writesBefore := len(fake.callsCopy())
	if _, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{PositionSeconds: 10, DurationSeconds: 100}); !errors.Is(err, video.ErrProgressConflict) {
		t.Fatalf("passive backward err = %v, want ErrProgressConflict", err)
	}
	if calls := fake.callsCopy(); len(calls) != writesBefore+1 { // only the item read happened
		for _, call := range calls[writesBefore:] {
			t.Fatalf("backward refusal wrote to Jellyfin: %s %s", call.Method, call.Path)
		}
	}
	if fake.item("movie-1").PositionTicks != 20*10_000_000 {
		t.Fatalf("backward refusal changed position: %+v", fake.item("movie-1"))
	}

	if _, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{PositionSeconds: 10, DurationSeconds: 100, ExplicitSeek: true}); err != nil {
		t.Fatalf("explicit seek: %v", err)
	}
	if fake.item("movie-1").PositionTicks != 10*10_000_000 {
		t.Fatalf("explicit seek position = %+v", fake.item("movie-1"))
	}

	// A played item cannot be passively un-finished below the 95% rule.
	fake.updateItem("movie-1", func(item *progressFakeItem) { item.Played = true })
	writesBefore = len(fake.callsCopy())
	if _, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{PositionSeconds: 20, DurationSeconds: 100}); !errors.Is(err, video.ErrProgressConflict) {
		t.Fatalf("passive un-finish err = %v, want ErrProgressConflict", err)
	}
	if len(fake.callsCopy()) != writesBefore+1 {
		t.Fatalf("passive un-finish wrote to Jellyfin")
	}

	// At >=95% the played rule applies first, so a plain checkpoint finished=false
	// is treated as played and accepted for a currently played item.
	fake.updateItem("movie-1", func(item *progressFakeItem) { item.Played = true; item.PositionTicks = 10 * 10_000_000 })
	if _, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{PositionSeconds: 96, DurationSeconds: 100}); err != nil {
		t.Fatalf("95%% checkpoint: %v", err)
	}
	if !fake.item("movie-1").Played {
		t.Fatal("95% checkpoint did not leave item played")
	}
	calls := fake.callsCopy()
	sawStopped, sawPlayed := false, false
	for _, call := range calls[writesBefore:] {
		if call.Method == http.MethodPost && call.Path == "/Sessions/Playing/Stopped" {
			sawStopped = true
		}
		if call.Method == http.MethodPost && call.Path == "/Users/jf-user-1/PlayedItems/movie-1" {
			sawPlayed = true
		}
	}
	if !sawStopped || !sawPlayed {
		t.Fatalf("95%% checkpoint stopped=%v played=%v, calls=%+v", sawStopped, sawPlayed, calls[writesBefore:])
	}
}

func TestJellyfinProgressSessionFlowAndRestart(t *testing.T) {
	fake := newProgressFake(t)
	fake.addItem(progressFakeItem{
		ID: "movie-1", Etag: "etag-1", MediaSourceID: "source-1",
		RunTimeTicks: 300 * 10_000_000,
	})
	service, _, _, movies, _ := newProgressTestService(t, fake, Options{})
	ctx := context.Background()

	if _, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{PositionSeconds: 10, DurationSeconds: 300}); err != nil {
		t.Fatalf("first save: %v", err)
	}
	if _, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{PositionSeconds: 20, DurationSeconds: 300}); err != nil {
		t.Fatalf("second save: %v", err)
	}
	progress, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{PositionSeconds: 30, DurationSeconds: 300, Finished: true})
	if err != nil {
		t.Fatalf("finished save: %v", err)
	}
	if !progress.Finished || progress.PositionSeconds != 30 || progress.Revision != 0 {
		t.Fatalf("finished progress = %+v", progress)
	}

	var sessionCalls []progressCall
	playedAt := -1
	for index, call := range fake.callsCopy() {
		if strings.HasPrefix(call.Path, "/Sessions/Playing") {
			sessionCalls = append(sessionCalls, call)
			if call.Path == "/Users/jf-user-1/PlayedItems/movie-1" {
				playedAt = index
			}
		}
		if call.Method == http.MethodPost && call.Path == "/Users/jf-user-1/PlayedItems/movie-1" {
			playedAt = index
		}
	}
	if len(sessionCalls) != 3 ||
		sessionCalls[0].Path != "/Sessions/Playing" ||
		sessionCalls[1].Path != "/Sessions/Playing/Progress" ||
		sessionCalls[2].Path != "/Sessions/Playing/Stopped" {
		t.Fatalf("session calls = %+v", sessionCalls)
	}
	sessionID, _ := sessionCalls[0].Body["PlaySessionId"].(string)
	if sessionID == "" {
		t.Fatal("missing PlaySessionId")
	}
	for _, call := range sessionCalls {
		if call.Body["PlaySessionId"] != sessionID || call.Body["ItemId"] != "movie-1" ||
			call.Body["MediaSourceId"] != "source-1" || call.Body["CanSeek"] != true {
			t.Fatalf("session report = %+v", call.Body)
		}
	}
	wantTicks := []float64{100_000_000, 200_000_000, 300_000_000}
	for index, call := range sessionCalls {
		if call.Body["PositionTicks"] != wantTicks[index] {
			t.Fatalf("session %d ticks = %v, want %v", index, call.Body["PositionTicks"], wantTicks[index])
		}
	}
	if playedAt < 0 {
		t.Fatal("missing PlayedItems call")
	}
	calls := fake.callsCopy()
	stoppedAt := -1
	for index, call := range calls {
		if call.Path == "/Sessions/Playing/Stopped" {
			stoppedAt = index
		}
	}
	if stoppedAt < 0 || playedAt < stoppedAt {
		t.Fatalf("stopped at %d, played at %d", stoppedAt, playedAt)
	}

	// After Stopped the session is gone: the next write starts a new one.
	callsBeforeRestart := len(fake.callsCopy())
	if _, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{PositionSeconds: 40, DurationSeconds: 300, ExplicitSeek: true}); err != nil {
		t.Fatalf("restart save: %v", err)
	}
	restarted := 0
	for _, call := range fake.callsCopy()[callsBeforeRestart:] {
		if call.Method == http.MethodPost && call.Path == "/Sessions/Playing" {
			restarted++
			if call.Body["PlaySessionId"] == sessionID {
				t.Fatalf("restart reused stopped PlaySessionId %q", sessionID)
			}
		}
	}
	if restarted != 1 {
		t.Fatalf("restart Playing calls = %d, want 1", restarted)
	}
}

func TestJellyfinProgressSessionIdleExpiryEmitsStopped(t *testing.T) {
	fake := newProgressFake(t)
	fake.addItem(progressFakeItem{
		ID: "movie-1", Etag: "etag-1", MediaSourceID: "source-1",
		RunTimeTicks: 300 * 10_000_000,
	})
	service, _, _, movies, _ := newProgressTestService(t, fake, Options{
		ProgressIdleTTL:       80 * time.Millisecond,
		ProgressSweepInterval: 10 * time.Millisecond,
	})
	if _, err := service.SaveProgress(context.Background(), "acct", movies, "movie-1", ProgressInput{PositionSeconds: 10, DurationSeconds: 300}); err != nil {
		t.Fatalf("save: %v", err)
	}
	var playingID string
	for _, call := range fake.callsCopy() {
		if call.Path == "/Sessions/Playing" {
			playingID, _ = call.Body["PlaySessionId"].(string)
		}
	}
	if playingID == "" {
		t.Fatal("missing Playing report")
	}
	deadline := time.Now().Add(2 * time.Second)
	for fake.countMethodPath(http.MethodPost, "/Sessions/Playing/Stopped") == 0 {
		if time.Now().After(deadline) {
			t.Fatal("idle expiry did not emit Stopped")
		}
		time.Sleep(5 * time.Millisecond)
	}
	var stopped progressCall
	for _, call := range fake.callsCopy() {
		if call.Path == "/Sessions/Playing/Stopped" {
			stopped = call
		}
	}
	if stopped.Body["PlaySessionId"] != playingID || stopped.Body["PositionTicks"] != float64(100_000_000) ||
		stopped.Body["ItemId"] != "movie-1" || stopped.Body["MediaSourceId"] != "source-1" || stopped.Body["CanSeek"] != true {
		t.Fatalf("expiry Stopped = %+v", stopped.Body)
	}
	if fake.countMethodPath(http.MethodPost, "/Users/jf-user-1/PlayedItems/") != 0 {
		t.Fatal("idle expiry marked item played")
	}
	service.progressMu.Lock()
	remaining := len(service.progressSessions)
	service.progressMu.Unlock()
	if remaining != 0 {
		t.Fatalf("expired session map size = %d", remaining)
	}
}

func TestJellyfinProgressPatchAndDeleteCalls(t *testing.T) {
	fake := newProgressFake(t)
	fake.addItem(progressFakeItem{
		ID: "movie-1", Etag: "etag-1", MediaSourceID: "source-1",
		RunTimeTicks: 300 * 10_000_000,
	})
	service, _, _, movies, _ := newProgressTestService(t, fake, Options{})
	ctx := context.Background()
	yes, no := true, false

	progress, err := service.PatchProgress(ctx, "acct", movies, "movie-1", &yes, nil)
	if err != nil || !progress.Finished {
		t.Fatalf("patch finished=true: %+v %v", progress, err)
	}
	progress, err = service.PatchProgress(ctx, "acct", movies, "movie-1", &no, nil)
	if err != nil || progress.Finished {
		t.Fatalf("patch finished=false: %+v %v", progress, err)
	}
	if _, err := service.PatchProgress(ctx, "acct", movies, "movie-1", nil, &yes); err != nil {
		t.Fatalf("patch dismissed=true: %v", err)
	}
	writesBefore := len(fake.callsCopy())
	if _, err := service.PatchProgress(ctx, "acct", movies, "movie-1", nil, &no); err != nil {
		t.Fatalf("patch dismissed=false: %v", err)
	}
	if len(fake.callsCopy()) != writesBefore+1 {
		t.Fatalf("dismissed=false performed a write: %+v", fake.callsCopy()[writesBefore:])
	}

	var methods []string
	for _, call := range fake.callsCopy() {
		switch {
		case strings.HasPrefix(call.Path, "/Users/jf-user-1/PlayedItems/"):
			methods = append(methods, call.Method+" "+call.Path)
		case strings.HasSuffix(call.Path, "/HideFromResume"):
			methods = append(methods, call.Method+" "+call.Path+"?hide="+call.Query.Get("hide"))
		}
	}
	want := []string{
		"POST /Users/jf-user-1/PlayedItems/movie-1",
		"DELETE /Users/jf-user-1/PlayedItems/movie-1",
		"POST /Users/jf-user-1/Items/movie-1/HideFromResume?hide=true",
	}
	if strings.Join(methods, "|") != strings.Join(want, "|") {
		t.Fatalf("patch writes = %v, want %v", methods, want)
	}

	if _, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{PositionSeconds: 25, DurationSeconds: 300, ExplicitSeek: true}); err != nil {
		t.Fatalf("save before delete: %v", err)
	}
	writesBefore = len(fake.callsCopy())
	progress, err = service.DeleteProgress(ctx, "acct", movies, "movie-1")
	if err != nil {
		t.Fatalf("delete progress: %v", err)
	}
	if progress.PositionSeconds != 0 || progress.Finished {
		t.Fatalf("delete progress response = %+v", progress)
	}
	calls := fake.callsCopy()[writesBefore:]
	var actions []string
	for _, call := range calls {
		if call.Method == http.MethodGet {
			continue
		}
		action := call.Method + " " + call.Path
		if strings.HasSuffix(call.Path, "/HideFromResume") {
			action += "?hide=" + call.Query.Get("hide")
		}
		actions = append(actions, action)
	}
	wantActions := []string{
		"POST /Sessions/Playing/Stopped",
		"DELETE /Users/jf-user-1/PlayedItems/movie-1",
		"POST /Users/jf-user-1/Items/movie-1/HideFromResume?hide=true",
	}
	if strings.Join(actions, "|") != strings.Join(wantActions, "|") {
		t.Fatalf("delete actions = %v, want %v", actions, wantActions)
	}
	if len(calls) == 0 || calls[len(calls)-1].Method != http.MethodGet {
		t.Fatalf("delete did not end with follow-up read: %+v", calls)
	}
	if stopped := calls[0]; stopped.Body["PositionTicks"] != float64(250_000_000) {
		t.Fatalf("stop ticks = %v", stopped.Body["PositionTicks"])
	}
}

func TestJellyfinProgressPatchUnwatchResetsNearEndPosition(t *testing.T) {
	fake := newProgressFake(t)
	fake.addItem(progressFakeItem{
		ID: "episode-1", Etag: "etag-episode-1", MediaSourceID: "source-episode-1",
		RunTimeTicks: 100 * 10_000_000, PositionTicks: 96 * 10_000_000, Played: true,
	})
	service, _, _, _, tv := newProgressTestService(t, fake, Options{})
	ctx := context.Background()
	no := false
	before, err := service.GetProgress(ctx, "acct", tv, "episode-1")
	if err != nil || !before.Finished || before.PositionSeconds != 96 || before.DurationSeconds != 100 {
		t.Fatalf("positioned episode before = %+v, %v", before, err)
	}
	progress, err := service.PatchProgress(ctx, "acct", tv, "episode-1", &no, nil)
	if err != nil {
		t.Fatalf("patch finished=false: %v", err)
	}
	if progress.Finished || progress.PositionSeconds != 0 || progress.DurationSeconds != 100 {
		t.Fatalf("unwatched positioned episode = %+v", progress)
	}
	if found := fake.item("episode-1"); found.Played || found.PositionTicks != 0 {
		t.Fatalf("Jellyfin item after unwatch = %+v", found)
	}
	after, err := service.GetProgress(ctx, "acct", tv, "episode-1")
	if err != nil || after.Finished || after.PositionSeconds != 0 {
		t.Fatalf("positioned episode after = %+v, %v", after, err)
	}
}

func TestJellyfinProgressMediaRevisionFailureAndReauth(t *testing.T) {
	fake := newProgressFake(t)
	fake.addItem(progressFakeItem{
		ID: "movie-1", Etag: "etag-1", MediaSourceID: "source-1",
		RunTimeTicks: 300 * 10_000_000,
	})
	service, store, connectionID, movies, _ := newProgressTestService(t, fake, Options{})
	ctx := context.Background()

	writesBefore := len(fake.callsCopy())
	if _, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{
		PositionSeconds: 10, DurationSeconds: 300, ExpectedMediaRevision: "stale-etag",
	}); !errors.Is(err, ErrMediaChanged) {
		t.Fatalf("stale media revision err = %v, want ErrMediaChanged", err)
	}
	if len(fake.callsCopy()) != writesBefore+1 {
		t.Fatal("stale media revision wrote to Jellyfin")
	}
	if _, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{
		PositionSeconds: 10, DurationSeconds: 300, ExpectedMediaRevision: "etag-1",
	}); err != nil {
		t.Fatalf("matching media revision: %v", err)
	}

	// A failed Jellyfin write is an error and does not advance the server state.
	fake.addFailure(http.MethodPost, "/Sessions/Playing/Progress", http.StatusInternalServerError)
	if _, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{PositionSeconds: 20, DurationSeconds: 300}); err == nil {
		t.Fatal("failed Progress report returned success")
	}
	if fake.item("movie-1").PositionTicks != 10*10_000_000 {
		t.Fatalf("failed write changed Jellyfin position: %+v", fake.item("movie-1"))
	}
	fake.clearFailures()

	// A failed PlayedItems write is never acknowledged as success.
	fake.addFailure(http.MethodPost, "/Users/jf-user-1/PlayedItems/", http.StatusInternalServerError)
	if _, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{PositionSeconds: 96, DurationSeconds: 100}); err == nil {
		t.Fatal("failed PlayedItems returned success")
	}
	fake.clearFailures()

	// A Jellyfin 401/403 sets needs_reauth and maps to ErrReauth (502 in web).
	fake.addFailure(http.MethodPost, "/Users/jf-user-1/PlayedItems/", http.StatusForbidden)
	yes := true
	if _, err := service.PatchProgress(ctx, "acct", movies, "movie-1", &yes, nil); !errors.Is(err, ErrReauth) {
		t.Fatalf("403 err = %v, want ErrReauth", err)
	}
	record, found := store.Get("acct", connectionID)
	if !found || !record.NeedsReauth {
		t.Fatalf("needs_reauth not persisted: %+v", record)
	}
	// Once flagged, the token is not used again.
	fake.clearFailures()
	callsBefore := len(fake.callsCopy())
	if _, err := service.GetProgress(ctx, "acct", movies, "movie-1"); !errors.Is(err, ErrReauth) {
		t.Fatalf("flagged connection err = %v, want ErrReauth", err)
	}
	if len(fake.callsCopy()) != callsBefore {
		t.Fatal("flagged connection still called Jellyfin")
	}
}

func TestJellyfinProgressSessionMapRace(t *testing.T) {
	fake := newProgressFake(t)
	const itemCount = 10
	for index := 0; index < itemCount; index++ {
		fake.addItem(progressFakeItem{
			ID: fmt.Sprintf("race-%d", index), Etag: "etag", MediaSourceID: "source",
			RunTimeTicks: 300 * 10_000_000,
		})
	}
	service, _, _, movies, _ := newProgressTestService(t, fake, Options{
		ProgressIdleTTL:       35 * time.Millisecond,
		ProgressSweepInterval: 5 * time.Millisecond,
	})
	ctx := context.Background()
	var wait sync.WaitGroup
	errs := make(chan error, itemCount*3)

	for worker := 0; worker < itemCount; worker++ {
		itemID := fmt.Sprintf("race-%d", worker)
		wait.Add(1)
		go func() {
			defer wait.Done()
			for step := 1; step <= 6; step++ {
				if _, err := service.SaveProgress(ctx, "acct", movies, itemID, ProgressInput{
					PositionSeconds: float64(step * 10), DurationSeconds: 300,
				}); err != nil {
					errs <- fmt.Errorf("%s step %d: %w", itemID, step, err)
					return
				}
				time.Sleep(time.Millisecond)
			}
		}()
	}
	fake.addItem(progressFakeItem{
		ID: "race-shared", Etag: "etag", MediaSourceID: "source",
		RunTimeTicks: 300 * 10_000_000,
	})
	// Same-item concurrent explicit seeks serialize on one session.
	for worker := 0; worker < 4; worker++ {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			for step := 1; step <= 8; step++ {
				if _, err := service.SaveProgress(ctx, "acct", movies, "race-shared", ProgressInput{
					PositionSeconds: float64((worker*7+step)%40 + 1), DurationSeconds: 300, ExplicitSeek: true,
				}); err != nil {
					errs <- fmt.Errorf("shared worker %d: %w", worker, err)
					return
				}
			}
		}(worker)
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	// Wait through an expiry sweep so the map drains while clean.
	deadline := time.Now().Add(2 * time.Second)
	for {
		service.progressMu.Lock()
		remaining := len(service.progressSessions)
		service.progressMu.Unlock()
		if remaining == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("session map did not drain: %d", remaining)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
