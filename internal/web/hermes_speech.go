package web

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"opdshelf/internal/narration"
)

// Hermes can use any server that speaks the OpenAI audio format for its voice and its speech recognition. These two
// routes let it use the voice and the recognizer this server already has, so nothing new runs for speech.
// They are separate from the signed-in session: only the speech key from the settings opens them.

func isHermesSpeechPath(path string) bool {
	return path == "/v1/audio/speech" || path == "/v1/audio/transcriptions"
}

// hermesSpeechAuthorized answers for a missing or wrong key and reports whether the call may go on.
func (m *multiServer) hermesSpeechAuthorized(w http.ResponseWriter, r *http.Request) bool {
	want := m.hermesSettings().SpeechKey
	if want == "" || m.narration == nil {
		http.NotFound(w, r)
		return false
	}
	given := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if subtle.ConstantTimeCompare([]byte(given), []byte(want)) != 1 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="speech"`)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]string{"message": "The speech key is wrong.", "type": "invalid_request_error"}})
		return false
	}
	return true
}

func hermesSpeechError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"message": message, "type": "invalid_request_error"}})
}

func (m *multiServer) apiHermesSpeech(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !m.hermesSpeechAuthorized(w, r) {
		return
	}
	if r.URL.Path == "/v1/audio/speech" {
		m.hermesSpeak(w, r)
		return
	}
	m.hermesTranscribe(w, r)
}

// hermesSpeechVoice picks one of our voices by id or name. The OpenAI names (alloy, nova, ...) have no match here,
// so they get the default voice instead of an error.
func (m *multiServer) hermesSpeechVoice(requested string) (key, language string) {
	requested = strings.TrimSpace(requested)
	for _, voice := range m.narrationVoiceList() {
		if requested != "" && (strings.EqualFold(voice.ID, requested) || strings.EqualFold(voice.Name, requested)) {
			if key, language, ok := m.narrationVoiceRef(voice.ID); ok {
				return key, language
			}
		}
	}
	key, language, _ = m.narrationVoiceRef(m.narrationDefaultVoice())
	return key, language
}

func (m *multiServer) hermesSpeak(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Input  string `json:"input"`
		Voice  string `json:"voice"`
		Format string `json:"response_format"`
	}
	limitRequestBody(w, r, 64<<10, smallBodyBudget)
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || strings.TrimSpace(request.Input) == "" {
		hermesSpeechError(w, http.StatusBadRequest, "Send the text to speak in input.")
		return
	}
	key, language := m.hermesSpeechVoice(request.Voice)
	if key == "" {
		hermesSpeechError(w, http.StatusServiceUnavailable, "Narration has no voice to use.")
		return
	}
	if !m.narrationAcquire(w) {
		return
	}
	defer m.narrationRelease()
	audio, err := m.narration.Speak(r.Context(), request.Input, key, language)
	if !m.narrationFailed(w, r, err) {
		return
	}
	body, contentType := hermesSpeechFormat(r.Context(), audio, strings.ToLower(request.Format))
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

// hermesSpeechFormat gives the audio in the format asked for. WAV is what the voice makes; raw pcm is the same
// samples without the header; the compressed ones go through ffmpeg when it is there, and WAV is the fallback.
func hermesSpeechFormat(ctx context.Context, audio narration.Audio, format string) ([]byte, string) {
	wav := audio.WAV()
	switch format {
	case "pcm":
		return audio.PCM, "audio/pcm"
	case "mp3", "opus", "aac", "flac":
		args := map[string][]string{
			"mp3":  {"-f", "mp3", "-c:a", "libmp3lame", "-q:a", "4"},
			"opus": {"-f", "ogg", "-c:a", "libopus", "-b:a", "48k"},
			"aac":  {"-f", "adts", "-c:a", "aac", "-b:a", "96k"},
			"flac": {"-f", "flac"},
		}[format]
		types := map[string]string{"mp3": "audio/mpeg", "opus": "audio/ogg", "aac": "audio/aac", "flac": "audio/flac"}
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, "ffmpeg", append([]string{"-v", "error", "-nostdin", "-f", "wav", "-i", "pipe:0"}, append(args, "pipe:1")...)...)
		command.Stdin = bytes.NewReader(wav)
		if out, err := command.Output(); err == nil && len(out) > 0 {
			return out, types[format]
		}
	}
	return wav, "audio/wav"
}

func (m *multiServer) hermesTranscribe(w http.ResponseWriter, r *http.Request) {
	if !m.narration.CanTranscribe() {
		hermesSpeechError(w, http.StatusServiceUnavailable, "Speech recognition is not set up on this server.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, narration.MaxTranscribeBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		hermesSpeechError(w, http.StatusBadRequest, "Send the recording as a multipart form with a file field.")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		hermesSpeechError(w, http.StatusBadRequest, "Send the recording in the file field.")
		return
	}
	defer file.Close()
	recording, err := io.ReadAll(io.LimitReader(file, narration.MaxTranscribeBytes+1))
	if err != nil || len(recording) == 0 || len(recording) > narration.MaxTranscribeBytes {
		hermesSpeechError(w, http.StatusBadRequest, "The recording is empty or too long.")
		return
	}
	select {
	case transcribeGate <- struct{}{}:
		defer func() { <-transcribeGate }()
	case <-r.Context().Done():
		return
	}
	text, err := m.narration.Transcribe(r.Context(), recording)
	switch {
	case errors.Is(err, narration.ErrNoSpeech):
		text = ""
	case err != nil:
		hermesSpeechError(w, http.StatusBadGateway, "Could not understand the recording.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if strings.EqualFold(r.FormValue("response_format"), "text") {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, text)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"text": text})
}
