package jellyfinsource

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"
)

const (
	defaultProgressIdleTTL       = 10 * time.Minute
	defaultProgressSweepInterval = time.Minute
	progressWriteTimeout         = 10 * time.Second
	progressStopTimeout          = 2 * time.Second
)

// errProgressSessionClosed is internal: the sweeper or a delete closed the
// session between map lookup and use, so the save retries with a fresh one.
var errProgressSessionClosed = errors.New("progress session closed")

type progressSession struct {
	mu sync.Mutex

	key           string
	account       string
	connectionID  string
	itemID        string
	baseURL       string
	deviceID      string
	accessToken   string
	mediaSourceID string
	playSessionID string
	lastTicks     int64
	lastActivity  time.Time
	started       bool
	closed        bool
}

type progressSessionSnapshot struct {
	account       string
	connectionID  string
	baseURL       string
	deviceID      string
	accessToken   string
	mediaSourceID string
	playSessionID string
	itemID        string
	ticks         int64
}

type sessionReportBody struct {
	PlaySessionID string `json:"PlaySessionId"`
	ItemID        string `json:"ItemId"`
	MediaSourceID string `json:"MediaSourceId"`
	PositionTicks int64  `json:"PositionTicks"`
	CanSeek       bool   `json:"CanSeek"`
}

func newPlaySessionID() (string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

func progressSessionKey(account, connectionID, itemID string) string {
	return account + "\x00" + connectionID + "\x00" + itemID
}

func (s *Service) progressIdleDuration() time.Duration {
	if s.progressIdleTTL > 0 {
		return s.progressIdleTTL
	}
	return defaultProgressIdleTTL
}

func (s *Service) progressSweepDuration() time.Duration {
	if s.progressSweepInterval > 0 {
		return s.progressSweepInterval
	}
	return defaultProgressSweepInterval
}

func (session *progressSession) snapshotLocked() progressSessionSnapshot {
	return progressSessionSnapshot{
		account:       session.account,
		connectionID:  session.connectionID,
		baseURL:       session.baseURL,
		deviceID:      session.deviceID,
		accessToken:   session.accessToken,
		mediaSourceID: session.mediaSourceID,
		playSessionID: session.playSessionID,
		itemID:        session.itemID,
		ticks:         session.lastTicks,
	}
}

func (s *Service) sendSessionReport(ctx context.Context, snapshot progressSessionSnapshot, action string, ticks int64) error {
	payload, err := json.Marshal(sessionReportBody{
		PlaySessionID: snapshot.playSessionID,
		ItemID:        snapshot.itemID,
		MediaSourceID: snapshot.mediaSourceID,
		PositionTicks: ticks,
		CanSeek:       true,
	})
	if err != nil {
		return ErrUpstreamResponse
	}
	path := "/Sessions/Playing"
	if action != "Playing" {
		path += "/" + action
	}
	requestContext, cancel := context.WithTimeout(ctx, progressWriteTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodPost, snapshot.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return ErrUpstreamUnreachable
	}
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(snapshot.deviceID, s.client.version, snapshot.accessToken))
	_, err = s.client.doJSON(request)
	return err
}

func (s *Service) acquireProgressSession(account string, connection Connection, itemID, mediaSourceID string) (*progressSession, error) {
	_ = s.pruneExpiredProgressSessions()
	key := progressSessionKey(account, connection.ID, itemID)
	now := s.now()
	s.progressMu.Lock()
	defer s.progressMu.Unlock()
	if s.progressSessions == nil {
		s.progressSessions = map[string]*progressSession{}
	}
	if existing := s.progressSessions[key]; existing != nil {
		return existing, nil
	}
	id, err := newPlaySessionID()
	if err != nil {
		return nil, ErrBadResponse
	}
	session := &progressSession{
		key:           key,
		account:       account,
		connectionID:  connection.ID,
		itemID:        itemID,
		baseURL:       connection.ServerURL,
		deviceID:      connection.DeviceID,
		accessToken:   connection.AccessToken,
		mediaSourceID: mediaSourceID,
		playSessionID: id,
		lastActivity:  now,
	}
	s.progressSessions[key] = session
	s.startProgressSweeperLocked()
	return session, nil
}

func (s *Service) applyProgressWrite(ctx context.Context, session *progressSession, connection Connection, mediaSourceID string, ticks int64, finished bool) error {
	session.mu.Lock()
	if session.closed {
		session.mu.Unlock()
		return errProgressSessionClosed
	}
	session.baseURL = connection.ServerURL
	session.deviceID = connection.DeviceID
	session.accessToken = connection.AccessToken
	session.mediaSourceID = mediaSourceID
	now := s.now()
	if !session.started {
		snapshot := session.snapshotLocked()
		snapshot.ticks = ticks
		if err := s.sendSessionReport(ctx, snapshot, "Playing", ticks); err != nil {
			session.mu.Unlock()
			return err
		}
		session.started = true
		session.lastTicks = ticks
		session.lastActivity = now
	} else if !finished {
		snapshot := session.snapshotLocked()
		snapshot.ticks = ticks
		if err := s.sendSessionReport(ctx, snapshot, "Progress", ticks); err != nil {
			session.mu.Unlock()
			return err
		}
		session.lastTicks = ticks
		session.lastActivity = now
	}
	if finished {
		snapshot := session.snapshotLocked()
		snapshot.ticks = ticks
		if err := s.sendSessionReport(ctx, snapshot, "Stopped", ticks); err != nil {
			session.mu.Unlock()
			return err
		}
		session.lastTicks = ticks
		session.lastActivity = now
		session.closed = true
	}
	session.mu.Unlock()
	if finished {
		s.removeProgressSession(session)
	}
	return nil
}

func (s *Service) removeProgressSession(session *progressSession) {
	s.progressMu.Lock()
	if s.progressSessions[session.key] == session {
		delete(s.progressSessions, session.key)
	}
	s.progressMu.Unlock()
}

func (s *Service) retireProgressSession(session *progressSession) {
	session.mu.Lock()
	session.closed = true
	session.mu.Unlock()
	s.removeProgressSession(session)
}

func (s *Service) stopProgressSession(ctx context.Context, account string, connection Connection, itemID string) error {
	key := progressSessionKey(account, connection.ID, itemID)
	s.progressMu.Lock()
	session := s.progressSessions[key]
	if session != nil {
		delete(s.progressSessions, key)
	}
	s.progressMu.Unlock()
	if session == nil {
		return nil
	}
	session.mu.Lock()
	if session.closed || !session.started {
		session.closed = true
		session.mu.Unlock()
		return nil
	}
	snapshot := session.snapshotLocked()
	snapshot.baseURL = connection.ServerURL
	snapshot.deviceID = connection.DeviceID
	snapshot.accessToken = connection.AccessToken
	session.closed = true
	session.mu.Unlock()
	return s.sendSessionReport(ctx, snapshot, "Stopped", snapshot.ticks)
}

func (s *Service) stopProgressSessionsBestEffort(sessions []*progressSession) {
	for _, session := range sessions {
		session.mu.Lock()
		if session.closed || !session.started {
			session.closed = true
			session.mu.Unlock()
			continue
		}
		snapshot := session.snapshotLocked()
		session.closed = true
		session.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), progressStopTimeout)
		err := s.sendSessionReport(ctx, snapshot, "Stopped", snapshot.ticks)
		cancel()
		if errors.Is(err, ErrUpstreamAuth) {
			_ = s.store.SetNeedsReauth(snapshot.account, snapshot.connectionID, true)
		}
	}
}

func (s *Service) startProgressSweeperLocked() {
	if s.progressClosed || s.progressStop != nil {
		return
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	s.progressStop = stop
	s.progressDone = done
	interval := s.progressSweepDuration()
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				_ = s.pruneExpiredProgressSessions()
			}
		}
	}()
}

func (s *Service) pruneExpiredProgressSessions() error {
	now := s.now()
	idle := s.progressIdleDuration()
	s.progressMu.Lock()
	sessions := make([]*progressSession, 0, len(s.progressSessions))
	for _, session := range s.progressSessions {
		sessions = append(sessions, session)
	}
	s.progressMu.Unlock()
	var expired []*progressSession
	var stops []progressSessionSnapshot
	for _, session := range sessions {
		// A session whose mutex is held is mid-report; it is not idle, and
		// waiting here would block unrelated items behind that upstream call.
		if !session.mu.TryLock() {
			continue
		}
		if !session.closed && now.Sub(session.lastActivity) > idle {
			session.closed = true
			expired = append(expired, session)
			if session.started {
				stops = append(stops, session.snapshotLocked())
			}
		}
		session.mu.Unlock()
	}
	if len(expired) > 0 {
		s.progressMu.Lock()
		for _, session := range expired {
			if s.progressSessions[session.key] == session {
				delete(s.progressSessions, session.key)
			}
		}
		s.progressMu.Unlock()
	}
	for _, snapshot := range stops {
		ctx, cancel := context.WithTimeout(context.Background(), progressWriteTimeout)
		err := s.sendSessionReport(ctx, snapshot, "Stopped", snapshot.ticks)
		cancel()
		if errors.Is(err, ErrUpstreamAuth) {
			_ = s.store.SetNeedsReauth(snapshot.account, snapshot.connectionID, true)
		}
	}
	return nil
}

func (s *Service) dropConnectionProgressSessions(account, connectionID string) {
	s.progressMu.Lock()
	var dropped []*progressSession
	for key, session := range s.progressSessions {
		if session.account == account && session.connectionID == connectionID {
			dropped = append(dropped, session)
			delete(s.progressSessions, key)
		}
	}
	s.progressMu.Unlock()
	s.stopProgressSessionsBestEffort(dropped)
}

func (s *Service) dropAccountProgressSessions(account string) {
	s.progressMu.Lock()
	var dropped []*progressSession
	for key, session := range s.progressSessions {
		if session.account == account {
			dropped = append(dropped, session)
			delete(s.progressSessions, key)
		}
	}
	s.progressMu.Unlock()
	s.stopProgressSessionsBestEffort(dropped)
}

func (s *Service) closeProgressSessions() {
	s.progressMu.Lock()
	if s.progressClosed {
		s.progressMu.Unlock()
		return
	}
	s.progressClosed = true
	stop, done := s.progressStop, s.progressDone
	s.progressStop, s.progressDone = nil, nil
	sessions := make([]*progressSession, 0, len(s.progressSessions))
	for key, session := range s.progressSessions {
		sessions = append(sessions, session)
		delete(s.progressSessions, key)
	}
	s.progressMu.Unlock()
	if stop != nil {
		close(stop)
	}
	if done != nil {
		<-done
	}
	s.stopProgressSessionsBestEffort(sessions)
}
