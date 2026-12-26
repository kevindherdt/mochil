package web

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"mochil/internal/jellyfinsource"
	"mochil/internal/video"
)

const jellyfinStreamBufferBytes = 32 << 10

func isIOSVideoUserAgent(userAgent string) bool {
	return strings.Contains(userAgent, "iPhone") || strings.Contains(userAgent, "iPad") || strings.Contains(userAgent, "iPod")
}

func (m *multiServer) writeJellyfinPlaybackError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, jellyfinsource.ErrReauth), errors.Is(err, jellyfinsource.ErrRejected):
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"code":  "jellyfin_reauth",
			"error": jellyfinsource.ErrReauth.Error(),
		})
	case errors.Is(err, jellyfinsource.ErrTooManyStreams):
		http.Error(w, jellyfinsource.ErrTooManyStreams.Error(), http.StatusServiceUnavailable)
	case errors.Is(err, jellyfinsource.ErrNotReady):
		http.Error(w, jellyfinsource.ErrNotReady.Error(), http.StatusServiceUnavailable)
	case errors.Is(err, jellyfinsource.ErrTranscodeUnavailable):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	case errors.Is(err, jellyfinsource.ErrNotFound):
		http.NotFound(w, r)
	case errors.Is(err, jellyfinsource.ErrAddressNotAllowed):
		http.Error(w, jellyfinsource.ErrAddressNotAllowed.Error(), http.StatusBadRequest)
	case errors.Is(err, jellyfinsource.ErrUnreachable):
		http.Error(w, jellyfinsource.ErrUnreachable.Error(), http.StatusServiceUnavailable)
	case errors.Is(err, jellyfinsource.ErrRedirect), errors.Is(err, jellyfinsource.ErrBadResponse):
		http.Error(w, err.Error(), http.StatusBadGateway)
	default:
		http.Error(w, jellyfinsource.ErrBadResponse.Error(), http.StatusBadGateway)
	}
}

func copyBoundedStream(w http.ResponseWriter, body io.Reader) {
	guard := newStallGuard(w)
	buffer := make([]byte, jellyfinStreamBufferBytes)
	for {
		read, readErr := body.Read(buffer)
		if read > 0 {
			if _, writeErr := guard.Write(buffer[:read]); writeErr != nil {
				return
			}
			guard.Flush()
		}
		if readErr != nil {
			return
		}
	}
}

func writeJellyfinPlaylist(w http.ResponseWriter, data []byte) {
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (m *multiServer) jellyfinSourceStreamHTTP(w http.ResponseWriter, r *http.Request, libraryID, itemID string) {
	if m.jellyfinSource == nil {
		http.NotFound(w, r)
		return
	}
	response, err := m.jellyfinSource.OpenDirectStream(
		r.Context(), m.readingAccount(r), libraryID, itemID, strings.TrimSpace(r.URL.Query().Get("source")), r.Method,
		r.Header.Get("Range"), r.Header.Get("If-Range"),
	)
	if err != nil {
		m.writeJellyfinPlaybackError(w, r, err)
		m.logJellyfinStreamFailure(r, "direct", libraryID, itemID, nil, err)
		return
	}
	defer response.Close()
	for name, values := range response.Header {
		for _, value := range values {
			w.Header().Add(name, value)
		}
	}
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(response.StatusCode)
	if r.Method != http.MethodHead {
		copyBoundedStream(w, response.Body)
	}
}

func (m *multiServer) videoHLSJellyfin(w http.ResponseWriter, r *http.Request, libraryID, itemID string, parts []string, isStop bool) {
	if m.jellyfinSource == nil {
		http.NotFound(w, r)
		return
	}
	if len(parts) < 3 {
		http.NotFound(w, r)
		return
	}
	audioIndex, audioErr := strconv.Atoi(parts[2])
	if audioErr != nil || audioIndex < 0 {
		http.NotFound(w, r)
		return
	}
	sourceID := strings.TrimSpace(r.URL.Query().Get("source"))
	if isStop {
		quality := ""
		if len(parts) >= 5 && parts[4] == "index.m3u8" {
			parsed, valid := video.ParseHLSQuality(parts[3])
			if !valid {
				http.Error(w, "Unknown video quality", http.StatusBadRequest)
				return
			}
			quality = string(parsed)
		}
		if err := m.jellyfinSource.StopPlayback(m.readingAccount(r), libraryID, itemID, sourceID, audioIndex, quality); err != nil {
			m.writeJellyfinPlaybackError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet || len(parts) < 4 {
		http.NotFound(w, r)
		return
	}
	account := m.readingAccount(r)
	android := r.Header.Get("X-Mochil-Android-Video") == "1"
	quality := video.HLSQualityHigh

	switch {
	case len(parts) == 4 && parts[3] == "index.m3u8":
		playlist, err := m.jellyfinSource.StartPlaylist(r.Context(), account, libraryID, itemID, audioIndex, string(quality), sourceID, android)
		if err != nil {
			m.writeJellyfinPlaybackError(w, r, err)
			m.logJellyfinStreamFailure(r, "playlist", libraryID, itemID, nil, err)
			return
		}
		writeJellyfinPlaylist(w, playlist.Data)
		return
	case len(parts) == 5 && parts[4] == "index.m3u8":
		parsed, valid := video.ParseHLSQuality(parts[3])
		if !valid {
			http.Error(w, "Unknown video quality", http.StatusBadRequest)
			return
		}
		playlist, err := m.jellyfinSource.StartPlaylist(r.Context(), account, libraryID, itemID, audioIndex, string(parsed), sourceID, android)
		if err != nil {
			m.writeJellyfinPlaybackError(w, r, err)
			m.logJellyfinStreamFailure(r, "playlist", libraryID, itemID, nil, err)
			return
		}
		writeJellyfinPlaylist(w, playlist.Data)
		return
	}

	var playbackID, file string
	switch len(parts) {
	case 6:
		if parts[3] != "p" {
			http.NotFound(w, r)
			return
		}
		playbackID, file = parts[4], parts[5]
	case 7:
		parsed, valid := video.ParseHLSQuality(parts[3])
		if !valid {
			http.Error(w, "Unknown video quality", http.StatusBadRequest)
			return
		}
		quality = parsed
		if parts[4] != "p" {
			http.NotFound(w, r)
			return
		}
		playbackID, file = parts[5], parts[6]
	default:
		http.NotFound(w, r)
		return
	}
	dot := strings.LastIndexByte(file, '.')
	if dot <= 0 || dot == len(file)-1 || playbackID == "" || len(playbackID) > 64 {
		http.NotFound(w, r)
		return
	}
	resourceID, ext := file[:dot], file[dot+1:]
	if len(resourceID) > 64 {
		http.NotFound(w, r)
		return
	}
	switch ext {
	case "m3u8":
		data, err := m.jellyfinSource.HLSPlaylist(r.Context(), account, libraryID, itemID, sourceID, audioIndex, string(quality), playbackID, resourceID, android)
		if err != nil {
			m.writeJellyfinPlaybackError(w, r, err)
			m.logJellyfinStreamFailure(r, "playlist", libraryID, itemID, nil, err)
			return
		}
		writeJellyfinPlaylist(w, data)
	case "ts", "m4s":
		var segmentNumber *int
		if number, ok := m.jellyfinSource.HLSResourceSegmentNumber(playbackID, resourceID); ok {
			segmentNumber = &number
		}
		response, err := m.jellyfinSource.OpenHLSMedia(
			r.Context(), account, libraryID, itemID, sourceID, audioIndex, string(quality), playbackID, resourceID, ext,
			r.Header.Get("Range"), r.Header.Get("If-Range"),
		)
		if err != nil {
			m.writeJellyfinPlaybackError(w, r, err)
			m.logJellyfinStreamFailure(r, "segment", libraryID, itemID, segmentNumber, err)
			return
		}
		defer response.Close()
		for name, values := range response.Header {
			for _, value := range values {
				w.Header().Add(name, value)
			}
		}
		w.Header().Set("Cache-Control", "private, max-age=3600")
		if seeker, ok := response.Body.(io.ReadSeeker); ok {
			http.ServeContent(newStallGuard(w), r, resourceID+".ts", time.Time{}, seeker)
			return
		}
		w.WriteHeader(response.StatusCode)
		copyBoundedStream(w, response.Body)
	default:
		http.NotFound(w, r)
	}
}

func (m *multiServer) videoSubtitleJellyfin(w http.ResponseWriter, r *http.Request, libraryID, itemID string, index int) {
	if m.jellyfinSource == nil {
		http.NotFound(w, r)
		return
	}
	sourceID := strings.TrimSpace(r.URL.Query().Get("source"))
	window, windowErr := jellyfinsource.ParseSubtitleWindow(
		r.URL.Query().Get("window_start"), r.URL.Query().Get("window_end"))
	if windowErr != nil {
		http.Error(w, "Invalid subtitle window", http.StatusBadRequest)
		return
	}
	account := m.readingAccount(r)
	if window == nil {
		data, err := m.jellyfinSource.SubtitleForSource(r.Context(), account, libraryID, itemID, sourceID, index)
		if err != nil {
			m.writeJellyfinPlaybackError(w, r, err)
			m.logJellyfinStreamFailure(r, "subtitle", libraryID, itemID, nil, err, slog.Int("track", index))
			return
		}
		guarded := newStallGuard(w)
		guarded.Header().Set("Content-Type", "text/vtt; charset=utf-8")
		guarded.Header().Set("Cache-Control", "private, max-age=86400")
		guarded.WriteHeader(http.StatusOK)
		_, _ = writeAllChunked(guarded, data)
		return
	}
	guarded := newStallGuard(w)
	setSuccessHeaders := func() {
		guarded.Header().Set("Content-Type", "text/vtt; charset=utf-8")
		guarded.Header().Set("Cache-Control", "private, max-age=86400")
	}
	started := false
	err := m.jellyfinSource.StreamSubtitleForSource(r.Context(), account, libraryID, itemID, sourceID, index, window, func(chunk []byte) error {
		if !started {
			setSuccessHeaders()
			guarded.WriteHeader(http.StatusOK)
			started = true
		}
		if _, writeErr := writeAllChunked(guarded, chunk); writeErr != nil {
			return writeErr
		}
		guarded.Flush()
		return nil
	})
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		m.logJellyfinStreamFailure(r, "subtitle", libraryID, itemID, nil, err, slog.Int("track", index))
		if !started {
			m.writeJellyfinPlaybackError(w, r, err)
			return
		}
		// A window cut short after cues were already sent must look like a broken stream to the
		// browser so it retries instead of caching a partial window.
		panic(http.ErrAbortHandler)
	}
	if !started {
		setSuccessHeaders()
		guarded.WriteHeader(http.StatusOK)
		guarded.Flush()
	}
}
