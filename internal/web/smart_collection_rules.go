package web

import (
	"strings"
	"time"

	"opdshelf/internal/catalog"
	"opdshelf/internal/reading"
)

// Reading states a smart collection can ask for. They are the person's own: someone else's progress never counts.
const (
	statusUnread   = "unread"
	statusReading  = "reading"
	statusFinished = "finished"
)

const maximumAddedDays = 3650

// normalized trims the text fields and drops values that mean nothing, so the same rule is always stored the same way.
func (r collectionRule) normalized() collectionRule {
	r.Query, r.Author, r.Series = strings.TrimSpace(r.Query), strings.TrimSpace(r.Author), strings.TrimSpace(r.Series)
	r.Format, r.Tag = strings.ToLower(strings.TrimSpace(r.Format)), strings.TrimSpace(r.Tag)
	r.Status = strings.ToLower(strings.TrimSpace(r.Status))
	if r.AddedDays < 0 {
		r.AddedDays = 0
	}
	return r
}

// valid says whether a rule can be saved: something to filter on, nothing absurd, and a known reading state.
func (r collectionRule) valid() bool {
	for _, text := range []string{r.Query, r.Author, r.Series, r.Format, r.Tag} {
		if len(text) > 200 {
			return false
		}
	}
	switch r.Status {
	case "", statusUnread, statusReading, statusFinished:
	default:
		return false
	}
	return !r.empty() && r.AddedDays <= maximumAddedDays
}

// needsReading is true when matching depends on the person's reading places, so they only get looked up then.
func (r collectionRule) needsReading() bool { return r.Status != "" }

// matchesDetails applies the parts of a rule the catalogue search cannot: reading state, format, tag and age.
func (r collectionRule) matchesDetails(book catalog.Book, position reading.Position, hasPosition bool, now time.Time) bool {
	if r.Format != "" && !strings.EqualFold(book.Format, r.Format) {
		return false
	}
	if r.Tag != "" {
		found := false
		for _, tag := range book.Tags {
			if strings.EqualFold(tag, r.Tag) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if r.AddedDays > 0 && book.Modified.Before(now.AddDate(0, 0, -r.AddedDays)) {
		return false
	}
	switch r.Status {
	case statusUnread:
		return !hasPosition || (!position.Finished && position.Fraction <= 0)
	case statusReading:
		return hasPosition && !position.Finished && position.Fraction > 0
	case statusFinished:
		return hasPosition && position.Finished
	}
	return true
}
