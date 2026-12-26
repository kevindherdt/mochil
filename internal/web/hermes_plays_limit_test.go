package web

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"mochil/internal/appconfig"
)

func TestHermesMessageCountRejectsOversizedBody(t *testing.T) {
	t.Parallel()
	chunk := make([]byte, 1<<20)
	for i := range chunk {
		chunk[i] = 'x'
	}
	hermes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[{"role":"user","content":"`)
		for i := 0; i < 17; i++ {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
		_, _ = io.WriteString(w, `"}]}`)
	}))
	defer hermes.Close()
	m := &multiServer{cfg: MultiConfig{Hermes: appconfig.Hermes{URL: hermes.URL, Key: "k"}}}
	if got := m.hermesMessageCount(context.Background(), "/api/sessions/chat"); got != 0 {
		t.Fatalf("oversized messages body counted %d messages, want 0", got)
	}
}
