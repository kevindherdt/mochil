package web

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"time"

	"opdshelf/internal/enrichment"
)

const (
	hardcoverProgressEvery = 15 * time.Minute // how often one book's page count may be sent
	hardcoverProgressStep  = 0.02             // and how far the reader must have moved since the last one
)

type progressSent struct {
	at       time.Time
	fraction float64
}

// progressDue says whether a book's progress is worth sending now: the first time, or after enough time and enough
// reading. Hardcover allows about sixty requests a minute, and a page turn must never cost one.
func progressDue(previous progressSent, seen bool, fraction float64, now time.Time) bool {
	if !seen {
		return true
	}
	return now.Sub(previous.at) >= hardcoverProgressEvery && math.Abs(fraction-previous.fraction) >= hardcoverProgressStep
}

// sendProgressToHardcover updates the page count of a book whose Hardcover match is already known (linked by hand,
// or found when the shelf sync added it). It never searches and never adds a book to the shelf.
func (m *multiServer) sendProgressToHardcover(job hardcoverJob) (bool, error) {
	if !m.hardcoverAccount(job.account) || m.hardcoverIgnored.has(job.library, job.book) {
		return false, nil
	}
	id, ok := m.hardcoverLink(job.library, job.book)
	if !ok {
		match, found := m.hardcoverMatches.get(job.library, job.book)
		if !found || match.HardcoverID == "" {
			return false, nil
		}
		id = match.HardcoverID
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := m.hardcover.SetProgress(ctx, id, job.progress, time.Now().Format("2006-01-02"))
	switch {
	case err == nil:
		slog.Info("Hardcover progress", "book", job.book, "fraction", job.progress, "result", string(result))
	case errors.Is(err, enrichment.ErrNotOnShelf), errors.Is(err, enrichment.ErrNoPageCount):
		slog.Info("Hardcover progress skipped", "book", job.book, "reason", err.Error())
		return true, nil
	default:
		slog.Warn("Hardcover progress failed", "book", job.book, "error", err)
	}
	return true, err
}
