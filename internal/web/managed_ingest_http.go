package web

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"

	"opdshelf/internal/ingest"
	"opdshelf/internal/jobs"
)

func (m *multiServer) apiManagedIngest(w http.ResponseWriter, r *http.Request) {
	if m.managedIngest == nil {
		if r.Method == http.MethodGet && r.URL.Path == "/api/metadata/managed-ingest" {
			writeJSON(w, http.StatusOK, map[string]any{"enabled": false, "transactions": []ingest.Transaction{}})
			return
		}
		http.Error(w, "Managed ingest is not configured", http.StatusConflict)
		return
	}
	suffix := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/metadata/managed-ingest"), "/")
	if suffix == "" {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		transactions, err := m.managedIngest.Transactions()
		if err != nil {
			http.Error(w, "Managed ingest journal is unavailable", http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "transactions": transactions})
		return
	}
	if suffix == "plan" {
		m.planManagedIngest(w, r)
		return
	}
	if suffix == "preview" {
		m.previewManagedIngest(w, r)
		return
	}
	if suffix == "discover" {
		m.discoverManagedIngest(w, r)
		return
	}
	parts := strings.Split(suffix, "/")
	if len(parts) == 1 && r.Method == http.MethodGet {
		transaction, err := m.managedIngest.Transaction(parts[0])
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "Managed ingest journal is unavailable", http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, http.StatusOK, transaction)
		return
	}
	if len(parts) == 2 && r.Method == http.MethodPost && (parts[1] == "execute" || parts[1] == "recover") {
		m.runManagedIngest(w, r, parts[0], parts[1] == "recover")
		return
	}
	if len(parts) == 2 && r.Method == http.MethodPost && parts[1] == "discard" {
		transaction, err := m.managedIngest.Discard(parts[0])
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "Only a plan that has not started can be discarded", http.StatusConflict)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, transaction)
		return
	}
	http.NotFound(w, r)
}

func (m *multiServer) previewManagedIngest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Entries []ingest.PlanEntry `json:"entries"`
	}
	if decodeJSONRequest(w, r, 128<<10, &input, true) != nil {
		http.Error(w, "Invalid managed ingest preview", http.StatusBadRequest)
		return
	}
	preview, err := m.managedIngest.PreviewBatch(input.Entries)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, preview)
}

func (m *multiServer) discoverManagedIngest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid discovery query", http.StatusBadRequest)
		return
	}
	limit := ingest.MaximumDiscoveryItems
	if raw := r.Form.Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > ingest.MaximumDiscoveryItems {
			http.Error(w, "Discovery limit must be between 1 and 100", http.StatusBadRequest)
			return
		}
		limit = value
	}
	page, err := m.managedIngest.Discover(r.Context(), ingest.Kind(r.Form.Get("kind")), r.Form.Get("cursor"), limit)
	if err != nil {
		http.Error(w, "Could not inspect the incoming folder", http.StatusBadRequest)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, page)
}

func (m *multiServer) planManagedIngest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Entries []ingest.PlanEntry `json:"entries"`
	}
	if decodeJSONRequest(w, r, 128<<10, &input, true) != nil {
		http.Error(w, "Invalid managed ingest plan", http.StatusBadRequest)
		return
	}
	transaction, err := m.managedIngest.Plan(input.Entries)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, transaction)
}

func (m *multiServer) runManagedIngest(w http.ResponseWriter, r *http.Request, id string, recover bool) {
	var input struct {
		Confirmation string `json:"confirmation"`
	}
	if decodeJSONRequest(w, r, 4096, &input, true) != nil || input.Confirmation != id {
		http.Error(w, "Type the exact transaction ID to confirm managed ingest", http.StatusBadRequest)
		return
	}
	if _, err := m.managedIngest.Transaction(id); errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		http.Error(w, "Managed ingest journal is unavailable", http.StatusServiceUnavailable)
		return
	}
	action := "execute"
	if recover {
		action = "recover"
	}
	key := "managed-ingest:" + action + ":" + id
	if m.backgroundJobs == nil {
		http.Error(w, "Managed ingest queue is unavailable", http.StatusServiceUnavailable)
		return
	}
	err := m.backgroundJobs.Submit(key, func(ctx context.Context) error {
		if recover {
			_, _, recoverErr := m.managedIngest.RecoverContext(ctx, id)
			if errors.Is(recoverErr, ingest.ErrManualReview) {
				return errors.New("managed ingest requires manual review")
			}
			if recoverErr != nil {
				return errors.New("managed ingest recovery failed; review the transaction")
			}
			return nil
		}
		_, executeErr := m.managedIngest.ExecuteContext(ctx, id)
		if executeErr != nil {
			return errors.New("managed ingest failed; review the transaction")
		}
		return nil
	})
	if errors.Is(err, jobs.ErrDuplicate) {
		http.Error(w, "This managed ingest action is already running", http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, "Managed ingest queue is unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusAccepted, map[string]string{"job": key, "transaction_id": id})
}
