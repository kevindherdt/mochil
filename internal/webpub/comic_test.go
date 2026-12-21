package webpub

import (
	"strings"
	"testing"
)

func TestBuildComicCreatesFixedLayoutPagesAndPositions(t *testing.T) {
	manifest, err := BuildComic("Manga", "rtl", 2)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Metadata.Title != "Manga" || manifest.Metadata.ReadingProgress != "rtl" || manifest.Metadata.ConformsTo != ConformsToDivina {
		t.Fatalf("metadata: %+v", manifest.Metadata)
	}
	presentation, ok := manifest.Metadata.Presentation.(map[string]any)
	if !ok || presentation["layout"] != "fixed" {
		t.Fatalf("presentation: %+v", manifest.Metadata.Presentation)
	}
	if len(manifest.ReadingOrder) != 2 || manifest.ReadingOrder[0].Href != "pages/1.xhtml" || manifest.ReadingOrder[1].Type != "application/xhtml+xml" {
		t.Fatalf("reading order: %+v", manifest.ReadingOrder)
	}
	if len(manifest.Links) != 2 {
		t.Fatalf("links: %+v", manifest.Links)
	}
	positions, err := manifest.Positions()
	if err != nil || positions.Total != 2 || len(positions.Positions) != 2 {
		t.Fatalf("positions: %+v %v", positions, err)
	}
	if page, ok := ComicPageIndex("pages/2.xhtml"); !ok || page != 2 {
		t.Fatalf("page index: %d %v", page, ok)
	}
	if image, ok := ComicImageIndex("images/2"); !ok || image != 2 {
		t.Fatalf("image index: %d %v", image, ok)
	}
	if _, ok := ComicPageIndex("pages/0.xhtml"); ok {
		t.Fatal("page zero must not resolve")
	}
	if _, ok := ComicImageIndex("images/../secret"); ok {
		t.Fatal("traversal must not resolve")
	}
	document, ok := ComicPageDocument(1)
	if !ok || !strings.Contains(document, `<img src="../images/1"`) {
		t.Fatalf("page document: %q", document)
	}
	if _, err := BuildComic("Too many", "ltr", MaximumComicPages+1); err == nil {
		t.Fatal("a comic beyond the page cap must be rejected")
	}
	if _, err := BuildComic("Empty", "ltr", 0); err == nil {
		t.Fatal("a comic without pages must be rejected")
	}
}
