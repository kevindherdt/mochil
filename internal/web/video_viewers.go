package web

import (
	"sync"
	"time"
)

// videoViewers notices who recently fetched an HLS stream for a key, so a stop
// request from one player cannot cancel an encode another account is watching.
// One encoder serves every viewer of the same episode, and the passive idle
// timeout already finishes a job nobody is fetching.
type videoViewers struct {
	mu   sync.Mutex
	last map[string]videoViewerSeen
}

type videoViewerSeen struct {
	viewer string
	at     time.Time
}

// videoViewerWindow is how recently another viewer must have fetched for the
// stream to count as shared.
const videoViewerWindow = 30 * time.Second

func (v *videoViewers) observe(key, viewer string) {
	if key == "" || viewer == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.last == nil {
		v.last = make(map[string]videoViewerSeen)
	}
	v.last[key] = videoViewerSeen{viewer: viewer, at: time.Now()}
}

// remembered reports whether a viewer other than this one fetched the key
// recently, in which case stopping the encoder would interrupt them.
func (v *videoViewers) remembered(key, viewer string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	seen, ok := v.last[key]
	if !ok {
		return false
	}
	if time.Since(seen.at) > videoViewerWindow {
		return false
	}
	return seen.viewer != viewer
}
