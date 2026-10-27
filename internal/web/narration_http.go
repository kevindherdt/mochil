package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"opdshelf/internal/narration"
)

// narrationVoices are the preset voices that ship with Pocket TTS.
var narrationVoices = []struct{ ID, Name string }{
	{"alba", "Alba"}, {"cosette", "Cosette"}, {"fantine", "Fantine"}, {"eponine", "Éponine"},
	{"azelma", "Azelma"}, {"jean", "Jean"}, {"marius", "Marius"}, {"javert", "Javert"},
}

const (
	defaultNarrationVoice = "alba"
	// A reader asks for a few sentences ahead; more than this waiting means a stuck client.
	narrationQueueLimit = 8
)

var narrationQueue = make(chan struct{}, narrationQueueLimit)

type narrationStatus struct {
	Available bool             `json:"available"`
	Loaded    bool             `json:"loaded"`
	Voice     string           `json:"voice"`
	Voices    []narrationVoice `json:"voices"`
}

type narrationVoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (m *multiServer) narrationAPI(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/api/narration/status" && r.Method == http.MethodGet:
		voices := make([]narrationVoice, 0, len(narrationVoices))
		for _, voice := range narrationVoices {
			voices = append(voices, narrationVoice{ID: voice.ID, Name: voice.Name})
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, narrationStatus{
			Available: m.narration != nil && m.narration.Available(),
			Loaded:    m.narration != nil && m.narration.Loaded(),
			Voice:     defaultNarrationVoice, Voices: voices,
		})
	case r.URL.Path == "/api/narration/speak" && r.Method == http.MethodPost:
		m.narrationSpeak(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (m *multiServer) narrationSpeak(w http.ResponseWriter, r *http.Request) {
	if m.narration == nil || !m.narration.Available() {
		http.Error(w, "Narration is not set up on this server.", http.StatusServiceUnavailable)
		return
	}
	var request struct {
		Text  string `json:"text"`
		Voice string `json:"voice"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Text == "" {
		http.Error(w, "Send the text to speak.", http.StatusBadRequest)
		return
	}
	voice := defaultNarrationVoice
	if request.Voice != "" {
		voice = ""
		for _, known := range narrationVoices {
			if known.ID == request.Voice {
				voice = known.ID
			}
		}
		if voice == "" {
			http.Error(w, "Unknown voice.", http.StatusBadRequest)
			return
		}
	}
	select {
	case narrationQueue <- struct{}{}:
		defer func() { <-narrationQueue }()
	default:
		http.Error(w, "Narration is busy.", http.StatusTooManyRequests)
		return
	}
	audio, err := m.narration.Speak(r.Context(), request.Text, voice)
	switch {
	case err == nil:
	case errors.Is(err, narration.ErrTooLong):
		http.Error(w, "That is too long to read in one go.", http.StatusRequestEntityTooLarge)
		return
	case errors.Is(err, narration.ErrUnavailable):
		http.Error(w, "Narration is not set up on this server.", http.StatusServiceUnavailable)
		return
	case r.Context().Err() != nil:
		return
	default:
		m.root.log.Warn("narration failed", "error", err)
		http.Error(w, "Narration failed.", http.StatusBadGateway)
		return
	}
	wav := audio.WAV()
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Content-Length", strconv.Itoa(len(wav)))
	w.Header().Set("X-Audio-Seconds", strconv.FormatFloat(audio.Seconds(), 'f', 2, 64))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(wav)
}
