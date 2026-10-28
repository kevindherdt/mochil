package enrichment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// Hardcover's reading statuses. Only these two are ever sent: want-to-read, paused and the rest stay the reader's own.
const (
	HardcoverReading = 2
	HardcoverRead    = 3
)

// ErrHardcoverNoMatch means Hardcover has no book that is clearly this one. Nothing is written in that case:
// marking the wrong book as read is worse than skipping one.
var ErrHardcoverNoMatch = errors.New("Hardcover has no matching book")

// SetStatus marks a book as currently reading or read on the connected Hardcover account.
// It never moves a finished book back to reading, and does nothing when the status is already right.
func (h *Hardcover) SetStatus(ctx context.Context, title string, authors []string, status int) error {
	if status != HardcoverReading && status != HardcoverRead {
		return fmt.Errorf("unsupported Hardcover status %d", status)
	}
	author := ""
	if len(authors) > 0 {
		author = authors[0]
	}
	suggestions, err := h.Search(ctx, Query{Title: title, Author: author})
	if err != nil {
		return err
	}
	bookID := ""
	for _, suggestion := range suggestions {
		if sameTitle(suggestion.Title, title) && sharesAuthor(suggestion.Authors, authors) {
			bookID = suggestion.ProviderID
			break
		}
	}
	if bookID == "" {
		return ErrHardcoverNoMatch
	}
	var me struct {
		Me []struct {
			ID int64 `json:"id"`
		} `json:"me"`
	}
	if err := h.graphql(ctx, `query CurrentUser { me(limit: 1) { id } }`, nil, &me); err != nil {
		return err
	}
	if len(me.Me) != 1 || me.Me[0].ID <= 0 {
		return ErrProviderRejected
	}
	var existing struct {
		UserBooks []struct {
			ID       int64 `json:"id"`
			StatusID int   `json:"status_id"`
		} `json:"user_books"`
	}
	if err := h.graphql(ctx, `query ExistingShelfEntry($book: Int!, $user: Int!) { user_books(where: {book_id: {_eq: $book}, user_id: {_eq: $user}}, limit: 1) { id status_id } }`, map[string]any{"book": atoi(bookID), "user": me.Me[0].ID}, &existing); err != nil {
		return err
	}
	var result struct {
		Insert *struct {
			Error string `json:"error"`
		} `json:"insert_user_book"`
		Update *struct {
			Error string `json:"error"`
		} `json:"update_user_book"`
	}
	if len(existing.UserBooks) == 0 {
		if err := h.graphql(ctx, `mutation AddToShelf($book: Int!, $status: Int!) { insert_user_book(object: {book_id: $book, status_id: $status}) { error } }`, map[string]any{"book": atoi(bookID), "status": status}, &result); err != nil {
			return err
		}
		return mutationError(result.Insert)
	}
	current := existing.UserBooks[0]
	if current.StatusID == status || (status == HardcoverReading && current.StatusID == HardcoverRead) {
		return nil
	}
	if err := h.graphql(ctx, `mutation ChangeShelfEntry($id: Int!, $status: Int!) { update_user_book(id: $id, object: {status_id: $status}) { error } }`, map[string]any{"id": current.ID, "status": status}, &result); err != nil {
		return err
	}
	return mutationError(result.Update)
}

func mutationError(result *struct {
	Error string `json:"error"`
}) error {
	if result != nil && strings.TrimSpace(result.Error) != "" {
		return fmt.Errorf("Hardcover refused the change: %s", result.Error)
	}
	return nil
}

func atoi(value string) int64 {
	var n int64
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return 0
		}
		n = n*10 + int64(digit-'0')
	}
	return n
}

// words lower-cases and drops punctuation so "Dune: Messiah" and "dune messiah" compare equal.
func words(text string) string {
	var out strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			out.WriteRune(r)
		} else if unicode.IsSpace(r) || r == ':' || r == '-' {
			out.WriteRune(' ')
		}
	}
	return strings.Join(strings.Fields(out.String()), " ")
}

func sameTitle(a, b string) bool { return words(a) != "" && words(a) == words(b) }

// sharesAuthor accepts a book with no known author, otherwise needs one author in common.
func sharesAuthor(found, wanted []string) bool {
	if len(wanted) == 0 {
		return true
	}
	for _, f := range found {
		for _, w := range wanted {
			if words(f) != "" && words(f) == words(w) {
				return true
			}
		}
	}
	return false
}
