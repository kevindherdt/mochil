package jellyfinsource

import (
	"context"
	"sync"
)

const (
	// maximumCatalogueConcurrency bounds simultaneous catalogue JSON calls
	// against one connection. Progress writes, subtitles and artwork have
	// their own bounds; this keeps a burst of library pages from queueing an
	// unbounded number of requests behind a slow Jellyfin server.
	maximumCatalogueConcurrency = 8
	// maximumArtworkConcurrency bounds simultaneous poster/backdrop fetches
	// against one connection so a grid of cards cannot open hundreds of
	// upstream image streams at once.
	maximumArtworkConcurrency = 8
	// maximumDirectStreamsPerConnection bounds simultaneous direct-stream
	// proxied file responses for one connection.
	maximumDirectStreamsPerConnection = 4
)

type limiterEntry struct {
	tokens chan struct{}
	refs   int
}

// keyedLimiter is a small per-key counting semaphore. Entries are removed when
// no caller holds or waits on them, so account and connection churn cannot
// grow the map without bound.
type keyedLimiter struct {
	mu      sync.Mutex
	limit   int
	entries map[string]*limiterEntry
}

func (l *keyedLimiter) acquire(ctx context.Context, key string, limit int) (func(), error) {
	l.mu.Lock()
	if l.entries == nil {
		l.entries = map[string]*limiterEntry{}
	}
	if l.limit <= 0 {
		l.limit = limit
	}
	entry := l.entries[key]
	if entry == nil {
		entry = &limiterEntry{tokens: make(chan struct{}, l.limit)}
		l.entries[key] = entry
	}
	entry.refs++
	l.mu.Unlock()

	select {
	case entry.tokens <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() {
				<-entry.tokens
				l.releaseRef(key, entry)
			})
		}, nil
	case <-ctx.Done():
		l.releaseRef(key, entry)
		return nil, ErrBadResponse
	}
}

func (l *keyedLimiter) releaseRef(key string, entry *limiterEntry) {
	l.mu.Lock()
	entry.refs--
	if entry.refs <= 0 && l.entries[key] == entry {
		delete(l.entries, key)
	}
	l.mu.Unlock()
}

func (s *Service) catalogueJSON(ctx context.Context, account, connectionID, base, deviceID, token, method, pathAndQuery string) ([]byte, error) {
	release, err := s.catalogueLimiter.acquire(ctx, unreachableKey(account, connectionID), maximumCatalogueConcurrency)
	if err != nil {
		return nil, err
	}
	defer release()
	return s.client.authorizedJSON(ctx, base, deviceID, token, method, pathAndQuery)
}

func (s *Service) catalogueJSONStatus(ctx context.Context, account, connectionID, base, deviceID, token, method, pathAndQuery string) (int, []byte, error) {
	release, err := s.catalogueLimiter.acquire(ctx, unreachableKey(account, connectionID), maximumCatalogueConcurrency)
	if err != nil {
		return 0, nil, err
	}
	defer release()
	return s.client.authorizedJSONStatus(ctx, base, deviceID, token, method, pathAndQuery)
}

func (s *Service) reserveDirectStream(account, connectionID string) (func(), error) {
	key := unreachableKey(account, connectionID)
	s.directMu.Lock()
	defer s.directMu.Unlock()
	if s.directStreams == nil {
		s.directStreams = map[string]int{}
	}
	if s.directStreams[key] >= maximumDirectStreamsPerConnection {
		return nil, ErrTooManyStreams
	}
	s.directStreams[key]++
	var once sync.Once
	return func() {
		once.Do(func() {
			s.directMu.Lock()
			if s.directStreams[key] <= 1 {
				delete(s.directStreams, key)
			} else {
				s.directStreams[key]--
			}
			s.directMu.Unlock()
		})
	}, nil
}
