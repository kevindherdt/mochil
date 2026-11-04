package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"opdshelf/internal/appconfig"
)

func TestHermesInventoryAddressFollowsTheHermesHost(t *testing.T) {
	if got, ok := hermesInventoryAddress("", "http://192.168.50.13:8642/p/companion"); !ok || got != "http://192.168.50.13:8643/inventory" {
		t.Fatalf("derived: %q %v", got, ok)
	}
	if got, _ := hermesInventoryAddress("http://helper:9000/inventory", "http://x"); got != "http://helper:9000/inventory" {
		t.Fatalf("configured: %q", got)
	}
	if _, ok := hermesInventoryAddress("file:///etc/passwd", "http://x"); ok {
		t.Fatal("only http and https")
	}
}

func TestHermesInventoryRelaysTheHelperAndSurvivesItBeingDown(t *testing.T) {
	helper := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"plugins":[{"name":"homeassistant"}],"skills":[],"mcp":[]}`))
	}))
	m := &multiServer{cfg: MultiConfig{Hermes: appconfig.Hermes{URL: "http://127.0.0.1:1/", InventoryURL: helper.URL + "/inventory"}}}
	w := httptest.NewRecorder()
	m.apiHermes(w, httptest.NewRequest(http.MethodGet, "/api/hermes/inventory", nil))
	if !strings.Contains(w.Body.String(), `"available":true`) || !strings.Contains(w.Body.String(), "homeassistant") {
		t.Fatalf("relay: %s", w.Body.String())
	}
	helper.Close()
	w = httptest.NewRecorder()
	m.apiHermes(w, httptest.NewRequest(http.MethodGet, "/api/hermes/inventory", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"available":false`) {
		t.Fatalf("down: %d %s", w.Code, w.Body.String())
	}
}
