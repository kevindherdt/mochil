package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opdshelf/internal/ingest"
	"opdshelf/internal/jobs"
)

func TestManagedIngestStatusIsQuietlyDisabled(t *testing.T) {
	m := &multiServer{}
	response := httptest.NewRecorder()
	m.apiManagedIngest(response, httptest.NewRequest(http.MethodGet, "/api/metadata/managed-ingest", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"enabled":false`) {
		t.Fatalf("disabled status = %d %s", response.Code, response.Body.String())
	}
}

func TestManagedIngestPlanCanBeDiscardedBeforeCopy(t *testing.T) {
	root := t.TempDir()
	incoming, managed := filepath.Join(root, "incoming"), filepath.Join(root, "managed")
	if err := os.MkdirAll(incoming, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(incoming, "book.epub"), []byte("book"), 0o600); err != nil {
		t.Fatal(err)
	}
	executor, err := ingest.NewExecutor(incoming, managed, ingest.NewJournalStore(filepath.Join(root, "journal.json")), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	m := &multiServer{managedIngest: executor}
	planned, err := executor.Plan([]ingest.PlanEntry{{SourcePath: "book.epub", TargetPath: "book.epub"}})
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	m.apiManagedIngest(response, httptest.NewRequest(http.MethodPost, "/api/metadata/managed-ingest/"+planned.ID+"/discard", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"state":"rolled_back"`) {
		t.Fatalf("discard = %d %s", response.Code, response.Body.String())
	}
	if _, err = os.Stat(filepath.Join(managed, "book.epub")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("discard created target: %v", err)
	}
}

func TestManagedIngestDiscoveryIsReadOnlyAndFilterable(t *testing.T) {
	root := t.TempDir()
	incoming, managed := filepath.Join(root, "incoming"), filepath.Join(root, "managed")
	if err := os.MkdirAll(incoming, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(incoming, "Book.epub"), []byte("book"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(incoming, "Song.mp3"), []byte("song"), 0o600); err != nil {
		t.Fatal(err)
	}
	executor, err := ingest.NewExecutor(incoming, managed, ingest.NewJournalStore(filepath.Join(root, "journal.json")), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	m := &multiServer{managedIngest: executor}
	response := httptest.NewRecorder()
	m.apiManagedIngest(response, httptest.NewRequest(http.MethodGet, "/api/metadata/managed-ingest/discover?kind=publication&limit=1", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"source_path":"Book.epub"`) || strings.Contains(response.Body.String(), "Song.mp3") {
		t.Fatalf("discovery = %d %s", response.Code, response.Body.String())
	}
	transactions, err := executor.Transactions()
	if err != nil || len(transactions) != 0 {
		t.Fatalf("discovery mutated journal = %#v, %v", transactions, err)
	}
	if _, err = os.Stat(managed); err != nil {
		t.Fatalf("managed root missing: %v", err)
	}
}

func TestManagedIngestBatchPreviewReportsConflictsWithoutPlanning(t *testing.T) {
	root := t.TempDir()
	incoming, managed := filepath.Join(root, "incoming"), filepath.Join(root, "managed")
	if err := os.MkdirAll(incoming, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.epub", "two.epub"} {
		if err := os.WriteFile(filepath.Join(incoming, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	executor, err := ingest.NewExecutor(incoming, managed, ingest.NewJournalStore(filepath.Join(root, "journal.json")), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	m := &multiServer{managedIngest: executor}
	request := httptest.NewRequest(http.MethodPost, "/api/metadata/managed-ingest/preview", strings.NewReader(`{"entries":[{"source_path":"one.epub","target_path":"Books/Same.epub"},{"source_path":"two.epub","target_path":"books/same.epub"}]}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	m.apiManagedIngest(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"ready":false`) || !strings.Contains(response.Body.String(), `"code":"duplicate_target"`) {
		t.Fatalf("preview = %d %s", response.Code, response.Body.String())
	}
	transactions, err := executor.Transactions()
	if err != nil || len(transactions) != 0 {
		t.Fatalf("preview mutated journal = %#v, %v", transactions, err)
	}
}

func TestManagedIngestPlanRequiresExactConfirmationAndRunsAsJob(t *testing.T) {
	root := t.TempDir()
	incoming, managed := filepath.Join(root, "incoming"), filepath.Join(root, "managed")
	if err := os.MkdirAll(incoming, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(incoming, "book.epub"), []byte("book"), 0o600); err != nil {
		t.Fatal(err)
	}
	executor, err := ingest.NewExecutor(incoming, managed, ingest.NewJournalStore(filepath.Join(root, "journal.json")), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	pool := jobs.New(1, 4)
	defer pool.Close()
	m := &multiServer{managedIngest: executor, backgroundJobs: pool}

	plan := httptest.NewRecorder()
	m.apiManagedIngest(plan, httptest.NewRequest(http.MethodPost, "/api/metadata/managed-ingest/plan", strings.NewReader(`{"entries":[{"source_path":"book.epub","target_path":"Author/book.epub"}]}`)))
	if plan.Code != http.StatusCreated {
		t.Fatalf("plan = %d %s", plan.Code, plan.Body.String())
	}
	var transaction ingest.Transaction
	if err = json.Unmarshal(plan.Body.Bytes(), &transaction); err != nil {
		t.Fatal(err)
	}

	wrong := httptest.NewRecorder()
	m.apiManagedIngest(wrong, httptest.NewRequest(http.MethodPost, "/api/metadata/managed-ingest/"+transaction.ID+"/execute", strings.NewReader(`{"confirmation":"wrong"}`)))
	if wrong.Code != http.StatusBadRequest {
		t.Fatalf("wrong confirmation = %d %s", wrong.Code, wrong.Body.String())
	}

	execute := httptest.NewRecorder()
	m.apiManagedIngest(execute, httptest.NewRequest(http.MethodPost, "/api/metadata/managed-ingest/"+transaction.ID+"/execute", strings.NewReader(`{"confirmation":"`+transaction.ID+`"}`)))
	if execute.Code != http.StatusAccepted {
		t.Fatalf("execute = %d %s", execute.Code, execute.Body.String())
	}
	jobKey := "managed-ingest:execute:" + transaction.ID
	if err = pool.Wait(context.Background(), jobKey); err != nil {
		t.Fatal(err)
	}
	committed, err := executor.Transaction(transaction.ID)
	if err != nil || committed.State != ingest.TransactionCommitted {
		t.Fatalf("committed transaction = %#v, %v", committed, err)
	}
	if body, readErr := os.ReadFile(filepath.Join(managed, "Author", "book.epub")); readErr != nil || string(body) != "book" {
		t.Fatalf("managed target = %q, %v", body, readErr)
	}
}
