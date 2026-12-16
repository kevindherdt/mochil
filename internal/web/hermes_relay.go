package web

import (
	"context"
	"net/http"

	"mochil/internal/appconfig"
)

// hermesRelay performs a Hermes call and answers with a small JSON result. It reports whether the
// upstream accepted it (2xx or 404) so callers only apply local side effects after success.
func hermesRelay(w http.ResponseWriter, ctx context.Context, settings appconfig.Hermes, method, path string, body []byte) bool {
	response, err := hermesCall(ctx, settings, method, path, body, "")
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "The assistant endpoint is not reachable"})
		return false
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 && response.StatusCode != http.StatusNotFound {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "The assistant endpoint refused the request"})
		return false
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	return true
}
