package ingest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoveryIsBoundedStableAndProposesStructuredTargets(t *testing.T) {
	executor, incoming, _, _ := newTestExecutor(t, 1<<20)
	files := map[string]string{
		"Brandon Sanderson/Mistborn/Mistborn - Vol 01 - The Final Empire.epub": "book",
		"Daft Punk/Discovery/03 - Digital Love.flac":                           "music",
		"The Expanse/Season 02/The.Expanse.S02E03.Static.mkv":                  "video",
		"ignore.txt": "ignored",
	}
	for relative, body := range files {
		path := filepath.Join(incoming, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	first, err := executor.Discover(context.Background(), "", "", 2)
	if err != nil || len(first.Items) != 2 || first.NextCursor == "" {
		t.Fatalf("first page = %#v, %v", first, err)
	}
	second, err := executor.Discover(context.Background(), "", first.NextCursor, 2)
	if err != nil || len(second.Items) != 1 || second.NextCursor != "" {
		t.Fatalf("second page = %#v, %v", second, err)
	}
	all := append(first.Items, second.Items...)
	want := map[string]string{
		"publication": "Brandon Sanderson/Mistborn/Mistborn - Vol 1 - The Final Empire.epub",
		"music":       "Daft Punk/Discovery/03 - Digital Love.flac",
		"video":       "The Expanse/Season 02/The Expanse - S02E03 - Static.mkv",
	}
	for _, item := range all {
		if item.SuggestedTarget != want[string(item.Kind)] || len(item.Proposal.Evidence) == 0 {
			t.Fatalf("unexpected discovery item: %#v", item)
		}
	}
}

func TestDiscoveryFiltersKindAndNeverFollowsSymlinks(t *testing.T) {
	executor, incoming, _, _ := newTestExecutor(t, 1<<20)
	outside := filepath.Join(t.TempDir(), "outside.epub")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(incoming, "linked.epub")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(incoming, "song.mp3"), []byte("song"), 0o600); err != nil {
		t.Fatal(err)
	}
	page, err := executor.Discover(context.Background(), Music, "", 10)
	if err != nil || len(page.Items) != 1 || page.Items[0].SourcePath != "song.mp3" {
		t.Fatalf("filtered discovery = %#v, %v", page, err)
	}
	if _, err = executor.Discover(context.Background(), Kind("archive"), "", 10); err == nil {
		t.Fatal("expected unsupported kind error")
	}
	if _, err = executor.Discover(context.Background(), "", "../escape", 10); err == nil {
		t.Fatal("expected unsafe cursor error")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = executor.Discover(cancelled, "", "", 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled discovery = %v", err)
	}
}
