package web

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// The Hermes module is a thin, authenticated pass-through to a Hermes Agent API
// server. The Hermes key lives in the server config and never reaches a browser
// or an app. Conversations are kept by Hermes itself: the client names a
// session and Hermes loads that session's history, so only the new message is
// sent each turn.

const maximumHermesRequestBytes = 256 << 10

var hermesSessionPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{7,47}$`)

type hermesChatRequest struct {
	Session string `json:"session"`
	Message string `json:"message"`
}

func (m *multiServer) hermesConfigured() bool {
	return strings.TrimSpace(m.cfg.Hermes.URL) != "" && strings.TrimSpace(m.cfg.Hermes.Key) != ""
}

func (m *multiServer) hermesURL(path string) (string, bool) {
	base, err := url.Parse(strings.TrimRight(strings.TrimSpace(m.cfg.Hermes.URL), "/"))
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return "", false
	}
	return base.String() + path, true
}

func (m *multiServer) apiHermes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	switch strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/hermes"), "/") {
	case "status":
		m.hermesStatus(w, r)
	case "chat":
		m.hermesChat(w, r)
	default:
		http.NotFound(w, r)
	}
}

// hermesStatus says whether Hermes is set up and answering, without exposing the address or key.
func (m *multiServer) hermesStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	status := map[string]any{"configured": m.hermesConfigured(), "reachable": false}
	if address, ok := m.hermesURL("/health"); ok && m.hermesConfigured() {
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		if request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil); err == nil {
			if response, err := http.DefaultClient.Do(request); err == nil {
				response.Body.Close()
				status["reachable"] = response.StatusCode == http.StatusOK
			}
		}
	}
	writeJSON(w, http.StatusOK, status)
}

// hermesChat sends one message into a Hermes session and relays the streamed reply (server-sent events).
func (m *multiServer) hermesChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	address, ok := m.hermesURL("/v1/chat/completions")
	if !m.hermesConfigured() || !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Hermes is not set up. Add hermes.url and hermes.key to the config."})
		return
	}
	var input hermesChatRequest
	if err := decodeJSONRequest(w, r, maximumHermesRequestBytes, &input, true); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid chat request"})
		return
	}
	input.Message = strings.TrimSpace(input.Message)
	if input.Message == "" || !hermesSessionPattern.MatchString(input.Session) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "A message and a session id are required"})
		return
	}
	model := strings.TrimSpace(m.cfg.Hermes.Model)
	if model == "" {
		model = "hermes-agent"
	}
	body, _ := json.Marshal(map[string]any{
		"model":    model,
		"stream":   true,
		"messages": []map[string]string{{"role": "user", "content": input.Message}},
	})
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		http.Error(w, "Hermes request failed", http.StatusInternalServerError)
		return
	}
	// Sessions are namespaced by account so one person's id cannot continue another's conversation.
	account := regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(m.readingAccount(r)), "")
	if len(account) > 16 {
		account = account[:16]
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "text/event-stream")
	request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(m.cfg.Hermes.Key))
	request.Header.Set("X-Hermes-Session-Id", "opds-"+account+"-"+input.Session)
	response, err := (&http.Client{}).Do(request)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Hermes is not reachable"})
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 2<<10))
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "Hermes refused the request", "status": response.StatusCode, "detail": strings.TrimSpace(string(message))})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	buffer := make([]byte, 4<<10)
	for {
		n, readErr := response.Body.Read(buffer)
		if n > 0 {
			if _, err := w.Write(buffer[:n]); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if readErr != nil {
			return
		}
	}
}
