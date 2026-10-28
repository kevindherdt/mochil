package web

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"opdshelf/internal/enrichment"
	"opdshelf/internal/reading"
)

type hardcoverJob struct {
	account string
	event   reading.Event
	library string
	book    string
}

// startHardcoverSync sends "started" and "finished" to the Hardcover shelf, one at a time in the background.
// It only runs when the module is on and a token is set, and never delays saving a reading position: the
// store's callback just queues the event, and the worker looks the book up.
func (m *multiServer) startHardcoverSync() {
	jobs := make(chan hardcoverJob, 64)
	slog.Info("Hardcover shelf sync is on")
	m.reading.Observe(func(account string, event reading.Event, position reading.Position) {
		select {
		case jobs <- hardcoverJob{account, event, position.LibraryID, position.BookID}:
		default: // a long backlog means Hardcover is down; dropping beats growing without bound
		}
	})
	go func() {
		for job := range jobs {
			if m.sendToHardcover(job) {
				time.Sleep(time.Second) // Hardcover allows about sixty requests a minute
			}
		}
	}()
}

// sendToHardcover reports whether it made a request.
func (m *multiServer) sendToHardcover(job hardcoverJob) bool {
	if !m.hardcoverAccount(job.account) {
		slog.Info("Hardcover sync: reading by a non-administrator account is not sent")
		return false
	}
	lib, book, ok := m.findBook(job.library + "/" + job.book)
	if !ok || !publicationKind(lib.Kind) {
		return false
	}
	status := enrichment.HardcoverReading
	if job.event == reading.Finished {
		status = enrichment.HardcoverRead
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := m.hardcover.SetStatus(ctx, book.Title, book.Authors, status)
	switch {
	case err == nil:
		slog.Info("Hardcover shelf updated", "title", book.Title, "status", status)
	case errors.Is(err, enrichment.ErrHardcoverNoMatch):
		slog.Info("Hardcover sync: no matching book, skipped", "title", book.Title)
	default:
		slog.Warn("Hardcover sync failed", "title", book.Title, "error", err)
	}
	return true
}

// hardcoverAccount says whose reading goes to Hardcover. The token belongs to one Hardcover account that an
// administrator connected, so only an administrator's reading (or the single login of a one-user server) is sent.
func (m *multiServer) hardcoverAccount(account string) bool {
	if m.accounts == nil {
		return true
	}
	identity, ok := m.accounts.IdentityByID(account)
	return ok && identity.Administrator()
}

func publicationKind(kind string) bool {
	switch kind {
	case "books", "comics", "manga", "mixed":
		return true
	}
	return false
}
