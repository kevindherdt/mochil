package jellyfinsource

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"

	"mochil/internal/video"
)

const (
	progressItemFields      = "UserData,RunTimeTicks"
	progressWriteItemFields = "UserData,RunTimeTicks,Etag,MediaSources"
	maximumProgressSeconds  = 7 * 24 * 60 * 60
)

var (
	// ErrMediaChanged means expected_media_revision no longer matches the
	// item's Jellyfin Etag, so the write belongs to a replaced file.
	ErrMediaChanged = errors.New("video media changed")
	// ErrInvalidProgress means a progress write carried impossible values.
	ErrInvalidProgress = errors.New("invalid video progress")
)

// Progress is the Jellyfin-backed progress shape for one item. Jellyfin has no
// Mochil revision counter: revision stays 0 and the live Jellyfin UserData read
// is the guard.
type Progress struct {
	PositionSeconds float64 `json:"position_seconds"`
	DurationSeconds float64 `json:"duration_seconds"`
	Finished        bool    `json:"finished"`
	Revision        uint64  `json:"revision"`
}

// ProgressInput is one playback checkpoint from web or a connected Android
// device. ExpectedRevision is deliberately absent: Jellyfin's UserData read
// replaces the local revision guard.
type ProgressInput struct {
	PositionSeconds       float64
	DurationSeconds       float64
	Finished              bool
	ExplicitSeek          bool
	ExpectedMediaRevision string
}

func progressFromItem(item itemDTO) Progress {
	progress := Progress{}
	if item.RunTimeTicks > 0 {
		progress.DurationSeconds = float64(item.RunTimeTicks) / ticksPerSecond
	}
	if item.UserData != nil {
		if item.UserData.PlaybackPositionTicks > 0 {
			progress.PositionSeconds = float64(item.UserData.PlaybackPositionTicks) / ticksPerSecond
		}
		progress.Finished = item.UserData.Played
	}
	return progress
}

func catalogRevision(item itemDTO) string {
	revision := strings.TrimSpace(item.Etag)
	if revision == "" {
		revision = strings.TrimSpace(item.ID)
	}
	return revision
}

func progressMediaSourceID(item itemDTO, itemID string) string {
	if len(item.MediaSources) > 0 {
		if id := strings.TrimSpace(item.MediaSources[0].ID); id != "" {
			return id
		}
	}
	return itemID
}

func validateProgressInput(input ProgressInput) error {
	values := []float64{input.PositionSeconds, input.DurationSeconds}
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return ErrInvalidProgress
		}
	}
	if input.PositionSeconds < 0 || input.DurationSeconds < 0 ||
		input.DurationSeconds > maximumProgressSeconds || input.PositionSeconds > input.DurationSeconds+5 {
		return ErrInvalidProgress
	}
	return nil
}

func (c *Client) doJSONStatus(request *http.Request) (int, []byte, error) {
	response, err := c.httpClient.Do(request)
	if err != nil {
		if errors.Is(err, ErrAddressBlocked) {
			return 0, nil, ErrAddressBlocked
		}
		return 0, nil, ErrUpstreamUnreachable
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		return response.StatusCode, nil, ErrUpstreamRedirect
	}
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return response.StatusCode, nil, ErrUpstreamAuth
	}
	if response.StatusCode == http.StatusNotFound {
		return response.StatusCode, nil, nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return response.StatusCode, nil, ErrUpstreamResponse
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maximumJSONResponseBytes+1))
	if err != nil {
		return response.StatusCode, nil, ErrUpstreamUnreachable
	}
	if len(body) > maximumJSONResponseBytes {
		return response.StatusCode, nil, ErrUpstreamResponse
	}
	return response.StatusCode, body, nil
}

func (c *Client) authorizedJSONStatus(ctx context.Context, base, deviceID, token, method, pathAndQuery string) (int, []byte, error) {
	requestContext, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, method, base+pathAndQuery, nil)
	if err != nil {
		return 0, nil, ErrUpstreamUnreachable
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(deviceID, c.version, token))
	return c.doJSONStatus(request)
}

func (s *Service) fetchProgressItem(ctx context.Context, connection Connection, itemID, fields string) (itemDTO, bool, error) {
	pathAndQuery := "/Users/" + url.PathEscape(connection.JellyfinUserID) +
		"/Items/" + url.PathEscape(itemID) + "?Fields=" + fields
	status, body, err := s.client.authorizedJSONStatus(ctx, connection.ServerURL, connection.DeviceID, connection.AccessToken, http.MethodGet, pathAndQuery)
	if err != nil {
		return itemDTO{}, false, err
	}
	if status == http.StatusNotFound {
		return itemDTO{}, false, nil
	}
	var decoded itemDTO
	if json.Unmarshal(body, &decoded) != nil {
		return itemDTO{}, false, ErrUpstreamResponse
	}
	if strings.TrimSpace(decoded.ID) == "" {
		return itemDTO{}, false, nil
	}
	return decoded, true, nil
}

func (s *Service) progressWrite(ctx context.Context, connection Connection, method, pathAndQuery string, body []byte) error {
	requestContext, cancel := context.WithTimeout(ctx, progressWriteTimeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(requestContext, method, connection.ServerURL+pathAndQuery, reader)
	if err != nil {
		return ErrUpstreamUnreachable
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(connection.DeviceID, s.client.version, connection.AccessToken))
	_, err = s.client.doJSON(request)
	return err
}

func (s *Service) setPlayed(ctx context.Context, connection Connection, itemID string, played bool) error {
	pathAndQuery := "/Users/" + url.PathEscape(connection.JellyfinUserID) +
		"/PlayedItems/" + url.PathEscape(itemID)
	if played {
		return s.progressWrite(ctx, connection, http.MethodPost, pathAndQuery, []byte("{}"))
	}
	return s.progressWrite(ctx, connection, http.MethodDelete, pathAndQuery, nil)
}

func (s *Service) hideFromResume(ctx context.Context, connection Connection, itemID string) error {
	pathAndQuery := "/Users/" + url.PathEscape(connection.JellyfinUserID) +
		"/Items/" + url.PathEscape(itemID) + "/HideFromResume?hide=true"
	return s.progressWrite(ctx, connection, http.MethodPost, pathAndQuery, []byte("{}"))
}

func (s *Service) usableProgressConnection(account, libraryID string) (Connection, Library, error) {
	connection, library, ok := s.resolveLibrary(account, libraryID)
	if !ok {
		return Connection{}, Library{}, ErrNotFound
	}
	if err := s.ensureUsableConnection(account, connection); err != nil {
		return Connection{}, Library{}, err
	}
	return connection, library, nil
}

func (s *Service) readProgress(ctx context.Context, connection Connection, itemID string) (Progress, error) {
	item, found, err := s.fetchProgressItem(ctx, connection, itemID, progressItemFields)
	if err != nil {
		return Progress{}, err
	}
	if !found {
		return Progress{}, nil
	}
	return progressFromItem(item), nil
}

// GetProgress reads one item's Jellyfin UserData. An absent item answers zeros.
func (s *Service) GetProgress(ctx context.Context, account, libraryID, itemID string) (Progress, error) {
	connection, _, err := s.usableProgressConnection(account, libraryID)
	if err != nil {
		return Progress{}, err
	}
	itemID = strings.TrimSpace(itemID)
	if !validIdentifier(itemID) {
		return Progress{}, ErrNotFound
	}
	progress, err := s.readProgress(ctx, connection, itemID)
	if err != nil {
		return Progress{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	return progress, nil
}

func (s *Service) lockProgressItem(ctx context.Context, account, connectionID, itemID string) (func(), error) {
	release, err := s.progressItemLocks.acquire(ctx, progressSessionKey(account, connectionID, itemID), 1)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, err
	}
	return release, nil
}

// SaveProgress applies one playback checkpoint to Jellyfin. The live UserData
// read is the monotonic guard: a passive backwards move or un-finish is a 409
// conflict with nothing written, while explicit_seek is accepted. The >=95%
// played rule is applied before the un-finish check. The read, guard and write
// are serialized per account, connection and item so concurrent checkpoints
// cannot both pass the guard and let an older position overwrite a newer one.
func (s *Service) SaveProgress(ctx context.Context, account, libraryID, itemID string, input ProgressInput) (Progress, error) {
	connection, _, err := s.usableProgressConnection(account, libraryID)
	if err != nil {
		return Progress{}, err
	}
	itemID = strings.TrimSpace(itemID)
	if !validIdentifier(itemID) {
		return Progress{}, ErrNotFound
	}
	if err := validateProgressInput(input); err != nil {
		return Progress{}, err
	}
	release, err := s.lockProgressItem(ctx, account, connection.ID, itemID)
	if err != nil {
		return Progress{}, err
	}
	defer release()
	item, found, err := s.fetchProgressItem(ctx, connection, itemID, progressWriteItemFields)
	if err != nil {
		return Progress{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	if !found {
		return Progress{}, ErrNotFound
	}
	if input.ExpectedMediaRevision != "" && input.ExpectedMediaRevision != catalogRevision(item) {
		return Progress{}, ErrMediaChanged
	}
	currentPosition := 0.0
	currentlyPlayed := false
	if item.UserData != nil {
		if item.UserData.PlaybackPositionTicks > 0 {
			currentPosition = float64(item.UserData.PlaybackPositionTicks) / ticksPerSecond
		}
		currentlyPlayed = item.UserData.Played
	}
	// Apply the 95% rule first: the web player's plain checkpoint carries no
	// finished flag and would otherwise look like an un-finish after the
	// credits start.
	finished := input.Finished
	if input.DurationSeconds > 0 && input.PositionSeconds/input.DurationSeconds >= .95 {
		finished = true
	}
	if !input.ExplicitSeek {
		if currentlyPlayed && !finished {
			return Progress{}, video.ErrProgressConflict
		}
		if input.PositionSeconds+0.25 < currentPosition {
			return Progress{}, video.ErrProgressConflict
		}
	}
	if !finished && currentlyPlayed {
		// Accepted explicit rewind of a played item. MarkUnplayed clears the
		// playback position upstream, so do it before the session report
		// writes the rewind position back.
		if err := s.setPlayed(ctx, connection, itemID, false); err != nil {
			return Progress{}, s.recordCatalogueFailure(account, connection.ID, err)
		}
	}
	ticks := int64(math.Round(input.PositionSeconds * 10_000_000))
	mediaSourceID := progressMediaSourceID(item, itemID)
	var applyErr error
	var applySession *progressSession
	for attempt := 0; attempt < 2; attempt++ {
		session, err := s.acquireProgressSession(account, connection, itemID, mediaSourceID)
		if err != nil {
			return Progress{}, err
		}
		applySession = session
		applyErr = s.applyProgressWrite(ctx, session, connection, mediaSourceID, ticks, finished)
		if !errors.Is(applyErr, errProgressSessionClosed) {
			break
		}
		s.removeProgressSession(session)
	}
	if applyErr != nil {
		if errors.Is(applyErr, ErrUpstreamAuth) && applySession != nil {
			// Drop the session so a stale token cannot re-flag the connection
			// when the idle sweeper later emits Stopped.
			s.retireProgressSession(applySession)
		}
		return Progress{}, s.recordCatalogueFailure(account, connection.ID, applyErr)
	}
	if finished {
		if err := s.setPlayed(ctx, connection, itemID, true); err != nil {
			return Progress{}, s.recordCatalogueFailure(account, connection.ID, err)
		}
	}
	progress, err := s.readProgress(ctx, connection, itemID)
	if err != nil {
		return Progress{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	return progress, nil
}

// PatchProgress handles the explicit watched/unwatched/dismissed actions.
func (s *Service) PatchProgress(ctx context.Context, account, libraryID, itemID string, finished, dismissed *bool) (Progress, error) {
	connection, _, err := s.usableProgressConnection(account, libraryID)
	if err != nil {
		return Progress{}, err
	}
	itemID = strings.TrimSpace(itemID)
	if !validIdentifier(itemID) {
		return Progress{}, ErrNotFound
	}
	if finished == nil && dismissed == nil {
		return Progress{}, ErrInvalidProgress
	}
	release, err := s.lockProgressItem(ctx, account, connection.ID, itemID)
	if err != nil {
		return Progress{}, err
	}
	defer release()
	if finished != nil {
		if err := s.setPlayed(ctx, connection, itemID, *finished); err != nil {
			return Progress{}, s.recordCatalogueFailure(account, connection.ID, err)
		}
	}
	if dismissed != nil && *dismissed {
		if err := s.hideFromResume(ctx, connection, itemID); err != nil {
			return Progress{}, s.recordCatalogueFailure(account, connection.ID, err)
		}
	}
	progress, err := s.readProgress(ctx, connection, itemID)
	if err != nil {
		return Progress{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	return progress, nil
}

// DeleteProgress stops any active playback session for the item, removes the
// played mark and hides it from Jellyfin's resume row.
func (s *Service) DeleteProgress(ctx context.Context, account, libraryID, itemID string) (Progress, error) {
	connection, _, err := s.usableProgressConnection(account, libraryID)
	if err != nil {
		return Progress{}, err
	}
	itemID = strings.TrimSpace(itemID)
	if !validIdentifier(itemID) {
		return Progress{}, ErrNotFound
	}
	release, err := s.lockProgressItem(ctx, account, connection.ID, itemID)
	if err != nil {
		return Progress{}, err
	}
	defer release()
	if err := s.stopProgressSession(ctx, account, connection, itemID); err != nil {
		return Progress{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	if err := s.setPlayed(ctx, connection, itemID, false); err != nil {
		return Progress{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	if err := s.hideFromResume(ctx, connection, itemID); err != nil {
		return Progress{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	progress, err := s.readProgress(ctx, connection, itemID)
	if err != nil {
		return Progress{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	return progress, nil
}
