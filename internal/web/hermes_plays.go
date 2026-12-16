package web

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"mochil/internal/statefile"
)

// A play request is answered by the server without Hermes, so Hermes never sees it and would not list it when the chat
// is opened again. The exchange is kept here and put back into the chat at the place where it happened, with its cards,
// so a song can be played again later.

const maximumPlaysPerChat = 40

type hermesPlay struct {
	At     int64        `json:"at"`
	Before int          `json:"before"` // how many of Hermes's own messages came first
	User   string       `json:"user"`
	Reply  string       `json:"reply"`
	Cards  []hermesCard `json:"cards"`
}

type hermesPlayStore struct {
	mu    sync.Mutex
	path  string
	chats map[string][]hermesPlay
}

func newHermesPlayStore(path string) *hermesPlayStore {
	s := &hermesPlayStore{path: path, chats: map[string][]hermesPlay{}}
	if path != "" {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &s.chats)
		}
	}
	return s
}

func (s *hermesPlayStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	return statefile.WriteJSON(s.path, s.chats, statefile.WriteOptions{
		Prefix:   ".hermes-plays-*",
		FilePerm: 0o600,
	})
}

func (s *hermesPlayStore) add(chat string, play hermesPlay) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, existed := s.chats[chat]
	list := append(append([]hermesPlay(nil), previous...), play)
	if len(list) > maximumPlaysPerChat {
		list = list[len(list)-maximumPlaysPerChat:]
	}
	s.chats[chat] = list
	if err := s.saveLocked(); err != nil {
		if existed {
			s.chats[chat] = previous
		} else {
			delete(s.chats, chat)
		}
		return err
	}
	return nil
}

func (s *hermesPlayStore) forget(chat string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, ok := s.chats[chat]
	if !ok {
		return nil
	}
	delete(s.chats, chat)
	if err := s.saveLocked(); err != nil {
		s.chats[chat] = previous
		return err
	}
	return nil
}

// plays returns a copy of the exchanges saved for one chat.
func (s *hermesPlayStore) plays(chat string) []hermesPlay {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]hermesPlay(nil), s.chats[chat]...)
}

// restore puts back exchanges removed by forget when the upstream call that followed failed.
func (s *hermesPlayStore) restore(chat string, plays []hermesPlay) {
	if len(plays) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chats[chat] = plays
	_ = s.saveLocked()
}

// merge puts the saved play exchanges back among Hermes's own messages.
func (s *hermesPlayStore) merge(chat string, messages []hermesMessage) []hermesMessage {
	s.mu.Lock()
	plays := append([]hermesPlay(nil), s.chats[chat]...)
	s.mu.Unlock()
	if len(plays) == 0 {
		return messages
	}
	sort.SliceStable(plays, func(i, j int) bool { return plays[i].At < plays[j].At })
	out := append([]hermesMessage(nil), messages...)
	inserted := 0
	for _, play := range plays {
		at := play.Before + inserted
		if at > len(out) {
			at = len(out)
		}
		pair := []hermesMessage{{Role: "user", Text: play.User}, {Role: "assistant", Text: play.Reply, Cards: play.Cards}}
		out = append(out[:at], append(pair, out[at:]...)...)
		inserted += 2
	}
	return out
}

func (m *multiServer) hermesPlayStore() *hermesPlayStore {
	m.hermesPlaysOnce.Do(func() {
		path := ""
		if m.cfg.AudioState != "" {
			path = filepath.Join(filepath.Dir(m.cfg.AudioState), "hermes-plays.json")
		}
		m.hermesPlays = newHermesPlayStore(path)
	})
	return m.hermesPlays
}

// hermesMessageCount is how many messages Hermes lists for the chat now (best effort: 0 when it cannot be asked).
func (m *multiServer) hermesMessageCount(ctx context.Context, path string) int {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	response, err := hermesCall(ctx, m.hermesSettings(), "GET", path+"/messages", nil, "")
	if err != nil {
		return 0
	}
	defer response.Body.Close()
	var body struct {
		Data []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"data"`
	}
	if response.StatusCode != 200 || json.NewDecoder(io.LimitReader(response.Body, 16<<20)).Decode(&body) != nil {
		return 0
	}
	count := 0
	for _, item := range body.Data {
		if text, _ := item.Content.(string); (item.Role == "user" || item.Role == "assistant") && text != "" {
			count++
		}
	}
	return count
}
