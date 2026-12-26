package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"mochil/internal/appconfig"
)

func TestHermesChatDeleteKeepsPlayHistoryOnUpstreamFailure(t *testing.T) {
	t.Parallel()
	hermes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream failed", http.StatusInternalServerError)
	}))
	defer hermes.Close()
	m := &multiServer{cfg: MultiConfig{Username: "Kev", Hermes: appconfig.Hermes{URL: hermes.URL, Key: "k"}}}
	request := httptest.NewRequest(http.MethodDelete, "/api/hermes/chats/c1234567890abcdef", nil)
	session := m.hermesSessionPrefix(request) + "c1234567890abcdef"
	m.hermesPlayStore().add(session, hermesPlay{At: 1, Before: 0, User: "play lilac", Reply: "Found it"})

	w := httptest.NewRecorder()
	m.apiHermes(w, request)
	if w.Code != http.StatusBadGateway {
		t.Fatalf("delete status = %d, want 502: %s", w.Code, w.Body.String())
	}
	if messages := m.hermesPlayStore().merge(session, nil); len(messages) != 2 {
		t.Fatalf("play history was erased after the upstream delete failed: %#v", messages)
	}
}

func TestHermesChatDeleteRemovesPlayHistoryWhenUpstreamAccepts(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusOK, http.StatusNotFound} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			hermes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
			}))
			defer hermes.Close()
			m := &multiServer{cfg: MultiConfig{Username: "Kev", Hermes: appconfig.Hermes{URL: hermes.URL, Key: "k"}}}
			request := httptest.NewRequest(http.MethodDelete, "/api/hermes/chats/c1234567890abcdef", nil)
			session := m.hermesSessionPrefix(request) + "c1234567890abcdef"
			m.hermesPlayStore().add(session, hermesPlay{At: 1, Before: 0, User: "play lilac", Reply: "Found it"})

			w := httptest.NewRecorder()
			m.apiHermes(w, request)
			if w.Code != http.StatusOK {
				t.Fatalf("delete status = %d, want 200: %s", w.Code, w.Body.String())
			}
			if messages := m.hermesPlayStore().merge(session, nil); len(messages) != 0 {
				t.Fatalf("play history survived an accepted delete: %#v", messages)
			}
		})
	}
}
