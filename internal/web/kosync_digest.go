package web

import (
	"context"
	"io"
	"sync"
	"time"
)

// koSyncDigests finds books by the content hash KOReader uses by default. It is
// filled in the background, because hashing every book touches thousands of files
// and a sync request must not wait for that.
type koSyncDigests struct {
	mu        sync.Mutex
	byBook    map[string]koSyncDigest // "library/book" -> hash of that revision
	running   bool
	refreshed time.Time
}

type koSyncDigest struct {
	hash     string
	size     int64
	modified time.Time
}

const koSyncDigestRefresh = time.Minute

// lookup returns the books whose content hash is document. A refresh is started
// when the table is empty or old, so a book added since the last pass is found next time.
func (m *multiServer) koSyncDigestMatches(document string) (matches [][2]string) {
	d := &m.koSyncContent
	d.mu.Lock()
	for key, digest := range d.byBook {
		if digest.hash == document {
			libraryID, bookID := splitBookKey(key)
			matches = append(matches, [2]string{libraryID, bookID})
		}
	}
	stale := !d.running && time.Since(d.refreshed) > koSyncDigestRefresh
	if stale {
		d.running = true
	}
	d.mu.Unlock()
	if stale {
		go m.refreshKoSyncDigests()
	}
	return matches
}

func splitBookKey(key string) (string, string) {
	for index := 0; index < len(key); index++ {
		if key[index] == '/' {
			return key[:index], key[index+1:]
		}
	}
	return key, ""
}

func (m *multiServer) refreshKoSyncDigests() {
	d := &m.koSyncContent
	defer func() {
		d.mu.Lock()
		d.running = false
		d.refreshed = time.Now()
		d.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	for _, library := range m.libraries {
		if library.Store == nil {
			continue
		}
		for _, book := range library.Store.Books() {
			if ctx.Err() != nil {
				return
			}
			if !isEPUB(book) && book.Format != "pdf" && book.Format != "cbz" {
				continue
			}
			key := library.ID + "/" + book.ID
			d.mu.Lock()
			known, ok := d.byBook[key]
			d.mu.Unlock()
			if ok && known.size == book.Size && known.modified.Equal(book.Modified) {
				continue
			}
			acquired, err := library.Store.Acquire(ctx, book)
			if acquired.Reader == nil {
				continue
			}
			readerAt, ok := acquired.Reader.(io.ReaderAt)
			if err == nil && ok {
				hash := koSyncPartialMD5(readerAt)
				d.mu.Lock()
				if d.byBook == nil {
					d.byBook = make(map[string]koSyncDigest)
				}
				d.byBook[key] = koSyncDigest{hash: hash, size: book.Size, modified: book.Modified}
				d.mu.Unlock()
			}
			_ = acquired.Reader.Close()
		}
	}
}
