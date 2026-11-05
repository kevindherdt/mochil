package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"opdshelf/internal/document"
	"opdshelf/internal/notepolish"
	"opdshelf/internal/vaultwriter"
)

// POST /api/hermes/polish asks Hermes to format and polish one Wiki note and returns the proposal. It changes nothing:
// the browser shows before and after, and only "Apply" saves, through the normal page save with its revision check.
// Administrator-only like the rest of /api/hermes, and switched off by the Hermes "polish" ability.

type hermesPolishRequest struct {
	Library string `json:"library"`
	Page    string `json:"page"`
}

func (m *multiServer) hermesPolish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	settings := m.hermesSettings()
	if !hermesConfigured(settings) {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Hermes is not set up. Open Settings, Hermes, and enter the address and key."})
		return
	}
	if !settings.Feature("polish") {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Polishing notes is switched off in Settings, Hermes."})
		return
	}
	var input hermesPolishRequest
	if err := decodeJSONRequest(w, r, 4096, &input, true); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request"})
		return
	}
	library, ok := m.library(input.Library)
	if !ok || library.Kind != "vault" || library.Documents == nil {
		http.NotFound(w, r)
		return
	}
	content, item, err := library.Documents.ReadText(input.Page, document.DefaultTextLimit)
	if err != nil || item.Format != "md" {
		http.NotFound(w, r)
		return
	}
	original := string(content)
	front, body := notepolish.SplitFrontMatter(original)
	if strings.TrimSpace(body) == "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "This note has no text to polish yet."})
		return
	}
	if len(body) > notepolish.MaximumBodyBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "This note is too long to polish in one go. Polish it in parts."})
		return
	}
	model := strings.TrimSpace(settings.Model)
	if model == "" {
		model = "hermes-agent"
	}
	request, _ := json.Marshal(map[string]any{"model": model, "stream": false, "messages": []map[string]string{
		{"role": "system", "content": notepolish.Instructions},
		{"role": "user", "content": notepolish.Message(item.Title, body)},
	}})
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	response, err := hermesCall(ctx, settings, http.MethodPost, "/v1/chat/completions", request, "application/json")
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Hermes did not answer. Check that it is running (Settings, Hermes, Test connection)."})
		return
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	var answer struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if response.StatusCode != http.StatusOK || json.Unmarshal(raw, &answer) != nil || len(answer.Choices) == 0 {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Hermes could not polish this note right now."})
		return
	}
	polished := notepolish.CleanReply(answer.Choices[0].Message.Content)
	if !notepolish.Plausible(body, polished) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "Hermes did not return the note, so nothing is proposed. Try again, or use a stronger model."})
		return
	}
	proposal := notepolish.Assemble(front, body, polished)
	writeJSON(w, http.StatusOK, map[string]any{
		"title":    item.Title,
		"original": original,
		"proposal": proposal,
		"revision": vaultwriter.Revision(content),
		"lost":     notepolish.Lost(body, polished),
		"same":     proposal == original,
		"writable": library.VaultWriter != nil,
	})
}
