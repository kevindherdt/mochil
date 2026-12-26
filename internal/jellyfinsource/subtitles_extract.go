package jellyfinsource

import (
	"bytes"
	"context"
	"strconv"
	"time"
)

const (
	maximumSubtitleExtractionEntries     = 1024
	maximumSubtitleExtractionCacheBytes  = 16 << 20
	maximumExtractedSubtitleBytes        = 16 << 20
	maximumConcurrentSubtitleExtractions = 2
	defaultSubtitleExtractTimeout        = 120 * time.Second
)

type subtitleCacheEntry struct {
	data []byte
}

type subtitleExtractionCall struct {
	done chan struct{}
	data []byte
	err  error
}

func (s *Service) subtitleExtractDuration() time.Duration {
	if s.subtitleExtractTimeout > 0 {
		return s.subtitleExtractTimeout
	}
	return defaultSubtitleExtractTimeout
}

func subtitleExtractionKey(connectionID, itemID, mediaSourceID, etag string, index int) string {
	return connectionID + "\x00" + itemID + "\x00" + mediaSourceID + "\x00" +
		strconv.Itoa(index) + "\x00" + etag
}

func removeSubtitleOrderKey(order []string, key string) []string {
	for index, existing := range order {
		if existing == key {
			return append(order[:index], order[index+1:]...)
		}
	}
	return order
}

func (s *Service) cachedSubtitleExtraction(key string) ([]byte, bool) {
	s.subtitleExtractMu.Lock()
	defer s.subtitleExtractMu.Unlock()
	if entry, ok := s.subtitleExtractCache[key]; ok {
		s.subtitleExtractOrder = removeSubtitleOrderKey(s.subtitleExtractOrder, key)
		s.subtitleExtractOrder = append(s.subtitleExtractOrder, key)
		return append([]byte(nil), entry.data...), true
	}
	if data, ok := s.readSubtitleExtractionDisk(key); ok {
		s.storeSubtitleExtractionLocked(key, data)
		return append([]byte(nil), data...), true
	}
	return nil, false
}

// storeSubtitleExtractionLocked inserts one WebVTT result into the in-memory
// cache and evicts the oldest entries until both the entry and byte bounds
// hold. The caller must hold subtitleExtractMu.
func (s *Service) storeSubtitleExtractionLocked(key string, data []byte) {
	if len(data) > maximumSubtitleExtractionCacheBytes {
		return
	}
	if s.subtitleExtractCache == nil {
		s.subtitleExtractCache = map[string]subtitleCacheEntry{}
	}
	if existing, ok := s.subtitleExtractCache[key]; ok {
		s.subtitleExtractBytes -= len(existing.data)
		s.subtitleExtractOrder = removeSubtitleOrderKey(s.subtitleExtractOrder, key)
		delete(s.subtitleExtractCache, key)
	}
	copyData := append([]byte(nil), data...)
	s.subtitleExtractCache[key] = subtitleCacheEntry{data: copyData}
	s.subtitleExtractOrder = append(s.subtitleExtractOrder, key)
	s.subtitleExtractBytes += len(copyData)
	for len(s.subtitleExtractOrder) > maximumSubtitleExtractionEntries || s.subtitleExtractBytes > maximumSubtitleExtractionCacheBytes {
		if len(s.subtitleExtractOrder) == 0 {
			break
		}
		oldest := s.subtitleExtractOrder[0]
		s.subtitleExtractOrder = s.subtitleExtractOrder[1:]
		if entry, ok := s.subtitleExtractCache[oldest]; ok {
			s.subtitleExtractBytes -= len(entry.data)
			delete(s.subtitleExtractCache, oldest)
		}
	}
}

func (s *Service) extractSubtitle(ctx context.Context, account string, connection Connection, itemID, mediaSourceID, playSessionID string, index int, cacheKey string) ([]byte, error) {
	s.subtitleExtractMu.Lock()
	if entry, ok := s.subtitleExtractCache[cacheKey]; ok {
		s.subtitleExtractOrder = removeSubtitleOrderKey(s.subtitleExtractOrder, cacheKey)
		s.subtitleExtractOrder = append(s.subtitleExtractOrder, cacheKey)
		data := append([]byte(nil), entry.data...)
		s.subtitleExtractMu.Unlock()
		return data, nil
	}
	if call, ok := s.subtitleInflight[cacheKey]; ok {
		s.subtitleExtractMu.Unlock()
		select {
		case <-call.done:
			if call.err != nil {
				return nil, call.err
			}
			return append([]byte(nil), call.data...), nil
		case <-ctx.Done():
			return nil, ErrBadResponse
		}
	}
	if data, ok := s.readSubtitleExtractionDisk(cacheKey); ok {
		s.storeSubtitleExtractionLocked(cacheKey, data)
		s.subtitleExtractMu.Unlock()
		return append([]byte(nil), data...), nil
	}
	if s.subtitleInflight == nil {
		s.subtitleInflight = map[string]*subtitleExtractionCall{}
	}
	call := &subtitleExtractionCall{done: make(chan struct{})}
	s.subtitleInflight[cacheKey] = call
	s.subtitleExtractMu.Unlock()

	// The extraction runs in its own goroutine on a background context bounded
	// by the configured extract timeout: a client leaving only stops that
	// caller waiting, never the ffmpeg pass, and the finished result is cached
	// for the next request.
	go func() {
		extractCtx, cancel := context.WithTimeout(context.Background(), s.subtitleExtractDuration())
		defer cancel()
		data, err := s.runSubtitleExtraction(extractCtx, account, connection, itemID, mediaSourceID, playSessionID, index)
		s.subtitleExtractMu.Lock()
		// Checked under the cache lock so a concurrent Remove either deletes the finished file afterwards or sees
		// the connection gone here and never re-creates it.
		_, connectionExists := s.store.Get(account, connection.ID)
		if err == nil && len(data) > 0 && connectionExists {
			s.storeSubtitleExtractionLocked(cacheKey, data)
			s.storeSubtitleExtractionDiskLocked(cacheKey, data)
		}
		if s.subtitleInflight[cacheKey] == call {
			delete(s.subtitleInflight, cacheKey)
		}
		call.data, call.err = data, err
		close(call.done)
		s.subtitleExtractMu.Unlock()
	}()

	select {
	case <-call.done:
		if call.err != nil {
			return nil, call.err
		}
		return append([]byte(nil), call.data...), nil
	case <-ctx.Done():
		return nil, ErrBadResponse
	}
}

func (s *Service) runSubtitleExtraction(ctx context.Context, account string, connection Connection, itemID, mediaSourceID, playSessionID string, index int) ([]byte, error) {
	extractor := s.videoSubtitleExtractor()
	if extractor == nil {
		return nil, ErrBadResponse
	}
	slots := s.subtitleSlots
	if slots == nil {
		slots = make(chan struct{}, maximumConcurrentSubtitleExtractions)
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return nil, ErrBadResponse
	}
	if err := s.preflightDirectStream(ctx, connection, itemID, mediaSourceID, playSessionID); err != nil {
		return nil, s.recordCatalogueFailure(account, connection.ID, err)
	}
	proxy, err := s.startDirectStreamProxy(account, connection, itemID, mediaSourceID, playSessionID)
	if err != nil {
		return nil, ErrBadResponse
	}
	defer proxy.Close()
	data, err := extractor.Extract(ctx, proxy.URL(), index)
	if err != nil {
		if proxy.AuthFailed() {
			_ = s.store.SetNeedsReauth(account, connection.ID, true)
			s.discardConnectionPlaybacks(account, connection.ID)
			return nil, ErrReauth
		}
		return nil, ErrBadResponse
	}
	if len(data) == 0 || len(data) > maximumExtractedSubtitleBytes {
		return nil, ErrBadResponse
	}
	if !bytes.HasPrefix(bytes.TrimLeft(data, "\ufeff \t\r\n"), []byte("WEBVTT")) {
		return nil, ErrBadResponse
	}
	return data, nil
}

func (s *Service) clearSubtitleExtractions() {
	s.subtitleExtractMu.Lock()
	for key, call := range s.subtitleWindowInflight {
		if call.cancel != nil {
			call.cancel()
		}
		delete(s.subtitleWindowInflight, key)
	}
	s.subtitleExtractCache = map[string]subtitleCacheEntry{}
	s.subtitleExtractOrder = nil
	s.subtitleExtractBytes = 0
	s.subtitleExtractMu.Unlock()
}

func (s *Service) subtitleExtractionCacheSize() (int, int) {
	s.subtitleExtractMu.Lock()
	defer s.subtitleExtractMu.Unlock()
	return len(s.subtitleExtractCache), s.subtitleExtractBytes
}
