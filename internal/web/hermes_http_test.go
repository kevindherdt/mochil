package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"opdshelf/internal/appconfig"
)

func TestHermesChatRelaysTheStreamWithTheKeyAndNamespacedSession(t *testing.T) {
	var gotAuth, gotSession, gotBody string
	hermes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			_, _ = io.WriteString(w, `{"status":"ok"}`)
			return
		}
		gotAuth, gotSession = r.Header.Get("Authorization"), r.Header.Get("X-Hermes-Session-Id")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"po\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"ng\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer hermes.Close()
	m := &multiServer{cfg: MultiConfig{Username: "Kev", Hermes: appconfig.Hermes{URL: hermes.URL + "/", Key: "secret"}}}

	w := httptest.NewRecorder()
	m.apiHermes(w, httptest.NewRequest(http.MethodPost, "/api/hermes/chat", strings.NewReader(`{"session":"c1234567890abcdef","message":"ping"}`)))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"po"`) || !strings.Contains(w.Body.String(), "[DONE]") {
		t.Fatalf("relay: %d %q", w.Code, w.Body.String())
	}
	if gotAuth != "Bearer secret" || gotSession != "opds-kev-c1234567890abcdef" {
		t.Fatalf("headers: %q %q", gotAuth, gotSession)
	}
	if !strings.Contains(gotBody, `"stream":true`) || !strings.Contains(gotBody, `"content":"ping"`) || strings.Contains(gotBody, "secret") {
		t.Fatalf("body: %s", gotBody)
	}

	status := httptest.NewRecorder()
	m.apiHermes(status, httptest.NewRequest(http.MethodGet, "/api/hermes/status", nil))
	if !strings.Contains(status.Body.String(), `"configured":true`) || !strings.Contains(status.Body.String(), `"reachable":true`) || strings.Contains(status.Body.String(), "secret") {
		t.Fatalf("status: %s", status.Body.String())
	}
}

func TestHermesChatRejectsBadInputAndMissingSetup(t *testing.T) {
	m := &multiServer{cfg: MultiConfig{Hermes: appconfig.Hermes{URL: "http://127.0.0.1:1", Key: "k"}}}
	for _, body := range []string{`{"session":"short","message":"hi"}`, `{"session":"c1234567890abcdef","message":"  "}`, `{"session":"../../etc/passwd-x","message":"hi"}`, `{"nope":1}`} {
		w := httptest.NewRecorder()
		m.apiHermes(w, httptest.NewRequest(http.MethodPost, "/api/hermes/chat", strings.NewReader(body)))
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d", body, w.Code)
		}
	}
	down := httptest.NewRecorder()
	m.apiHermes(down, httptest.NewRequest(http.MethodPost, "/api/hermes/chat", strings.NewReader(`{"session":"c1234567890abcdef","message":"hi"}`)))
	if down.Code != http.StatusBadGateway {
		t.Errorf("unreachable: got %d", down.Code)
	}
	unset := &multiServer{}
	w := httptest.NewRecorder()
	unset.apiHermes(w, httptest.NewRequest(http.MethodPost, "/api/hermes/chat", strings.NewReader(`{"session":"c1234567890abcdef","message":"hi"}`)))
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("unset: got %d", w.Code)
	}
	if moduleForPath("/api/hermes/chat") != "hermes" || moduleForPath("/api/android/v1/hermes/chat") != "hermes" {
		t.Error("hermes routes must belong to the hermes module")
	}
}

func TestHermesIsAdministratorOnly(t *testing.T) {
	for _, path := range []string{"/hermes", "/api/hermes/chat", "/api/hermes/status", "/api/hermes/chats/x"} {
		if !administratorOnly(path, http.MethodGet) {
			t.Errorf("%s must be administrator only", path)
		}
	}
}
