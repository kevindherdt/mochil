package web

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"mochil/internal/catalog"
	"mochil/internal/statefile"
)

type koReaderDeviceStore struct {
	path string
	mu   sync.RWMutex
	data map[string][]string
}

const maxKoReaderPairingsPerAccount = 16

var errKoReaderDeviceLimit = fmt.Errorf("this account already has %d paired KOReader devices; disconnect one before generating another plugin package", maxKoReaderPairingsPerAccount)

var (
	koReaderFilenamePrefix      = regexp.MustCompile(`(?i)^(?:(?:unknown|\d+(?:\.\d+)?)\s+-\s+)+`)
	koReaderFilenameReleaseTags = regexp.MustCompile(`(?:\s*\[[^\[\]]+\])+\s*$`)
	koReaderVolumePart          = regexp.MustCompile(`(?i)\bvolume\s*0*(\d+)\s*(?:part|pt|\.)\s*0*(\d+)\b`)
)

func koReaderFilenameKey(value string) string {
	name := strings.TrimSuffix(filepath.Base(strings.TrimSpace(value)), filepath.Ext(value))
	name = koReaderFilenamePrefix.ReplaceAllString(name, "")
	name = koReaderFilenameReleaseTags.ReplaceAllString(name, "")
	name = koReaderVolumePart.ReplaceAllString(name, "volume$1part$2")
	var out strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func koReaderFilenameMatches(left, right string) bool {
	left, right = koReaderFilenameKey(left), koReaderFilenameKey(right)
	if left == "" || right == "" {
		return false
	}
	if left == right {
		return true
	}
	// Download managers and metadata tools commonly prepend an author or index.
	// Only accept a substantial complete suffix; the caller rejects ambiguity.
	return len(left) >= 24 && len(right) >= 24 && (strings.HasSuffix(left, right) || strings.HasSuffix(right, left))
}

func koReaderFilenameMatchesBook(filename string, book catalog.Book) bool {
	if koReaderFilenameMatches(filename, book.Path) || koReaderFilenameMatches(filename, book.Title+filepath.Ext(book.Path)) {
		return true
	}
	for _, author := range book.Authors {
		for _, candidate := range []string{
			author + " - " + book.Title,
			book.Title + " - " + author,
		} {
			if koReaderFilenameKey(filename) == koReaderFilenameKey(candidate+filepath.Ext(book.Path)) {
				return true
			}
		}
		if book.Series != "" && book.SeriesIndex != nil && *book.SeriesIndex > 0 && *book.SeriesIndex == float64(int(*book.SeriesIndex)) {
			position := strconv.Itoa(int(*book.SeriesIndex))
			candidate := author + " - " + book.Series + " - Volume " + position + filepath.Ext(book.Path)
			if koReaderFilenameKey(filename) == koReaderFilenameKey(candidate) {
				return true
			}
		}
	}
	return false
}

type koReaderBookMatch struct {
	libraryID string
	bookID    string
}

func preferActiveKoReaderMatch(matches []koReaderBookMatch, active []readingPosition) []koReaderBookMatch {
	if len(matches) < 2 {
		return matches
	}
	activeBooks := make(map[string]struct{}, len(active))
	for _, position := range active {
		activeBooks[position.LibraryID+"\x00"+position.BookID] = struct{}{}
	}
	preferred := make([]koReaderBookMatch, 0, 1)
	for _, match := range matches {
		if _, ok := activeBooks[match.libraryID+"\x00"+match.bookID]; ok {
			preferred = append(preferred, match)
		}
	}
	if len(preferred) == 1 {
		return preferred
	}
	return matches
}

func newKoReaderDeviceStore(path string) (*koReaderDeviceStore, error) {
	s := &koReaderDeviceStore{path: path, data: map[string][]string{}}
	if data, err := os.ReadFile(path); err == nil {
		var stored map[string]json.RawMessage
		if err := json.Unmarshal(data, &stored); err != nil {
			return nil, err
		}
		for account, raw := range stored {
			var hashes []string
			if err := json.Unmarshal(raw, &hashes); err != nil {
				var legacy string
				if legacyErr := json.Unmarshal(raw, &legacy); legacyErr != nil {
					return nil, fmt.Errorf("decode KOReader pairings for %q: %w", account, err)
				}
				hashes = []string{legacy}
			}
			s.data[account] = hashes
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return s, nil
}

func (s *koReaderDeviceStore) issue(account string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := append([]string(nil), s.data[account]...)
	// Refuse rather than evicting the oldest token: a silently revoked device only finds out when its next
	// sync answers 401 invalid_device_token, with nothing on either side saying why. The self-revoke endpoint
	// lets an unused device disconnect itself so its slot becomes free.
	if len(previous) >= maxKoReaderPairingsPerAccount {
		return "", errKoReaderDeviceLimit
	}
	s.data[account] = append(previous, base64.RawStdEncoding.EncodeToString(hash[:]))
	err := s.saveLocked()
	if err != nil {
		s.data[account] = previous
	}
	return token, err
}

// revokeToken disconnects one paired KOReader device by its bearer token.
func (s *koReaderDeviceStore) revokeToken(account, token string) error {
	hash := sha256.Sum256([]byte(token))
	encoded := base64.RawStdEncoding.EncodeToString(hash[:])
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, exists := s.data[account]
	if !exists {
		return nil
	}
	kept := make([]string, 0, len(previous))
	for _, existing := range previous {
		if existing != encoded {
			kept = append(kept, existing)
		}
	}
	if len(kept) == len(previous) {
		return nil
	}
	if len(kept) == 0 {
		delete(s.data, account)
	} else {
		s.data[account] = kept
	}
	if err := s.saveLocked(); err != nil {
		s.data[account] = previous
		return err
	}
	return nil
}

func (s *koReaderDeviceStore) revokeAccount(account string) error {
	if account == "" {
		return errors.New("invalid account")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, exists := s.data[account]
	if !exists {
		return nil
	}
	delete(s.data, account)
	if err := s.saveLocked(); err != nil {
		s.data[account] = previous
		return err
	}
	return nil
}

func (s *koReaderDeviceStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	return statefile.WriteJSON(s.path, s.data, statefile.WriteOptions{
		Prefix:   ".koreader-devices-*",
		DirPerm:  0o750,
		FilePerm: 0o600,
		Indent:   "  ",
	})
}

func (s *koReaderDeviceStore) authenticate(token string) (string, bool) {
	hash := sha256.Sum256([]byte(token))
	s.mu.RLock()
	defer s.mu.RUnlock()
	for account, pairings := range s.data {
		for _, encoded := range pairings {
			want, err := base64.RawStdEncoding.DecodeString(encoded)
			if err == nil && len(want) == len(hash) && subtle.ConstantTimeCompare(want, hash[:]) == 1 {
				return account, true
			}
		}
	}
	return "", false
}
