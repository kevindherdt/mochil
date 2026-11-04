package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"opdshelf/internal/appconfig"
	"opdshelf/internal/audio"
)

func TestPlayFromLibraryCanBeSwitchedOff(t *testing.T) {
	store := audio.NewStore("music", t.TempDir(), "")
	called := false
	hermes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer hermes.Close()
	m := &multiServer{cfg: MultiConfig{Username: "Kev", Hermes: appconfig.Hermes{URL: hermes.URL + "/", Key: "k", NoLibraryPlay: true}}, libraries: []Library{{ID: "music", Name: "Music", Kind: "music", Audio: store}}}
	if cards, reply := m.hermesPlayLookup("kev", "play lilac", m.hermesSettings()); len(cards) != 0 || reply != "" {
		t.Fatalf("the ability is off but a lookup happened: %v %q", cards, reply)
	}
	w := httptest.NewRecorder()
	m.apiHermes(w, httptest.NewRequest(http.MethodPost, "/api/hermes/chat", strings.NewReader(`{"session":"c1234567890abcdef","message":"play lilac"}`)))
	if !called {
		t.Fatal("with the ability off, the message must go to Hermes")
	}
}
