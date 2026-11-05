package web

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"opdshelf/internal/narration"
)

func hermesSpeechCall(m *multiServer, path, key, contentType string, body []byte) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if key != "" {
		request.Header.Set("Authorization", "Bearer "+key)
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, request)
	return w
}

func TestHermesSpeechNeedsItsOwnKey(t *testing.T) {
	m := narrationServer(t, map[string]bool{"narration": true}, narration.Config{Python: fakeNarrationRuntime(t)})
	t.Cleanup(m.narration.Close)
	body := []byte(`{"model":"x","input":"Hello there.","voice":"alloy"}`)
	if got := hermesSpeechCall(m, "/v1/audio/speech", "anything", "application/json", body).Code; got != http.StatusNotFound {
		t.Fatalf("with no speech key set the route must not exist: %d", got)
	}
	m.cfg.Hermes.SpeechKey = "right-key"
	for _, key := range []string{"", "wrong-key"} {
		if got := hermesSpeechCall(m, "/v1/audio/speech", key, "application/json", body).Code; got != http.StatusUnauthorized {
			t.Fatalf("key %q must be refused: %d", key, got)
		}
	}
}

func TestHermesSpeechSpeaksInTheFormatAsked(t *testing.T) {
	m := narrationServer(t, map[string]bool{"narration": true}, narration.Config{Python: fakeNarrationRuntime(t)})
	t.Cleanup(m.narration.Close)
	m.cfg.Hermes.SpeechKey = "k"
	speak := func(extra string) *httptest.ResponseRecorder {
		return hermesSpeechCall(m, "/v1/audio/speech", "k", "application/json", []byte(`{"model":"tts-1","input":"The lantern swung.","voice":"alloy"`+extra+`}`))
	}
	wav := speak("")
	if wav.Code != http.StatusOK || wav.Header().Get("Content-Type") != "audio/wav" || !strings.HasPrefix(wav.Body.String(), "RIFF") {
		t.Fatalf("default is a WAV: %d %s", wav.Code, wav.Header().Get("Content-Type"))
	}
	pcm := speak(`,"response_format":"pcm"`)
	if pcm.Code != http.StatusOK || pcm.Header().Get("Content-Type") != "audio/pcm" || pcm.Body.Len() != wav.Body.Len()-44 {
		t.Fatalf("pcm is the WAV without its 44-byte header: %d %d vs %d", pcm.Code, pcm.Body.Len(), wav.Body.Len())
	}
	if got := speak(`,"response_format":"mp3"`).Header().Get("Content-Type"); got != "audio/mpeg" && got != "audio/wav" {
		t.Fatalf("mp3 asked: %s", got)
	}
	if got := hermesSpeechCall(m, "/v1/audio/speech", "k", "application/json", []byte(`{"input":""}`)).Code; got != http.StatusBadRequest {
		t.Fatalf("empty text: %d", got)
	}
}

func TestHermesSpeechVoiceNamesFallBackToTheDefault(t *testing.T) {
	m := narrationServer(t, map[string]bool{"narration": true}, narration.Config{Python: fakeNarrationRuntime(t)})
	t.Cleanup(m.narration.Close)
	want, _ := m.hermesSpeechVoice("cosette")
	if got, _ := m.hermesSpeechVoice("COSETTE"); got != want || want != "cosette" {
		t.Fatalf("a voice is found by name in any case: %q %q", got, want)
	}
	def, _, _ := m.narrationVoiceRef(m.narrationDefaultVoice())
	if got, _ := m.hermesSpeechVoice("alloy"); got != def {
		t.Fatalf("an unknown OpenAI voice name gets the default: %q vs %q", got, def)
	}
}

func TestHermesTranscriptionsWithoutRecognitionSaysSo(t *testing.T) {
	m := narrationServer(t, map[string]bool{"narration": true}, narration.Config{})
	m.cfg.Hermes.SpeechKey = "k"
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, _ := writer.CreateFormFile("file", "voice.wav")
	_, _ = part.Write([]byte("audio"))
	_ = writer.Close()
	w := hermesSpeechCall(m, "/v1/audio/transcriptions", "k", writer.FormDataContentType(), form.Bytes())
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("recognition is not installed: %d %s", w.Code, w.Body.String())
	}
	if got := hermesSpeechCall(m, "/v1/audio/transcriptions", "bad", writer.FormDataContentType(), form.Bytes()).Code; got != http.StatusUnauthorized {
		t.Fatalf("wrong key: %d", got)
	}
}
