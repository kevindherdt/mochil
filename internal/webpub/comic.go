package webpub

import (
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
)

// MaximumComicPages is the page cap the streamed comic reader enforces; a
// manifest is refused beyond it so the reader never advertises pages the
// server will not serve.
const MaximumComicPages = 20000

const (
	comicPagePrefix  = "pages/"
	comicImagePrefix = "images/"
	// ConformsToDivina is the Readium Web Publication profile for comics.
	ConformsToDivina = "https://readium.org/webpub-manifest/profiles/divina"
)

// BuildComic builds a fixed-layout Readium Web Publication Manifest for a CBZ
// archive. Each page is a generated XHTML wrapper around the archive image at
// the same index the catalog's page streamer serves, so the page order cache
// stays the single source of truth for reading order.
func BuildComic(title, readingProgression string, pageCount int) (*Manifest, error) {
	if pageCount < 1 || pageCount > MaximumComicPages {
		return nil, errors.New("webpub: comic has an invalid page count")
	}
	if readingProgression != "rtl" && readingProgression != "ltr" {
		readingProgression = "ltr"
	}
	manifest := &Manifest{
		Context: []string{"https://readium.org/webpub-manifest/context.jsonld"},
		Metadata: Metadata{
			Title:           title,
			ReadingProgress: readingProgression,
			Presentation:    map[string]any{"layout": "fixed"},
			ConformsTo:      ConformsToDivina,
		},
		Links: []Link{
			{Href: "manifest.json", Type: "application/webpub+json", Rel: []string{"self"}},
			{Href: "positions.json", Type: "application/vnd.readium.position-list+json", Rel: []string{"http://readium.org/positions"}},
		},
		ReadingOrder: make([]Link, 0, pageCount),
		Resources:    []Link{},
		sizes:        make(map[string]int64, pageCount),
	}
	for index := 0; index < pageCount; index++ {
		href := fmt.Sprintf("%s%d.xhtml", comicPagePrefix, index+1)
		manifest.sizes[href] = bytesPerPosition // one position per page
		manifest.ReadingOrder = append(manifest.ReadingOrder, Link{Href: href, Type: "application/xhtml+xml"})
	}
	return manifest, nil
}

// ComicPageIndex returns the one-based page number of a generated readingOrder
// href, or false when href is not one.
func ComicPageIndex(href string) (int, bool) {
	rest, ok := strings.CutPrefix(href, comicPagePrefix)
	if !ok {
		return 0, false
	}
	rest, ok = strings.CutSuffix(rest, ".xhtml")
	if !ok {
		return 0, false
	}
	number, ok := pageNumber(rest)
	return number, ok
}

// ComicImageIndex returns the one-based page number of a generated image href,
// or false when href is not one.
func ComicImageIndex(href string) (int, bool) {
	rest, ok := strings.CutPrefix(href, comicImagePrefix)
	if !ok {
		return 0, false
	}
	number, ok := pageNumber(rest)
	return number, ok
}

func pageNumber(text string) (int, bool) {
	if text == "" || text[0] == '0' {
		return 0, false
	}
	for index := 0; index < len(text); index++ {
		if text[index] < '0' || text[index] > '9' {
			return 0, false
		}
	}
	number, err := strconv.Atoi(text)
	if err != nil || number < 1 || number > MaximumComicPages {
		return 0, false
	}
	return number, true
}

// ComicPageDocument renders the inert XHTML document wrapping one comic page
// image. The image URL is relative so it resolves under the same /api/readium
// base as the page itself.
func ComicPageDocument(page int) (string, bool) {
	if page < 1 || page > MaximumComicPages {
		return "", false
	}
	source := fmt.Sprintf("../%s%d", comicImagePrefix, page)
	return `<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Page</title>
<style>html,body{margin:0;padding:0;width:100%;height:100%;background:#000}body{display:flex;align-items:center;justify-content:center}img{display:block;max-width:100%;max-height:100%;object-fit:contain}</style>
</head><body><img src="` + html.EscapeString(source) + `" alt=""/></body></html>`, true
}
