package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"mochil/internal/jellyfinsource"
)

// Jellyfin stream failures were invisible: a client reported a frozen picture and the server logged nothing. A
// warning here names only safe routing fields — never a token, a server address, a raw query string or an account.
// Repeated failures for the same stream are collapsed to one warning per window so a stream answering 404 to every
// segment cannot flood the log.
const jellyfinStreamLogRepeatWindow = 30 * time.Second

func jellyfinPlaybackErrorStatus(err error) int {
	switch {
	case errors.Is(err, jellyfinsource.ErrReauth), errors.Is(err, jellyfinsource.ErrRejected):
		return http.StatusBadGateway
	case errors.Is(err, jellyfinsource.ErrTooManyStreams),
		errors.Is(err, jellyfinsource.ErrNotReady),
		errors.Is(err, jellyfinsource.ErrTranscodeUnavailable):
		return http.StatusServiceUnavailable
	case errors.Is(err, jellyfinsource.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, jellyfinsource.ErrAddressNotAllowed):
		return http.StatusBadRequest
	case errors.Is(err, jellyfinsource.ErrUnreachable):
		return http.StatusServiceUnavailable
	case errors.Is(err, jellyfinsource.ErrRedirect), errors.Is(err, jellyfinsource.ErrBadResponse):
		return http.StatusBadGateway
	default:
		return http.StatusBadGateway
	}
}

func jellyfinStreamErrorClass(err error) string {
	switch {
	case errors.Is(err, jellyfinsource.ErrReauth), errors.Is(err, jellyfinsource.ErrRejected),
		errors.Is(err, jellyfinsource.ErrUpstreamAuth):
		return "reauth"
	case errors.Is(err, jellyfinsource.ErrTooManyStreams):
		return "too_many_streams"
	case errors.Is(err, jellyfinsource.ErrNotReady):
		return "not_ready"
	case errors.Is(err, jellyfinsource.ErrTranscodeUnavailable):
		return "transcode_unavailable"
	case errors.Is(err, jellyfinsource.ErrNotFound):
		return "not_found"
	case errors.Is(err, jellyfinsource.ErrAddressNotAllowed), errors.Is(err, jellyfinsource.ErrAddressBlocked):
		return "address_blocked"
	case errors.Is(err, jellyfinsource.ErrUnreachable), errors.Is(err, jellyfinsource.ErrUpstreamUnreachable):
		return "unreachable"
	case errors.Is(err, jellyfinsource.ErrRedirect), errors.Is(err, jellyfinsource.ErrUpstreamRedirect):
		return "redirect"
	case errors.Is(err, jellyfinsource.ErrBadResponse), errors.Is(err, jellyfinsource.ErrUpstreamResponse):
		return "bad_response"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	default:
		return "error"
	}
}

func requestWasCancelled(r *http.Request, err error) bool {
	if errors.Is(err, context.Canceled) {
		return true
	}
	return r.Context().Err() == context.Canceled
}

func (m *multiServer) jellyfinStreamLogger() *slog.Logger {
	if m.root != nil && m.root.log != nil {
		return m.root.log
	}
	return slog.Default()
}

// logJellyfinStreamFailure records one warning for a failed playlist, segment or direct stream request. A cancelled
// request is the client going away, not a server failure.
func (m *multiServer) logJellyfinStreamFailure(
	r *http.Request,
	kind, libraryID, itemID string,
	segment *int,
	err error,
	extra ...slog.Attr,
) {
	if requestWasCancelled(r, err) {
		return
	}
	status := jellyfinPlaybackErrorStatus(err)
	class := jellyfinStreamErrorClass(err)
	attrs := []any{
		slog.String("kind", kind),
		slog.String("library_id", libraryID),
		slog.String("item_id", itemID),
	}
	if segment != nil {
		attrs = append(attrs, slog.Int("segment", *segment))
	}
	for _, attr := range extra {
		attrs = append(attrs, attr)
	}
	attrs = append(attrs, slog.Int("status", status), slog.String("error_class", class))

	key := kind + "\x00" + libraryID + "\x00" + itemID + "\x00" + strconv.Itoa(status) + "\x00" + class
	now := time.Now()
	m.jellyfinStreamLogMu.Lock()
	if m.jellyfinStreamLogAt == nil {
		m.jellyfinStreamLogAt = map[string]time.Time{}
	}
	if previous, seen := m.jellyfinStreamLogAt[key]; seen && now.Sub(previous) < jellyfinStreamLogRepeatWindow {
		m.jellyfinStreamLogMu.Unlock()
		return
	}
	if len(m.jellyfinStreamLogAt) > 256 {
		for existingKey, at := range m.jellyfinStreamLogAt {
			if now.Sub(at) >= jellyfinStreamLogRepeatWindow {
				delete(m.jellyfinStreamLogAt, existingKey)
			}
		}
	}
	m.jellyfinStreamLogAt[key] = now
	m.jellyfinStreamLogMu.Unlock()

	m.jellyfinStreamLogger().Warn("jellyfin stream failed", attrs...)
}
