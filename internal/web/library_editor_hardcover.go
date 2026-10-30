package web

import (
	"strings"
	"time"

	"opdshelf/internal/catalog"
)

// hardcoverFacts is what the Hardcover sync knows about the books, read once for a whole editor list.
type hardcoverFacts struct {
	on      bool
	matches map[string]hardcoverMatch
	skipped map[string]bool
	ignored map[string]ignoredBook
}

func (m *multiServer) hardcoverFacts() hardcoverFacts {
	facts := hardcoverFacts{on: m.moduleOn("hardcover"), matches: map[string]hardcoverMatch{}, skipped: map[string]bool{}, ignored: map[string]ignoredBook{}}
	if !facts.on {
		return facts
	}
	for _, match := range m.hardcoverMatches.list() {
		facts.matches[linkKey(match.Library, match.Book)] = match
	}
	for _, book := range m.hardcoverSkipped.list() {
		facts.skipped[linkKey(book.Library, book.Book)] = true
	}
	for _, book := range m.hardcoverIgnored.list() {
		facts.ignored[linkKey(book.Library, book.Book)] = book
	}
	return facts
}

// state says how a book stands with the Hardcover sync, and why in words:
// "ignored" (left out of the sync), "doubt" (synced, but the match deserves a look), "synced", "nomatch" (no Hardcover
// book found for it), "linked" (tied to a Hardcover book but not synced yet), or "" (nothing yet).
func (f hardcoverFacts) state(m *multiServer, lib Library, book catalog.Book) (string, string) {
	if !f.on {
		return "", ""
	}
	key := linkKey(lib.ID, book.ID)
	if ignored, ok := f.ignored[key]; ok {
		return "ignored", "Left out of the Hardcover sync: " + ignored.Reason + "."
	}
	if match, ok := f.matches[key]; ok {
		how := "Matched by its title and author"
		if match.How == "linked" {
			how = "Linked by hand"
		}
		note := how + " to " + match.HardcoverTitle
		if len(match.HardcoverAuthors) > 0 {
			note += " by " + strings.Join(match.HardcoverAuthors, ", ")
		}
		note += " on Hardcover; last sync " + time.Unix(match.At, 0).Format("2 Jan 2006") + "."
		if match.Doubt != "" {
			return "doubt", note + " " + match.Doubt
		}
		return "synced", note
	}
	if f.skipped[key] {
		return "nomatch", "Hardcover has no book for this title and author, so its reading is not sent."
	}
	if _, linked := m.hardcoverLink(lib.ID, book.ID); linked {
		return "linked", "Tied to a Hardcover book; nothing has been sent yet."
	}
	return "", ""
}
