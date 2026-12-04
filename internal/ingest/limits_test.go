package ingest

import (
	"strings"
	"testing"
)

// The filesystem limits one path component to 255 bytes; the journal only capped the whole path at 2048.
// A long dc:title (the EPUB reader allows 4 MiB) therefore produced a target that preview and plan both
// accepted, and the commit failed with ENAMETOOLONG after every file in the batch had been copied into
// staging — so the rollback cost the entire copy for a name.
func TestATargetComponentOverTheFilesystemLimitIsRejected(t *testing.T) {
	long := strings.Repeat("a", 300)
	if safeJournalPath("Author/" + long + ".epub") {
		t.Fatal("a 300-byte component was accepted; the commit would fail with ENAMETOOLONG")
	}
	if !safeJournalPath("Author/" + strings.Repeat("a", 200) + ".epub") {
		t.Fatal("a normal target was rejected")
	}
}

// The naming rules truncate rather than reject, so an absurd title still gets a usable name instead of an
// import row that can never be planned.
func TestPathPartTruncatesToTheFilesystemLimit(t *testing.T) {
	got := pathPart(strings.Repeat("é", 400)) // two bytes per rune: 800 bytes before truncation
	if len(got) > maximumPathComponentBytes {
		t.Fatalf("%d bytes, want at most %d", len(got), maximumPathComponentBytes)
	}
	if !utf8Valid(got) {
		t.Fatal("the truncation split a multi-byte rune")
	}
	if strings.HasSuffix(got, " ") || strings.HasSuffix(got, ".") {
		t.Fatalf("truncation left a trailing separator: %q", got)
	}
}

func utf8Valid(value string) bool {
	for _, r := range value {
		if r == '\uFFFD' {
			return false
		}
	}
	return true
}

// A music file with no inferred title and no track number used to get a target that was just the album
// folder — a directory path. Plan accepted it and execute wrote a nameless file there, which the
// catalogue never indexes, while the source was marked imported. An empty target puts the row back in
// front of a person, exactly as the publication branch already did.
func TestAMusicFileWithNoTitleGetsNoTarget(t *testing.T) {
	proposal := InferPath(Music, "Artist/Album/___.mp3")
	if proposal.Title != "" {
		t.Skipf("this fixture now infers a title (%q); the case is unreachable", proposal.Title)
	}
	if got := suggestedTarget("Artist/Album/___.mp3", proposal); got != "" {
		t.Fatalf("target = %q, want empty: a folder path is not a file name", got)
	}
	// A track number is enough: "01 - .mp3" is a name the catalogue can index.
	proposal.Track = 1
	if got := suggestedTarget("Artist/Album/___.mp3", proposal); got == "" {
		t.Fatal("a numbered track should still get a target")
	}
}
