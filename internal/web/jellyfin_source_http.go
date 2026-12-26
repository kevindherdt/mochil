package web

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"mochil/internal/jellyfinsource"
)

const maximumJellyfinConnectionRequestBytes = 32 << 10

// apiJellyfinConnections serves the web-only connection management routes.
// Session-cookie account auth is applied by the session wall before this
// handler runs; every account owns its own connections.
func (m *multiServer) apiJellyfinConnections(w http.ResponseWriter, r *http.Request) {
	if m.jellyfinSource == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Jellyfin connections require persistent reading state"})
		return
	}
	account := m.readingAccount(r)
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/jellyfin/connections"), "/")
	if rest == "" {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{"items": m.jellyfinSource.List(account)})
		case http.MethodPost:
			var input struct {
				ServerURL string `json:"server_url"`
				Username  string `json:"username"`
				Password  string `json:"password"`
			}
			if decodeJSONRequest(w, r, maximumJellyfinConnectionRequestBytes, &input, true) != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid Jellyfin connection request"})
				return
			}
			summary, err := m.jellyfinSource.AddPassword(r.Context(), account, input.ServerURL, input.Username, input.Password)
			if err != nil {
				m.writeJellyfinSourceError(w, err)
				return
			}
			_ = m.videoModuleOn()
			writeJSON(w, http.StatusCreated, summary)
		default:
			w.Header().Set("Allow", "GET, POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		}
		return
	}
	// Quick Connect is routed before the per-connection id parser because
	// "quick-connect" is also a legal-looking single path segment.
	if rest == "quick-connect" {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		var input struct {
			ServerURL    string `json:"server_url"`
			ConnectionID string `json:"connection_id"`
		}
		if decodeJSONRequest(w, r, maximumJellyfinConnectionRequestBytes, &input, true) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid Quick Connect request"})
			return
		}
		session, err := m.jellyfinSource.InitiateQuickConnect(r.Context(), account, input.ServerURL, input.ConnectionID)
		if err != nil {
			m.writeJellyfinSourceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, session)
		return
	}
	if strings.HasPrefix(rest, "quick-connect/") {
		pendingID, err := url.PathUnescape(strings.TrimPrefix(rest, "quick-connect/"))
		if err != nil || pendingID == "" || strings.Contains(pendingID, "/") || len(pendingID) > 64 || strings.ContainsAny(pendingID, " 	\r\n") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Quick Connect attempt not found"})
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, m.jellyfinSource.QuickConnectStatus(account, pendingID))
		case http.MethodDelete:
			m.jellyfinSource.CancelQuickConnect(account, pendingID)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.Header().Set("Allow", "GET, DELETE")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		}
		return
	}
	parts := strings.Split(rest, "/")
	id, err := url.PathUnescape(parts[0])
	if err != nil || id == "" || strings.Contains(id, "/") || len(parts) > 2 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Not found"})
		return
	}
	if len(parts) == 2 {
		if parts[1] != "refresh" {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Not found"})
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		summary, err := m.jellyfinSource.Refresh(r.Context(), account, id)
		if err != nil {
			m.writeJellyfinSourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, summary)
		return
	}
	switch r.Method {
	case http.MethodPatch:
		var input struct {
			Name string `json:"name"`
		}
		if decodeJSONRequest(w, r, 4<<10, &input, true) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid Jellyfin connection request"})
			return
		}
		summary, err := m.jellyfinSource.Rename(account, id, input.Name)
		if err != nil {
			m.writeJellyfinSourceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, summary)
	case http.MethodDelete:
		if err := m.jellyfinSource.Remove(r.Context(), account, id); err != nil {
			m.writeJellyfinSourceError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "PATCH, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
	}
}

// writeJellyfinSourceError maps every failure to a plain JSON sentence. A
// Jellyfin 401/403 is never a Mochil 401: web treats 401 as Mochil session
// expiry, so a Jellyfin sign-in failure answers 502 jellyfin_reauth instead.
func (m *multiServer) writeJellyfinSourceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, jellyfinsource.ErrInvalidURL),
		errors.Is(err, jellyfinsource.ErrInvalidURLAuthority),
		errors.Is(err, jellyfinsource.ErrMissingCredentials),
		errors.Is(err, jellyfinsource.ErrInvalidName),
		errors.Is(err, jellyfinsource.ErrAddressNotAllowed):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, jellyfinsource.ErrRejected), errors.Is(err, jellyfinsource.ErrReauth):
		writeJSON(w, http.StatusBadGateway, map[string]string{"code": "jellyfin_reauth", "error": err.Error()})
	case errors.Is(err, jellyfinsource.ErrQuickConnectDisabled):
		writeJSON(w, http.StatusBadGateway, map[string]string{"code": "jellyfin_quick_connect_disabled", "error": err.Error()})
	case errors.Is(err, jellyfinsource.ErrConnectionMismatch):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, jellyfinsource.ErrLimit), errors.Is(err, jellyfinsource.ErrQuickConnectLimit), errors.Is(err, jellyfinsource.ErrQuickConnectExpired):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, jellyfinsource.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, jellyfinsource.ErrRedirect), errors.Is(err, jellyfinsource.ErrBadResponse):
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
	case errors.Is(err, jellyfinsource.ErrUnreachable):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": jellyfinsource.ErrStore.Error()})
	}
}
