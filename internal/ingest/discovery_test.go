package ingest

import (
	"archive/zip"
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

func TestDiscoveryReadsTheBooksOwnMetadataWhenItsNameSaysNothing(t *testing.T) {
	executor, incoming, _, _ := newTestExecutor(t, 1<<20)
	file := filepath.Join(incoming, "misc", "download (7).epub")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	out, _ := os.Create(file)
	zw := zip.NewWriter(out)
	w, _ := zw.Create("META-INF/container.xml")
	w.Write([]byte(`<container><rootfiles><rootfile full-path="content.opf"/></rootfiles></container>`))
	w, _ = zw.Create("content.opf")
	w.Write([]byte(calibreOPF))
	zw.Close()
	out.Close()
	// a broken book next to it keeps the guess from its name
	if err := os.WriteFile(filepath.Join(incoming, "misc", "broken.epub"), []byte("not a zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	page, err := executor.Discover(context.Background(), Publication, "", 10)
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("%#v %v", page, err)
	}
	for _, item := range page.Items {
		switch item.SourcePath {
		case "misc/download (7).epub":
			if item.Proposal.Series != "Mushoku Tensei" || item.Proposal.Authors[0] != "Rifujin na Magonote" {
				t.Fatalf("embedded metadata was not used: %+v", item.Proposal)
			}
		case "misc/broken.epub":
			if item.Proposal.Title != "broken" {
				t.Fatalf("broken book lost its guess: %+v", item.Proposal)
			}
		}
	}
}

func TestDiscoveryFollowsTheChosenNamingPreset(t *testing.T) {
	executor, incoming, _, _ := newTestExecutor(t, 1<<20)
	path := filepath.Join(incoming, "Rifujin", "Mushoku Tensei", "Mushoku Tensei - Vol 3 - Title.epub")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("book"), 0o600); err != nil {
		t.Fatal(err)
	}
	kavita, err := executor.DiscoverNamed(context.Background(), Publication, "", 10, NamingKavita)
	if err != nil || len(kavita.Items) != 1 || kavita.Items[0].SuggestedTarget != "Mushoku Tensei/Mushoku Tensei - Vol 03.epub" {
		t.Fatalf("%#v %v", kavita, err)
	}
	plain, _ := executor.Discover(context.Background(), Publication, "", 10)
	if plain.Items[0].SuggestedTarget != "Rifujin/Mushoku Tensei/Mushoku Tensei - Vol 3 - Title.epub" {
		t.Fatalf("the default layout changed: %q", plain.Items[0].SuggestedTarget)
	}
	if _, err := executor.DiscoverNamed(context.Background(), Publication, "", 10, "../etc"); err == nil {
		t.Fatal("an unknown preset was accepted")
	}
}
