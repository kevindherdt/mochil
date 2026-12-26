package jellyfinsource

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"mochil/internal/video"
)

// ErrInvalidSubtitleWindow rejects malformed or out-of-bounds window query
// values before any Jellyfin or ffmpeg work starts.
var ErrInvalidSubtitleWindow = errors.New("invalid subtitle window")

const (
	subtitleWindowSeconds      = int(video.SubtitleWindowSize / time.Second)
	maximumSubtitleWindowStart = 7 * 24 * 60 * 60
)

// SubtitleWindow is one aligned, fixed-size window on the whole video's
// timeline, in seconds. Clients ask for the window at the playhead; the server
// snaps a sub-range inside one window onto that window so requests share cache.
type SubtitleWindow struct {
	Start int
	End   int
}

func parseWindowSeconds(raw string) (int, bool) {
	if raw == "" {
		return 0, false
	}
	for index := 0; index < len(raw); index++ {
		if raw[index] < '0' || raw[index] > '9' {
			return 0, false
		}
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 || value > maximumSubtitleWindowStart {
		return 0, false
	}
	return value, true
}

// ParseSubtitleWindow parses the optional window_start/window_end query values.
// Both empty means a legacy whole-file request (nil window, nil error). A
// non-empty pair must be non-negative whole seconds inside one fixed aligned
// window and no longer than SubtitleWindowSize, and is snapped to that aligned
// window.
func ParseSubtitleWindow(startRaw, endRaw string) (*SubtitleWindow, error) {
	startRaw = strings.TrimSpace(startRaw)
	endRaw = strings.TrimSpace(endRaw)
	if startRaw == "" && endRaw == "" {
		return nil, nil
	}
	if startRaw == "" || endRaw == "" {
		return nil, ErrInvalidSubtitleWindow
	}
	start, startOK := parseWindowSeconds(startRaw)
	end, endOK := parseWindowSeconds(endRaw)
	if !startOK || !endOK {
		return nil, ErrInvalidSubtitleWindow
	}
	return canonicalizeSubtitleWindow(SubtitleWindow{Start: start, End: end})
}

func canonicalizeSubtitleWindow(window SubtitleWindow) (*SubtitleWindow, error) {
	if window.Start < 0 || window.End <= window.Start || window.End-window.Start > subtitleWindowSeconds {
		return nil, ErrInvalidSubtitleWindow
	}
	if window.Start/subtitleWindowSeconds != (window.End-1)/subtitleWindowSeconds {
		return nil, ErrInvalidSubtitleWindow
	}
	alignedStart := (window.Start / subtitleWindowSeconds) * subtitleWindowSeconds
	return &SubtitleWindow{Start: alignedStart, End: alignedStart + subtitleWindowSeconds}, nil
}

func subtitleWindowExtractionKey(baseKey string, window SubtitleWindow) string {
	return baseKey + "\x00window\x00" + strconv.Itoa(window.Start) + "\x00" + strconv.Itoa(window.End)
}

func emitSubtitleBytes(emit func([]byte) error, data []byte) error {
	if emit == nil {
		return nil
	}
	return emit(data)
}

// StreamSubtitleForSource answers a windowed subtitle request, streaming the
// WebVTT bytes to emit as ffmpeg writes them. Complete cached subtitles and
// external Jellyfin tracks are answered whole from their existing paths.
func (s *Service) StreamSubtitleForSource(ctx context.Context, account, libraryID, itemID, sourceID string, index int, window *SubtitleWindow, emit func([]byte) error) error {
	if window == nil {
		data, err := s.SubtitleForSource(ctx, account, libraryID, itemID, sourceID, index)
		if err != nil {
			return err
		}
		return emitSubtitleBytes(emit, data)
	}
	canonicalWindow, err := canonicalizeSubtitleWindow(*window)
	if err != nil {
		return err
	}
	window = canonicalWindow
	if err := ctx.Err(); err != nil {
		return ErrBadResponse
	}
	connection, library, ok := s.resolveLibrary(account, libraryID)
	if !ok {
		return ErrNotFound
	}
	itemID = strings.TrimSpace(itemID)
	sourceID = strings.TrimSpace(sourceID)
	if !validIdentifier(itemID) || len(sourceID) > 512 || index < 0 || index > 1_000_000 {
		return ErrNotFound
	}
	if err := s.ensureUsableConnection(account, connection); err != nil {
		return err
	}
	requestCtx, cancel := context.WithTimeout(ctx, s.subtitleRequestTimeout())
	defer cancel()
	preferredSourceID, playSessionID := s.cachedPlaybackInfo(account, connection, library.ID, itemID, sourceID)
	entry, err := s.subtitleSourceForItem(requestCtx, account, connection, itemID, preferredSourceID)
	if err != nil {
		return err
	}
	mediaSourceID := entry.mediaSourceID
	track, known := entry.tracks[index]
	cacheKey := subtitleExtractionKey(connection.ID, itemID, mediaSourceID, entry.etag, index)
	if data, hit := s.cachedSubtitleExtraction(cacheKey); hit {
		return emitSubtitleBytes(emit, data)
	}
	if !known || !track.embeddedOnly() {
		data, subtitleErr := s.jellyfinSubtitle(requestCtx, account, connection, itemID, mediaSourceID, index)
		if subtitleErr == nil {
			return emitSubtitleBytes(emit, data)
		}
		if !errors.Is(subtitleErr, ErrNotFound) {
			return subtitleErr
		}
	}
	if !known {
		track, known, err = s.playbackInfoSubtitleTrack(requestCtx, account, connection, itemID, mediaSourceID, index)
		if err != nil {
			return err
		}
	}
	if !known || !track.text() {
		return ErrNotFound
	}
	windowKey := subtitleWindowExtractionKey(cacheKey, *window)
	if data, hit := s.cachedSubtitleExtraction(windowKey); hit {
		return emitSubtitleBytes(emit, data)
	}
	return s.streamWindowExtraction(ctx, account, connection, itemID, mediaSourceID, playSessionID, index, *window, windowKey, emit)
}

type subtitleWindowCall struct {
	done     chan struct{}
	notify   chan struct{}
	cancel   context.CancelFunc
	waiters  int
	finished bool
	data     []byte
	err      error
}

func (s *Service) streamWindowExtraction(ctx context.Context, account string, connection Connection, itemID, mediaSourceID, playSessionID string, index int, window SubtitleWindow, windowKey string, emit func([]byte) error) error {
	s.subtitleExtractMu.Lock()
	if s.subtitleWindowInflight == nil {
		s.subtitleWindowInflight = map[string]*subtitleWindowCall{}
	}
	call, exists := s.subtitleWindowInflight[windowKey]
	if !exists {
		extractCtx, cancel := context.WithTimeout(context.Background(), s.subtitleExtractDuration())
		call = &subtitleWindowCall{
			done:    make(chan struct{}),
			notify:  make(chan struct{}),
			cancel:  cancel,
			waiters: 1,
		}
		s.subtitleWindowInflight[windowKey] = call
		s.subtitleExtractMu.Unlock()
		go s.runSubtitleWindowCall(extractCtx, cancel, call, account, connection, itemID, mediaSourceID, playSessionID, index, window, windowKey)
	} else {
		call.waiters++
		s.subtitleExtractMu.Unlock()
	}
	defer func() {
		s.subtitleExtractMu.Lock()
		call.waiters--
		if call.waiters <= 0 && !call.finished {
			if s.subtitleWindowInflight[windowKey] == call {
				delete(s.subtitleWindowInflight, windowKey)
			}
			call.cancel()
		}
		s.subtitleExtractMu.Unlock()
	}()

	offset := 0
	for {
		s.subtitleExtractMu.Lock()
		available := call.data
		finished := call.finished
		callErr := call.err
		notify := call.notify
		if len(available) > offset {
			chunk := append([]byte(nil), available[offset:]...)
			offset = len(available)
			s.subtitleExtractMu.Unlock()
			if err := emitSubtitleBytes(emit, chunk); err != nil {
				return err
			}
			continue
		}
		if finished {
			s.subtitleExtractMu.Unlock()
			if callErr != nil {
				return callErr
			}
			return nil
		}
		s.subtitleExtractMu.Unlock()
		select {
		case <-notify:
		case <-call.done:
		case <-ctx.Done():
			return ErrBadResponse
		}
	}
}

func (s *Service) runSubtitleWindowCall(extractCtx context.Context, cancel context.CancelFunc, call *subtitleWindowCall, account string, connection Connection, itemID, mediaSourceID, playSessionID string, index int, window SubtitleWindow, windowKey string) {
	defer cancel()
	onChunk := func(chunk []byte) error {
		if len(chunk) == 0 {
			return nil
		}
		s.subtitleExtractMu.Lock()
		if len(call.data)+len(chunk) > maximumExtractedSubtitleBytes {
			s.subtitleExtractMu.Unlock()
			return errors.New("subtitle output exceeded limit")
		}
		call.data = append(call.data, chunk...)
		close(call.notify)
		call.notify = make(chan struct{})
		s.subtitleExtractMu.Unlock()
		return nil
	}
	data, err := s.runSubtitleWindowExtraction(extractCtx, account, connection, itemID, mediaSourceID, playSessionID, index, window, onChunk)
	s.subtitleExtractMu.Lock()
	_, connectionExists := s.store.Get(account, connection.ID)
	if err == nil && connectionExists {
		s.storeSubtitleExtractionLocked(windowKey, data)
		s.storeSubtitleExtractionDiskLocked(windowKey, data)
	}
	if len(data) > 0 {
		call.data = append([]byte(nil), data...)
	}
	call.err = err
	call.finished = true
	if s.subtitleWindowInflight[windowKey] == call {
		delete(s.subtitleWindowInflight, windowKey)
	}
	close(call.done)
	s.subtitleExtractMu.Unlock()
}

func (s *Service) runSubtitleWindowExtraction(ctx context.Context, account string, connection Connection, itemID, mediaSourceID, playSessionID string, index int, window SubtitleWindow, onChunk func([]byte) error) ([]byte, error) {
	extractor, ok := s.videoSubtitleExtractor().(video.RemoteSubtitleWindowExtractor)
	if !ok {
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
	data, err := extractor.ExtractWindow(ctx, proxy.URL(), index,
		time.Duration(window.Start)*time.Second, time.Duration(window.End)*time.Second, onChunk)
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
