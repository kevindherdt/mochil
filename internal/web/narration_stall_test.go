package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mochil/internal/narration"
)

// A client that stops reading a narration response must not hold a global narration queue slot forever: the
// guarded write times out, the handler returns and defer narrationRelease releases the slot.
func TestNarrationSpeakAndStreamGuardStalledClients(t *testing.T) {
	previousTimeout, previousRefresh := writeStallTimeout, writeStallRefresh
	writeStallTimeout, writeStallRefresh = 100*time.Millisecond, 10*time.Millisecond
	defer func() { writeStallTimeout, writeStallRefresh = previousTimeout, previousRefresh }()

	m := narrationServer(t, map[string]bool{"narration": true}, narration.Config{Python: fakeNarrationRuntime(t)})
	t.Cleanup(m.narration.Close)

	for _, test := range []struct {
		name string
		path string
		call func(http.ResponseWriter, *http.Request)
	}{
		{"speak", "/api/narration/speak", m.narrationSpeak},
		{"stream", "/api/narration/stream", m.narrationStream},
	} {
		t.Run(test.name, func(t *testing.T) {
			writer := newStallingResponseWriter()
			t.Cleanup(writer.release)
			request := httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(`{"text":"The lantern swung.","voice":"cosette"}`))
			finished := make(chan struct{})
			go func() {
				test.call(writer, request)
				close(finished)
			}()
			select {
			case <-finished:
			case <-time.After(5 * time.Second):
				writer.release()
				<-finished
				t.Fatal("handler stayed blocked on a stalled narration client")
			}
			if got := len(narrationQueue); got != 0 {
				t.Fatalf("narration queue still holds %d slot(s) after the stalled client was dropped", got)
			}
		})
	}
}

// The saved voice sample can be up to 12 MiB; http.ServeFile must stream it through the guard so a
// stalled client does not pin the handler goroutine and file descriptor forever.
func TestNarrationSampleGuardStalledClient(t *testing.T) {
	previousTimeout, previousRefresh := writeStallTimeout, writeStallRefresh
	writeStallTimeout, writeStallRefresh = 100*time.Millisecond, 10*time.Millisecond
	defer func() { writeStallTimeout, writeStallRefresh = previousTimeout, previousRefresh }()

	fakeFFmpeg(t)
	m := narrationServer(t, map[string]bool{"narration": true}, narration.Config{Python: fakeNarrationRuntime(t)})
	t.Cleanup(m.narration.Close)

	body, contentType := upload(t, "Amelia Tyler", "english")
	create := httptest.NewRequest(http.MethodPost, "/api/narration/voices", body)
	create.Header.Set("Content-Type", contentType)
	created := httptest.NewRecorder()
	m.ServeHTTP(created, create)
	var voice narrationVoice
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &voice) != nil {
		t.Fatalf("create voice: %d %s", created.Code, created.Body.String())
	}

	writer := newStallingResponseWriter()
	t.Cleanup(writer.release)
	request := httptest.NewRequest(http.MethodGet, "/api/narration/voices/"+voice.ID+"/sample", nil)
	finished := make(chan struct{})
	go func() {
		m.narrationVoice(writer, request, voice.ID+"/sample")
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		writer.release()
		<-finished
		t.Fatal("narration sample handler stayed blocked on a stalled client")
	}
	writer.mu.Lock()
	deadline := writer.deadline
	writer.mu.Unlock()
	if deadline.IsZero() {
		t.Fatal("narration sample write never armed the stall deadline")
	}
}
