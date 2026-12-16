package web

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"mochil/internal/accounts"
)

// An export can be up to 128 MiB. The handler must write through the guard so a client that stops
// reading fails its stalled Write and the handler returns instead of holding the buffer forever.
func TestAccountExportStalledClientReturns(t *testing.T) {
	previousTimeout, previousRefresh := writeStallTimeout, writeStallRefresh
	writeStallTimeout, writeStallRefresh = 100*time.Millisecond, 10*time.Millisecond
	defer func() { writeStallTimeout, writeStallRefresh = previousTimeout, previousRefresh }()

	directory := t.TempDir()
	accountStore, err := accounts.Open(filepath.Join(directory, "accounts.json"), "owner", "never-export-owner")
	if err != nil {
		t.Fatal(err)
	}
	reader, err := accountStore.Create("reader", "never-export-reader", accounts.RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	m := &multiServer{}
	m.accountsStoreField.Store(accountStore)

	writer := newStallingResponseWriter()
	t.Cleanup(writer.release)
	request := httptest.NewRequest(http.MethodGet, "/api/accounts/"+reader.ID+"/export", nil)
	finished := make(chan struct{})
	go func() {
		m.exportAccount(writer, request, reader.ID)
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		writer.release()
		<-finished
		t.Fatal("account export stayed blocked on a stalled client")
	}
	writer.mu.Lock()
	deadline := writer.deadline
	writer.mu.Unlock()
	if deadline.IsZero() {
		t.Fatal("account export write never armed the stall deadline")
	}
}
