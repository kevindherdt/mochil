package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	subtitleItemCacheTTL       = 5 * time.Minute
	maximumSubtitleItemEntries = 2048
)

type subtitleTrackInfo struct {
	codec                  string
	deliveryMethod         string
	isTextSubtitleStream   *bool
	supportsExternalStream *bool
}

func (t subtitleTrackInfo) text() bool {
	if t.isTextSubtitleStream != nil && !*t.isTextSubtitleStream {
		return false
	}
	return isTextSubtitleCodec(t.codec)
}

func (t subtitleTrackInfo) embeddedOnly() bool {
	if strings.EqualFold(strings.TrimSpace(t.deliveryMethod), "embed") {
		return true
	}
	if t.supportsExternalStream != nil && !*t.supportsExternalStream {
		return true
	}
	return false
}

func isTextSubtitleCodec(codec string) bool {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "ass", "ssa", "subrip", "srt", "mov_text", "webvtt", "vtt":
		return true
	default:
		return false
	}
}

type subtitleItemEntry struct {
	mediaSourceID string
	etag          string
	tracks        map[int]subtitleTrackInfo
	expires       time.Time
}

func subtitleTracksForSource(source mediaSourceDTO) map[int]subtitleTrackInfo {
	tracks := map[int]subtitleTrackInfo{}
	for _, stream := range source.MediaStreams {
		if !strings.EqualFold(strings.TrimSpace(stream.Type), "subtitle") {
			continue
		}
		info := subtitleTrackInfo{
			codec:          strings.TrimSpace(stream.Codec),
			deliveryMethod: strings.TrimSpace(stream.DeliveryMethod),
		}
		if stream.IsTextSubtitleStream != nil {
			value := *stream.IsTextSubtitleStream
			info.isTextSubtitleStream = &value
		}
		if stream.SupportsExternalStream != nil {
			value := *stream.SupportsExternalStream
			info.supportsExternalStream = &value
		}
		tracks[stream.Index] = info
	}
	return tracks
}

// Subtitle serves one text subtitle as WebVTT using the legacy behaviour for
// callers (the Android app) that do not name a version. External subtitles keep
// coming from Jellyfin's own Stream.vtt endpoint. When that endpoint cannot
// serve an embedded track (404, or the MediaSource marks it DeliveryMethod
// Embed / SupportsExternalStream false), Mochil extracts the text stream itself
// from the direct stream via the loopback proxy and caches the WebVTT in memory
// and on disk.
func (s *Service) Subtitle(ctx context.Context, account, libraryID, itemID string, index int) ([]byte, error) {
	return s.SubtitleForSource(ctx, account, libraryID, itemID, "", index)
}

// SubtitleForSource serves the track from the chosen Jellyfin MediaSource
// version. An empty sourceID keeps the legacy guess from recent playback or the
// first MediaSource.
func (s *Service) SubtitleForSource(ctx context.Context, account, libraryID, itemID, sourceID string, index int) ([]byte, error) {
	connection, library, ok := s.resolveLibrary(account, libraryID)
	if !ok {
		return nil, ErrNotFound
	}
	itemID = strings.TrimSpace(itemID)
	sourceID = strings.TrimSpace(sourceID)
	if !validIdentifier(itemID) || len(sourceID) > 512 || index < 0 || index > 1_000_000 {
		return nil, ErrNotFound
	}
	if err := s.ensureUsableConnection(account, connection); err != nil {
		return nil, err
	}
	requestCtx, cancel := context.WithTimeout(ctx, s.subtitleRequestTimeout())
	defer cancel()
	preferredSourceID, playSessionID := s.cachedPlaybackInfo(account, connection, library.ID, itemID, sourceID)
	entry, err := s.subtitleSourceForItem(requestCtx, account, connection, itemID, preferredSourceID)
	if err != nil {
		return nil, err
	}
	mediaSourceID := entry.mediaSourceID
	track, known := entry.tracks[index]
	cacheKey := subtitleExtractionKey(connection.ID, itemID, mediaSourceID, entry.etag, index)
	if data, hit := s.cachedSubtitleExtraction(cacheKey); hit {
		return data, nil
	}
	if !known || !track.embeddedOnly() {
		data, subtitleErr := s.jellyfinSubtitle(requestCtx, account, connection, itemID, mediaSourceID, index)
		if subtitleErr == nil {
			return data, nil
		}
		if !errors.Is(subtitleErr, ErrNotFound) {
			return nil, subtitleErr
		}
	}
	if !known {
		track, known, err = s.playbackInfoSubtitleTrack(ctx, account, connection, itemID, mediaSourceID, index)
		if err != nil {
			return nil, err
		}
	}
	if !known || !track.text() {
		return nil, ErrNotFound
	}
	return s.extractSubtitle(ctx, account, connection, itemID, mediaSourceID, playSessionID, index, cacheKey)
}

func (s *Service) jellyfinSubtitle(ctx context.Context, account string, connection Connection, itemID, mediaSourceID string, index int) ([]byte, error) {
	target := connection.ServerURL + "/Videos/" + url.PathEscape(itemID) + "/" + url.PathEscape(mediaSourceID) +
		"/Subtitles/" + strconv.Itoa(index) + "/Stream.vtt"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, ErrUnreachable
	}
	request.Header.Set("Accept", "text/vtt")
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(connection.DeviceID, s.client.version, connection.AccessToken))
	response, err := s.client.httpClient.Do(request)
	if err != nil {
		if errors.Is(err, ErrAddressBlocked) {
			return nil, ErrAddressNotAllowed
		}
		s.store.SetUnreachable(account, connection.ID, true)
		return nil, ErrUnreachable
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode >= 300 && response.StatusCode < 400:
		return nil, ErrRedirect
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		_ = s.store.SetNeedsReauth(account, connection.ID, true)
		return nil, ErrReauth
	case response.StatusCode == http.StatusNotFound:
		return nil, ErrNotFound
	case response.StatusCode < 200 || response.StatusCode >= 300:
		if response.StatusCode >= 500 {
			return nil, ErrUnreachable
		}
		return nil, ErrBadResponse
	}
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0]))
	if mediaType != "text/vtt" {
		return nil, ErrBadResponse
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maximumSubtitleBytes+1))
	if err != nil {
		s.store.SetUnreachable(account, connection.ID, true)
		return nil, ErrUnreachable
	}
	if len(data) > maximumSubtitleBytes {
		return nil, ErrBadResponse
	}
	return data, nil
}

func (s *Service) playbackInfoSubtitleTrack(ctx context.Context, account string, connection Connection, itemID, mediaSourceID string, index int) (subtitleTrackInfo, bool, error) {
	infoCtx, cancel := context.WithTimeout(ctx, s.subtitleRequestTimeout())
	defer cancel()
	info, err := s.fetchPlaybackInfo(infoCtx, connection, itemID, 0, "", mediaSourceID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return subtitleTrackInfo{}, false, ErrNotFound
		}
		return subtitleTrackInfo{}, false, s.recordCatalogueFailure(account, connection.ID, err)
	}
	if strings.TrimSpace(info.MediaSourceID) != strings.TrimSpace(mediaSourceID) {
		return subtitleTrackInfo{}, false, ErrBadResponse
	}
	track, ok := subtitleTracksForSource(info.Source)[index]
	return track, ok, nil
}

func (s *Service) subtitleSourceForItem(ctx context.Context, account string, connection Connection, itemID, preferredSourceID string) (subtitleItemEntry, error) {
	preferredSourceID = strings.TrimSpace(preferredSourceID)
	key := connection.ID + "\x00" + itemID + "\x00" + preferredSourceID
	now := s.now()
	s.subtitleMu.Lock()
	if s.subtitleItems != nil {
		if entry, ok := s.subtitleItems[key]; ok && now.Before(entry.expires) {
			s.subtitleMu.Unlock()
			return entry, nil
		}
	}
	s.subtitleMu.Unlock()
	body, err := s.catalogueJSON(ctx, account, connection.ID, connection.ServerURL, connection.DeviceID, connection.AccessToken,
		http.MethodGet, "/Users/"+url.PathEscape(connection.JellyfinUserID)+"/Items/"+url.PathEscape(itemID)+"?Fields=MediaSources")
	if err != nil {
		return subtitleItemEntry{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	var item itemDTO
	if json.Unmarshal(body, &item) != nil {
		return subtitleItemEntry{}, ErrBadResponse
	}
	if len(item.MediaSources) == 0 {
		return subtitleItemEntry{}, ErrBadResponse
	}
	var selected *mediaSourceDTO
	if preferredSourceID != "" {
		for index := range item.MediaSources {
			if strings.TrimSpace(item.MediaSources[index].ID) == preferredSourceID {
				selected = &item.MediaSources[index]
				break
			}
		}
		if selected == nil {
			return subtitleItemEntry{}, ErrNotFound
		}
	} else {
		selected = &item.MediaSources[0]
	}
	mediaSourceID := strings.TrimSpace(selected.ID)
	if !validIdentifier(mediaSourceID) {
		return subtitleItemEntry{}, ErrBadResponse
	}
	etag := strings.TrimSpace(item.Etag) + "\x00" + strings.TrimSpace(selected.ETag)
	entry := subtitleItemEntry{
		mediaSourceID: mediaSourceID,
		etag:          etag,
		tracks:        subtitleTracksForSource(*selected),
		expires:       s.now().Add(subtitleItemCacheTTL),
	}
	s.subtitleMu.Lock()
	if s.subtitleItems == nil {
		s.subtitleItems = map[string]subtitleItemEntry{}
	}
	if len(s.subtitleItems) >= maximumSubtitleItemEntries {
		for existingKey, cached := range s.subtitleItems {
			if !now.Before(cached.expires) {
				delete(s.subtitleItems, existingKey)
			}
		}
		if len(s.subtitleItems) >= maximumSubtitleItemEntries {
			for existingKey := range s.subtitleItems {
				delete(s.subtitleItems, existingKey)
				break
			}
		}
	}
	s.subtitleItems[key] = entry
	s.subtitleMu.Unlock()
	return entry, nil
}
