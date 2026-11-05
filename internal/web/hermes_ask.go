package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"opdshelf/internal/appconfig"
)

var (
	errHermesUnreachable = errors.New("Hermes did not answer")
	errHermesFailed      = errors.New("Hermes could not answer")
)

// hermesAsk sends one question to Hermes and returns its whole answer. It starts no chat session and keeps no history,
// so helpers (polish a note, settle an ISBN) never show up among the person's chats. The caller owns the timeout.
func hermesAsk(ctx context.Context, settings appconfig.Hermes, system, user string) (string, error) {
	model := strings.TrimSpace(settings.Model)
	if model == "" {
		model = "hermes-agent"
	}
	request, _ := json.Marshal(map[string]any{"model": model, "stream": false, "messages": []map[string]string{
		{"role": "system", "content": system},
		{"role": "user", "content": user},
	}})
	response, err := hermesCall(ctx, settings, http.MethodPost, "/v1/chat/completions", request, "application/json")
	if err != nil {
		return "", errors.Join(errHermesUnreachable, err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	var answer struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if response.StatusCode != http.StatusOK || json.Unmarshal(raw, &answer) != nil || len(answer.Choices) == 0 {
		return "", errHermesFailed
	}
	return answer.Choices[0].Message.Content, nil
}

// Hermes runs one model at a time, and a small local model works through requests one after another, so helpers take
// turns: a second request would only queue behind the first and make both look stuck. A person is told it is busy;
// a background job waits its turn.
func (m *multiServer) tryHermesTurn() bool { return m.hermesTurn.TryLock() }
func (m *multiServer) endHermesTurn()      { m.hermesTurn.Unlock() }

func (m *multiServer) waitHermesTurn(ctx context.Context) bool {
	for !m.hermesTurn.TryLock() {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(500 * time.Millisecond):
		}
	}
	return true
}
