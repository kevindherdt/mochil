package web

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// What the assistant has installed (plugins, skills, tool servers) comes from a small read-only helper that runs next
// to Hermes (tools/hermes-inventory). Hermes itself does not offer this list over its API.

const hermesInventoryPort = "8643"

// hermesInventoryAddress is the helper's address: the configured one, or the Hermes host on the helper's usual port.
func hermesInventoryAddress(configured, hermesAddress string) (string, bool) {
	raw := strings.TrimSpace(configured)
	if raw == "" {
		base, err := url.Parse(strings.TrimSpace(hermesAddress))
		if err != nil || base.Hostname() == "" {
			return "", false
		}
		raw = base.Scheme + "://" + net.JoinHostPort(base.Hostname(), hermesInventoryPort) + "/inventory"
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", false
	}
	return parsed.String(), true
}

func (m *multiServer) hermesInventory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	settings := m.hermesSettings()
	address, ok := hermesInventoryAddress(settings.InventoryURL, settings.URL)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"available": false, "reason": "Hermes is not set up"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"available": false, "reason": "The helper address is not valid"})
		return
	}
	response, err := (&http.Client{}).Do(request)
	if err != nil || response.StatusCode != http.StatusOK {
		if response != nil {
			response.Body.Close()
		}
		writeJSON(w, http.StatusOK, map[string]any{"available": false, "reason": "The list helper is not running. See tools/hermes-inventory/README.md."})
		return
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"available": false, "reason": "The helper's answer was cut short"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(append([]byte(`{"available":true,"inventory":`), append(body, '}')...))
}
