package jellyfinsource

import (
	"context"
	"net/http"
	"testing"
)

func resumeItemJSON(id, itemType string, positionTicks, runtimeTicks int64) map[string]any {
	return map[string]any{
		"Id":           id,
		"Name":         "Title " + id,
		"Type":         itemType,
		"RunTimeTicks": runtimeTicks,
		"UserData": map[string]any{
			"PlaybackPositionTicks": positionTicks,
			"Played":                false,
		},
	}
}

func TestJellyfinResumeFiltersDedupesCapsAndSkipsFailedViews(t *testing.T) {
	fake := newProgressFake(t)
	service, store, connectionID, movies, tv := newProgressTestService(t, fake, Options{})
	ctx := context.Background()

	// Movies view: movie-1 twice (dedupe), plus rows filtered by 0 and 95%.
	fake.setResume("view-movies", progressResumeResponse{Items: []map[string]any{
		resumeItemJSON("movie-1", "Movie", 30*10_000_000, 100*10_000_000),
		resumeItemJSON("movie-1", "Movie", 30*10_000_000, 100*10_000_000),
		resumeItemJSON("movie-zero", "Movie", 0, 100*10_000_000),
		resumeItemJSON("movie-done", "Movie", 95*10_000_000, 100*10_000_000),
		resumeItemJSON("movie-96", "Movie", 96*10_000_000, 100*10_000_000),
		resumeItemJSON("movie-2", "Movie", 40*10_000_000, 100*10_000_000),
	}})
	fake.setResume("view-tv", progressResumeResponse{Items: []map[string]any{
		func() map[string]any {
			item := resumeItemJSON("episode-1", "Episode", 20*10_000_000, 100*10_000_000)
			item["SeriesId"] = "series-1"
			return item
		}(),
	}})

	entries := service.Resume(ctx, "acct", 2)
	if len(entries) != 2 {
		t.Fatalf("resume entries = %+v, want 2", entries)
	}
	if entries[0].Library.ID != movies || entries[0].Item.ID != "movie-1" || entries[0].Item.Progress == nil ||
		entries[0].Item.Progress.Position != 30 || entries[0].Item.Progress.Duration != 100 {
		t.Fatalf("first resume entry = %+v", entries[0])
	}
	if entries[1].Library.ID != movies || entries[1].Item.ID != "movie-2" {
		t.Fatalf("second resume entry = %+v (duplicate not skipped or order wrong)", entries[1])
	}
	// Limit was 2, so the tv view must not be requested.
	var resumeCalls []progressCall
	for _, call := range fake.callsCopy() {
		if call.Path == "/Users/jf-user-1/Items/Resume" {
			resumeCalls = append(resumeCalls, call)
		}
	}
	if len(resumeCalls) != 1 {
		t.Fatalf("resume calls = %+v", resumeCalls)
	}
	if resumeCalls[0].Query.Get("ParentId") != "view-movies" || resumeCalls[0].Query.Get("MediaTypes") != "Video" ||
		resumeCalls[0].Query.Get("Limit") != "2" {
		t.Fatalf("resume query = %v", resumeCalls[0].Query)
	}

	// With limit 3, tv is asked for the remaining 1 and an Episode maps its series id.
	entries = service.Resume(ctx, "acct", 3)
	if len(entries) != 3 {
		t.Fatalf("resume entries limit 3 = %+v", entries)
	}
	episode := entries[2]
	if episode.Library.ID != tv || episode.Item.ID != "episode-1" || episode.Item.Show != "series-1" ||
		episode.Item.Progress == nil || episode.Item.Progress.Finished {
		t.Fatalf("episode resume entry = %+v", episode)
	}
	resumeCalls = nil
	for _, call := range fake.callsCopy() {
		if call.Path == "/Users/jf-user-1/Items/Resume" {
			resumeCalls = append(resumeCalls, call)
		}
	}
	if len(resumeCalls) < 2 {
		t.Fatalf("resume calls = %+v", resumeCalls)
	}
	last := resumeCalls[len(resumeCalls)-1]
	if last.Query.Get("ParentId") != "view-tv" || last.Query.Get("Limit") != "1" {
		t.Fatalf("tv resume query = %v", last.Query)
	}

	// A failed view is skipped without error.
	fake.setResume("view-movies", progressResumeResponse{Status: http.StatusInternalServerError})
	entries = service.Resume(ctx, "acct", 5)
	if len(entries) != 1 || entries[0].Library.ID != tv || entries[0].Item.ID != "episode-1" {
		t.Fatalf("resume after failed movies view = %+v", entries)
	}
	if record, ok := store.Get("acct", connectionID); !ok || record.NeedsReauth {
		t.Fatalf("failed view marked reauth unexpectedly: %+v", record)
	}

	// A 401 view marks the connection needing re-auth and is skipped; the next
	// call must not use its token.
	fake.setResume("view-movies", progressResumeResponse{Status: http.StatusUnauthorized})
	entries = service.Resume(ctx, "acct", 5)
	if len(entries) != 0 {
		t.Fatalf("resume after 401 = %+v", entries)
	}
	record, ok := store.Get("acct", connectionID)
	if !ok || !record.NeedsReauth {
		t.Fatalf("401 resume did not set needs_reauth: %+v", record)
	}
	callsBefore := len(fake.callsCopy())
	if entries = service.Resume(ctx, "acct", 5); len(entries) != 0 || len(fake.callsCopy()) != callsBefore {
		t.Fatalf("flagged connection resumed entries=%+v extra calls=%d", entries, len(fake.callsCopy())-callsBefore)
	}
}
