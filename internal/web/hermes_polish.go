package web

import (
	"context"
	"encoding/json"
	"errors"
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

// hermesKeepAlive is how often a blank is sent while Hermes is still thinking (a variable so a test can make it short).
var hermesKeepAlive = 10 * time.Second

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
	if !m.tryHermesTurn() {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Hermes is busy with another request. Wait for it to finish, then try again."})
		return
	}
	// From here the answer can take minutes on a small model, and a phone connection (or a proxy) drops a request that is
	// silent for about 100 seconds. So the reply starts at once and sends a blank every few seconds; JSON ignores leading
	// whitespace. Because the status is already sent, a failure after this point is {"error": …} in a 200 reply.
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	flush := func() {
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
	flush()
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Minute)
	defer cancel()
	type answer struct {
		reply string
		err   error
	}
	done := make(chan answer, 1)
	go func() {
		defer m.endHermesTurn()
		reply, err := hermesAsk(ctx, settings, notepolish.Instructions, notepolish.Message(item.Title, body))
		done <- answer{reply, err}
	}()
	tick := time.NewTicker(hermesKeepAlive)
	defer tick.Stop()
	var got answer
wait:
	for {
		select {
		case got = <-done:
			break wait
		case <-tick.C:
			_, _ = w.Write([]byte(" "))
			flush()
		}
	}
	fail := func(message string) { _ = json.NewEncoder(w).Encode(map[string]string{"error": message}) }
	switch {
	case errors.Is(got.err, errHermesUnreachable):
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		fail("Hermes did not answer in time. If the gaming PC is off, the small model on the Mac can take several minutes for a long note; try a shorter note, or try again.")
		return
	case got.err != nil:
		fail("Hermes could not polish this note right now.")
		return
	}
	polished := notepolish.CleanReply(got.reply)
	if !notepolish.Plausible(body, polished) {
		fail("Hermes did not return the note, so nothing is proposed. Try again, or use a stronger model.")
		return
	}
	proposal := notepolish.Assemble(front, body, polished)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"title":    item.Title,
		"original": original,
		"proposal": proposal,
		"revision": vaultwriter.Revision(content),
		"lost":     notepolish.Lost(body, polished),
		"same":     proposal == original,
		"writable": library.VaultWriter != nil,
	})
}
