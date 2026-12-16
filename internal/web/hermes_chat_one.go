package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// hermesChatOne opens, renames or deletes one chat.
func (m *multiServer) hermesChatOne(w http.ResponseWriter, r *http.Request, id string) {
	settings := m.hermesSettings()
	if !hermesConfigured(settings) || !hermesChatIDPattern.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	path := "/api/sessions/" + url.PathEscape(m.hermesSessionPrefix(r)+id)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	switch r.Method {
	case http.MethodGet:
		response, err := hermesCall(ctx, settings, http.MethodGet, path+"/messages", nil, "")
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "The assistant endpoint is not reachable"})
			return
		}
		defer response.Body.Close()
		if response.StatusCode == http.StatusNotFound {
			writeJSON(w, http.StatusOK, map[string]any{"messages": m.hermesPlayStore().merge(m.hermesSessionPrefix(r)+id, []hermesMessage{})})
			return
		}
		var body struct {
			Data []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"data"`
		}
		if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 16<<20)).Decode(&body) != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "The assistant endpoint refused the request"})
			return
		}
		messages := []hermesMessage{}
		for _, item := range body.Data {
			text, _ := item.Content.(string)
			if (item.Role != "user" && item.Role != "assistant") || strings.TrimSpace(text) == "" {
				continue
			}
			messages = append(messages, hermesMessage{Role: item.Role, Text: text})
		}
		writeJSON(w, http.StatusOK, map[string]any{"messages": m.hermesPlayStore().merge(m.hermesSessionPrefix(r)+id, messages)})
	case http.MethodPatch:
		var input struct {
			Title string `json:"title"`
		}
		title := ""
		if err := decodeJSONRequest(w, r, 4<<10, &input, true); err == nil {
			title = strings.TrimSpace(input.Title)
		}
		if title == "" || len(title) > 200 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "A title is required"})
			return
		}
		body, _ := json.Marshal(map[string]string{"title": title})
		hermesRelay(w, ctx, settings, http.MethodPatch, path, body)
	case http.MethodDelete:
		session := m.hermesSessionPrefix(r) + id
		store := m.hermesPlayStore()
		previous := store.plays(session)
		if err := store.forget(session); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not save the chat history"})
			return
		}
		if !hermesRelay(w, ctx, settings, http.MethodDelete, path, nil) {
			store.restore(session, previous)
		}
	default:
		w.Header().Set("Allow", "GET, PATCH, DELETE")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}
