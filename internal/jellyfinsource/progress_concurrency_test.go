package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mochil/internal/video"
)

type raceProgressItem struct {
	ID            string
	RunTimeTicks  int64
	PositionTicks int64
	Played        bool
}

// raceProgressFake is a small controllable Jellyfin stand-in whose session
// report handler can hold a request open without blocking other items.
type raceProgressFake struct {
	mu     sync.Mutex
	server *httptest.Server
	userID string
	token  string
	items  map[string]*raceProgressItem

	beforeSession func(itemID, action string, ticks int64)
	afterSession  func(itemID, action string, ticks int64)
	afterItemGet  func(itemID string)
}

func newRaceProgressFake(t *testing.T) *raceProgressFake {
	t.Helper()
	fake := &raceProgressFake{
		userID: "jf-user-1",
		token:  "race-token",
		items:  map[string]*raceProgressItem{},
	}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *raceProgressFake) addItem(item raceProgressItem) {
	f.mu.Lock()
	defer f.mu.Unlock()
	copied := item
	f.items[item.ID] = &copied
}

func (f *raceProgressFake) item(id string) raceProgressItem {
	f.mu.Lock()
	defer f.mu.Unlock()
	if found := f.items[id]; found != nil {
		return *found
	}
	return raceProgressItem{}
}

func (f *raceProgressFake) serve(w http.ResponseWriter, r *http.Request) {
	if headerValue(r.Header.Get("X-Emby-Authorization"), "Token") != f.token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/Users/"+f.userID+"/Items/"):
		itemID := strings.TrimPrefix(r.URL.Path, "/Users/"+f.userID+"/Items/")
		if strings.Contains(itemID, "/") {
			http.NotFound(w, r)
			return
		}
		f.mu.Lock()
		found := f.items[itemID]
		var snapshot raceProgressItem
		if found != nil {
			snapshot = *found
		}
		f.mu.Unlock()
		if found == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Id":           snapshot.ID,
			"Name":         snapshot.ID,
			"Etag":         "etag-" + snapshot.ID,
			"RunTimeTicks": snapshot.RunTimeTicks,
			"MediaSources": []any{map[string]any{"Id": "source-" + snapshot.ID, "Container": "mp4", "MediaStreams": []any{}}},
			"UserData": map[string]any{
				"PlaybackPositionTicks": snapshot.PositionTicks,
				"Played":                snapshot.Played,
			},
		})
		if hook := f.afterItemGet; hook != nil {
			hook(itemID)
		}
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/Sessions/Playing"):
		var body struct {
			ItemID        string `json:"ItemId"`
			PositionTicks int64  `json:"PositionTicks"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		action := "Playing"
		switch r.URL.Path {
		case "/Sessions/Playing/Progress":
			action = "Progress"
		case "/Sessions/Playing/Stopped":
			action = "Stopped"
		}
		if hook := f.beforeSession; hook != nil {
			hook(body.ItemID, action, body.PositionTicks)
		}
		f.mu.Lock()
		if found := f.items[body.ItemID]; found != nil {
			found.PositionTicks = body.PositionTicks
		}
		f.mu.Unlock()
		if hook := f.afterSession; hook != nil {
			hook(body.ItemID, action, body.PositionTicks)
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

func newRaceProgressService(t *testing.T, fake *raceProgressFake) (*Service, string, string) {
	t.Helper()
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	store, err := Open(filepath.Join(t.TempDir(), "jellyfin-connections.json"))
	if err != nil {
		t.Fatal(err)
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
		Views:            []View{{ID: "view-movies", Name: "Movies", CollectionType: "movies", Count: 1}},
		ViewsUpdatedAt:   time.Now().UTC(),
	}
	if _, err := store.Upsert("acct", connection, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	service := NewService(store)
	t.Cleanup(service.Close)
	return service, connection.ID, LibraryID(connection.ID, "view-movies")
}

func TestJellyfinProgressConcurrentCheckpointsSerializePerItem(t *testing.T) {
	fake := newRaceProgressFake(t)
	const (
		itemID   = "movie-1"
		duration = 200 * 10_000_000
	)
	fake.addItem(raceProgressItem{ID: itemID, RunTimeTicks: duration})

	playing100Started := make(chan struct{})
	release100 := make(chan struct{})
	applied100 := make(chan struct{})
	secondGet := make(chan struct{})
	var oncePlaying100, onceApplied100, onceSecondGet sync.Once
	gets := 0
	fake.afterItemGet = func(string) {
		fake.mu.Lock()
		gets++
		count := gets
		fake.mu.Unlock()
		if count == 2 {
			onceSecondGet.Do(func() { close(secondGet) })
		}
	}
	fake.beforeSession = func(id, action string, ticks int64) {
		if id != itemID {
			return
		}
		if action == "Playing" && ticks == 100*10_000_000 {
			oncePlaying100.Do(func() { close(playing100Started) })
			<-release100
		}
		if action == "Progress" && ticks == 50*10_000_000 {
			// An unserialised late checkpoint must wait until the newer
			// 100s write has actually landed before overwriting it.
			<-applied100
		}
	}
	fake.afterSession = func(id, action string, ticks int64) {
		if id == itemID && action == "Playing" && ticks == 100*10_000_000 {
			onceApplied100.Do(func() { close(applied100) })
		}
	}

	service, _, movies := newRaceProgressService(t, fake)
	ctx := context.Background()

	newer := make(chan error, 1)
	go func() {
		_, err := service.SaveProgress(ctx, "acct", movies, itemID, ProgressInput{PositionSeconds: 100, DurationSeconds: 200})
		newer <- err
	}()
	select {
	case <-playing100Started:
	case <-time.After(2 * time.Second):
		t.Fatal("100s checkpoint did not reach its session report")
	}

	older := make(chan error, 1)
	go func() {
		_, err := service.SaveProgress(ctx, "acct", movies, itemID, ProgressInput{PositionSeconds: 50, DurationSeconds: 200})
		older <- err
	}()

	// Without per-item serialisation the older request reads the old position
	// and reaches its write while the newer one is still in flight. With the
	// lock it stays queued at the read, so only give it a bounded window.
	select {
	case <-secondGet:
	case <-time.After(150 * time.Millisecond):
	}
	close(release100)

	if err := <-newer; err != nil {
		t.Fatalf("100s checkpoint: %v", err)
	}
	olderErr := <-older
	if !errors.Is(olderErr, video.ErrProgressConflict) {
		t.Fatalf("late 50s checkpoint err = %v, want ErrProgressConflict", olderErr)
	}
	if got := fake.item(itemID); got.PositionTicks != 100*10_000_000 {
		t.Fatalf("final position = %d ticks, want 100s", got.PositionTicks)
	}
}

func TestJellyfinProgressDifferentItemsDoNotBlockEachOther(t *testing.T) {
	fake := newRaceProgressFake(t)
	fake.addItem(raceProgressItem{ID: "item-a", RunTimeTicks: 300 * 10_000_000})
	fake.addItem(raceProgressItem{ID: "item-b", RunTimeTicks: 300 * 10_000_000})
	blockedA := make(chan struct{})
	releaseA := make(chan struct{})
	var onceBlocked sync.Once
	fake.beforeSession = func(id, action string, ticks int64) {
		if id == "item-a" && action == "Playing" && ticks == 10*10_000_000 {
			onceBlocked.Do(func() { close(blockedA) })
			<-releaseA
		}
	}
	service, _, movies := newRaceProgressService(t, fake)
	ctx := context.Background()

	first := make(chan error, 1)
	go func() {
		_, err := service.SaveProgress(ctx, "acct", movies, "item-a", ProgressInput{PositionSeconds: 10, DurationSeconds: 300})
		first <- err
	}()
	select {
	case <-blockedA:
	case <-time.After(2 * time.Second):
		t.Fatal("item-a did not reach its session report")
	}

	otherCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if _, err := service.SaveProgress(otherCtx, "acct", movies, "item-b", ProgressInput{PositionSeconds: 10, DurationSeconds: 300}); err != nil {
		close(releaseA)
		t.Fatalf("item-b was blocked or failed while item-a was in flight: %v", err)
	}
	if got := fake.item("item-b"); got.PositionTicks != 10*10_000_000 {
		close(releaseA)
		t.Fatalf("item-b position = %d ticks, want 10s", got.PositionTicks)
	}
	close(releaseA)
	if err := <-first; err != nil {
		t.Fatalf("item-a save: %v", err)
	}
}

func TestJellyfinProgressItemLockRespectsCancellation(t *testing.T) {
	fake := newRaceProgressFake(t)
	fake.addItem(raceProgressItem{ID: "item-a", RunTimeTicks: 300 * 10_000_000})
	blocked := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	fake.beforeSession = func(id, action string, ticks int64) {
		if id == "item-a" && action == "Playing" {
			once.Do(func() { close(blocked) })
			<-release
		}
	}
	service, _, movies := newRaceProgressService(t, fake)
	ctx := context.Background()

	first := make(chan error, 1)
	go func() {
		_, err := service.SaveProgress(ctx, "acct", movies, "item-a", ProgressInput{PositionSeconds: 10, DurationSeconds: 300})
		first <- err
	}()
	select {
	case <-blocked:
	case <-time.After(2 * time.Second):
		t.Fatal("first save did not reach its session report")
	}

	waitCtx, cancel := context.WithTimeout(ctx, 80*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := service.SaveProgress(waitCtx, "acct", movies, "item-a", ProgressInput{PositionSeconds: 20, DurationSeconds: 300})
	elapsed := time.Since(started)
	if !errors.Is(err, context.DeadlineExceeded) {
		close(release)
		t.Fatalf("waiting save err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed > time.Second {
		close(release)
		t.Fatalf("cancelled wait took %s; lock ignored context cancellation", elapsed)
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatalf("first save: %v", err)
	}
}

func TestJellyfinProgressExplicitRewindOfPlayedItemClearsPlayed(t *testing.T) {
	fake := newProgressFake(t)
	fake.addItem(progressFakeItem{
		ID: "movie-1", Etag: "etag-1", MediaSourceID: "source-1",
		RunTimeTicks: 100 * 10_000_000, PositionTicks: 96 * 10_000_000, Played: true,
	})
	service, _, _, movies, _ := newProgressTestService(t, fake, Options{})
	ctx := context.Background()

	progress, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{
		PositionSeconds: 20, DurationSeconds: 100, ExplicitSeek: true,
	})
	if err != nil {
		t.Fatalf("explicit rewind: %v", err)
	}
	if progress.Finished || progress.PositionSeconds != 20 {
		t.Fatalf("rewind progress = %+v, want unfinished at 20s", progress)
	}
	if fake.countMethodPath(http.MethodDelete, "/Users/jf-user-1/PlayedItems/movie-1") != 1 {
		t.Fatalf("rewind did not send PlayedItems delete: calls=%+v", fake.callsCopy())
	}
	if got := fake.item("movie-1"); got.Played || got.PositionTicks != 20*10_000_000 {
		t.Fatalf("Jellyfin item after rewind = %+v, want unplayed at 20s", got)
	}

	next, err := service.SaveProgress(ctx, "acct", movies, "movie-1", ProgressInput{
		PositionSeconds: 25, DurationSeconds: 100,
	})
	if err != nil {
		t.Fatalf("next normal checkpoint after rewind: %v", err)
	}
	if next.Finished || next.PositionSeconds != 25 {
		t.Fatalf("next checkpoint progress = %+v, want unfinished at 25s", next)
	}
}
