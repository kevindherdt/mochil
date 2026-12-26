package video

import (
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"
	"sync"

	"mochil/internal/statefile"
)

const (
	maximumPreferenceStateBytes int64 = 4 << 20
	maximumRememberedShows            = 100
	maximumRememberedTitleRunes       = 120
	preferenceFileVersion             = 1
)

type LanguagePreferences struct {
	AudioLanguage    string `json:"audio_language,omitempty"`
	SubtitleLanguage string `json:"subtitle_language,omitempty"`
}

// PreferencePatch is a partial update. A nil field leaves that language
// unchanged; a pointer to an empty string clears an audio default or forgets a
// show's audio choice. Subtitle "off" is a real value, not an empty one.
type PreferencePatch struct {
	AudioLanguage    *string `json:"audio_language,omitempty"`
	SubtitleLanguage *string `json:"subtitle_language,omitempty"`
	// Title is a fallback display title; the HTTP layer prefers the server's
	// own item data and only leaves a request title when no lookup succeeds.
	Title string `json:"title,omitempty"`
}

// RememberedPreference is one show or film whose language choice an account
// remembers. Show is the value used by PreferenceSubject.
type RememberedPreference struct {
	Library          string `json:"library"`
	Show             string `json:"show"`
	Title            string `json:"title,omitempty"`
	AudioLanguage    string `json:"audio_language,omitempty"`
	SubtitleLanguage string `json:"subtitle_language,omitempty"`
}

type preferenceChoice struct {
	AudioLanguage    string `json:"audio_language,omitempty"`
	SubtitleLanguage string `json:"subtitle_language,omitempty"`
	Title            string `json:"title,omitempty"`
}

func (c preferenceChoice) languages() LanguagePreferences {
	return LanguagePreferences{AudioLanguage: c.AudioLanguage, SubtitleLanguage: c.SubtitleLanguage}
}

type accountPreferences struct {
	Defaults LanguagePreferences         `json:"defaults,omitempty"`
	Shows    map[string]preferenceChoice `json:"shows,omitempty"`
	Order    []string                    `json:"order,omitempty"`
}

type preferenceFile struct {
	Version  int                            `json:"version"`
	Accounts map[string]*accountPreferences `json:"accounts,omitempty"`
	// Shows keeps the old shared (pre-account) choices as a fallback for every account.
	Shows map[string]LanguagePreferences `json:"shows,omitempty"`
}

type PreferenceStore struct {
	mu       sync.RWMutex
	path     string
	defaults LanguagePreferences
	legacy   map[string]LanguagePreferences
	accounts map[string]*accountPreferences
}

func OpenPreferenceStore(path string, defaults LanguagePreferences) (*PreferenceStore, error) {
	s := &PreferenceStore{
		path:     path,
		defaults: normalizePreferences(defaults),
		legacy:   map[string]LanguagePreferences{},
		accounts: map[string]*accountPreferences{},
	}
	if path == "" {
		return s, nil
	}
	var raw json.RawMessage
	err := statefile.DecodeJSON(path, maximumPreferenceStateBytes, &raw)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var probe struct {
		Version  int             `json:"version"`
		Accounts json.RawMessage `json:"accounts"`
	}
	if json.Unmarshal(raw, &probe) == nil && (probe.Version > 0 || len(probe.Accounts) > 0) {
		var document preferenceFile
		if err := json.Unmarshal(raw, &document); err != nil {
			return nil, err
		}
		for key, value := range document.Shows {
			if normalized := normalizePreferences(value); !normalized.isZero() {
				s.legacy[key] = normalized
			}
		}
		for account, prefs := range document.Accounts {
			if prefs == nil {
				continue
			}
			normalized := &accountPreferences{Defaults: normalizePreferences(prefs.Defaults), Shows: map[string]preferenceChoice{}, Order: append([]string(nil), prefs.Order...)}
			for key, value := range prefs.Shows {
				normalizedValue := preferenceChoice{
					AudioLanguage:    normalizeLanguage(value.AudioLanguage),
					SubtitleLanguage: normalizeLanguage(value.SubtitleLanguage),
					Title:            sanitizeRememberedTitle(value.Title),
				}
				if !normalizedValue.languages().isZero() {
					normalized.Shows[key] = normalizedValue
				}
			}
			boundAccountPreferences(normalized)
			if !normalized.Defaults.isZero() || len(normalized.Shows) > 0 {
				s.accounts[account] = normalized
			}
		}
		return s, nil
	}
	// The pre-account file was a flat map of library+show keys to language choices.
	var legacy map[string]LanguagePreferences
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return nil, err
	}
	for key, value := range legacy {
		if normalized := normalizePreferences(value); !normalized.isZero() {
			s.legacy[key] = normalized
		}
	}
	return s, nil
}

func preferenceKey(library, show string) string { return library + "\x00" + strings.TrimSpace(show) }

func splitPreferenceKey(key string) (string, string) {
	library, show, _ := strings.Cut(key, "\x00")
	return library, show
}

func normalizeLanguage(value string) string {
	normalized := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), " "))
	if normalized == "" {
		return ""
	}
	if isOff(normalized) {
		return "off"
	}
	if code, ok := languageAliases[normalized]; ok {
		return code
	}
	token := normalized
	if index := strings.IndexAny(token, "-_([,/	 "); index > 0 {
		token = token[:index]
	}
	token = strings.Trim(token, ".:;!?")
	if code, ok := languageAliases[token]; ok {
		return code
	}
	return normalized
}

func sanitizeRememberedTitle(value string) string {
	title := strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
	if runes := []rune(title); len(runes) > maximumRememberedTitleRunes {
		title = strings.TrimSpace(string(runes[:maximumRememberedTitleRunes]))
	}
	return title
}

func normalizePreferences(p LanguagePreferences) LanguagePreferences {
	p.AudioLanguage = normalizeLanguage(p.AudioLanguage)
	p.SubtitleLanguage = normalizeLanguage(p.SubtitleLanguage)
	return p
}

func (p LanguagePreferences) isZero() bool {
	return p.AudioLanguage == "" && p.SubtitleLanguage == ""
}

func mergeNonEmpty(target *LanguagePreferences, value LanguagePreferences) {
	if value.AudioLanguage != "" {
		target.AudioLanguage = value.AudioLanguage
	}
	if value.SubtitleLanguage != "" {
		target.SubtitleLanguage = value.SubtitleLanguage
	}
}

func boundAccountPreferences(prefs *accountPreferences) {
	if prefs.Shows == nil {
		prefs.Shows = map[string]preferenceChoice{}
	}
	seen := map[string]bool{}
	order := make([]string, 0, len(prefs.Shows))
	for _, key := range prefs.Order {
		if seen[key] {
			continue
		}
		if _, ok := prefs.Shows[key]; !ok {
			continue
		}
		seen[key] = true
		order = append(order, key)
	}
	missing := make([]string, 0)
	for key := range prefs.Shows {
		if !seen[key] {
			missing = append(missing, key)
		}
	}
	sort.Strings(missing)
	order = append(order, missing...)
	for len(order) > maximumRememberedShows {
		delete(prefs.Shows, order[0])
		order = order[1:]
	}
	prefs.Order = order
}

func touchAccountPreference(prefs *accountPreferences, key string) {
	order := prefs.Order[:0]
	for _, existing := range prefs.Order {
		if existing != key {
			order = append(order, existing)
		}
	}
	prefs.Order = append(order, key)
	boundAccountPreferences(prefs)
}

func (s *PreferenceStore) cloneAccountsLocked() map[string]*accountPreferences {
	cloned := make(map[string]*accountPreferences, len(s.accounts))
	for account, prefs := range s.accounts {
		if prefs == nil {
			continue
		}
		copyPrefs := &accountPreferences{
			Defaults: prefs.Defaults,
			Shows:    make(map[string]preferenceChoice, len(prefs.Shows)),
			Order:    append([]string(nil), prefs.Order...),
		}
		for key, value := range prefs.Shows {
			copyPrefs.Shows[key] = value
		}
		cloned[account] = copyPrefs
	}
	return cloned
}

func (s *PreferenceStore) saveLocked() error {
	return statefile.WriteJSON(s.path, preferenceFile{
		Version:  preferenceFileVersion,
		Accounts: s.accounts,
		Shows:    s.legacy,
	}, statefile.WriteOptions{
		Prefix:   ".video-preferences-*",
		DirPerm:  0o755,
		FilePerm: 0o600,
		Indent:   "  ",
	})
}

func (s *PreferenceStore) saveOrRestoreLocked(previous map[string]*accountPreferences) error {
	if err := s.saveLocked(); err != nil {
		s.accounts = previous
		return err
	}
	return nil
}

// AccountDefaults is the signed-in account's own default languages.
func (s *PreferenceStore) AccountDefaults(account string) LanguagePreferences {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if prefs := s.accounts[account]; prefs != nil {
		return prefs.Defaults
	}
	return LanguagePreferences{}
}

// Effective resolves the languages to use for a show: this account's choice
// for the show, then this account's default, then choices stored before
// accounts existed (kept as everyone's fallback), then the server-wide default.
func (s *PreferenceStore) Effective(account, library, show string) (LanguagePreferences, LanguagePreferences) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.effectiveLocked(account, library, []string{show}, []string{show})
}

// EffectiveForItem resolves an item using its show or film identity. Only the
// item's own subject (PreferenceSubject) can match this account's pick; the
// broader title/id candidates exist solely for pre-account legacy files.
func (s *PreferenceStore) EffectiveForItem(account, library string, item Item) (LanguagePreferences, LanguagePreferences) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	subject := PreferenceSubject(item)
	legacyCandidates := []string{subject}
	if show := strings.TrimSpace(item.Show); show != "" {
		legacyCandidates = append(legacyCandidates, show)
	}
	if title := strings.TrimSpace(item.Title); title != "" {
		legacyCandidates = append(legacyCandidates, title)
	}
	if id := strings.TrimSpace(item.ID); id != "" {
		legacyCandidates = append(legacyCandidates, id, "film:"+id)
	}
	return s.effectiveLocked(account, library, []string{subject}, legacyCandidates)
}

func (s *PreferenceStore) effectiveLocked(account, library string, subjects, legacyCandidates []string) (LanguagePreferences, LanguagePreferences) {
	accountPrefs := s.accounts[account]
	override := LanguagePreferences{}
	if accountPrefs != nil {
		for _, candidate := range subjects {
			if value, ok := accountPrefs.Shows[preferenceKey(library, candidate)]; ok {
				override = value.languages()
				break
			}
		}
	}
	effective := s.defaults
	for _, candidate := range legacyCandidates {
		if value, ok := s.legacy[preferenceKey(library, candidate)]; ok {
			mergeNonEmpty(&effective, value)
			break
		}
	}
	if accountPrefs != nil {
		mergeNonEmpty(&effective, accountPrefs.Defaults)
	}
	mergeNonEmpty(&effective, override)
	return effective, override
}

// Remembered lists the choices this account remembers for shows/films, most
// recently chosen first.
func (s *PreferenceStore) Remembered(account string) []RememberedPreference {
	s.mu.RLock()
	defer s.mu.RUnlock()
	prefs := s.accounts[account]
	if prefs == nil || len(prefs.Shows) == 0 {
		return []RememberedPreference{}
	}
	out := make([]RememberedPreference, 0, len(prefs.Shows))
	for index := len(prefs.Order) - 1; index >= 0; index-- {
		key := prefs.Order[index]
		value, ok := prefs.Shows[key]
		if !ok {
			continue
		}
		library, show := splitPreferenceKey(key)
		out = append(out, RememberedPreference{
			Library:          library,
			Show:             show,
			Title:            value.Title,
			AudioLanguage:    value.AudioLanguage,
			SubtitleLanguage: value.SubtitleLanguage,
		})
	}
	return out
}

func (s *PreferenceStore) Set(account, library, show string, value LanguagePreferences) error {
	value = normalizePreferences(value)
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.cloneAccountsLocked()
	prefs := s.accounts[account]
	if prefs == nil {
		prefs = &accountPreferences{Shows: map[string]preferenceChoice{}}
		s.accounts[account] = prefs
	}
	key := preferenceKey(library, show)
	existing := prefs.Shows[key]
	if value.isZero() {
		delete(prefs.Shows, key)
	} else {
		prefs.Shows[key] = preferenceChoice{AudioLanguage: value.AudioLanguage, SubtitleLanguage: value.SubtitleLanguage, Title: existing.Title}
		touchAccountPreference(prefs, key)
	}
	if prefs.Defaults.isZero() && len(prefs.Shows) == 0 {
		delete(s.accounts, account)
	}
	return s.saveOrRestoreLocked(previous)
}

// SetPick records a track picked for one show or film. When the account has no
// default of that kind yet, the picked language also becomes its default.
func (s *PreferenceStore) SetPick(account, library, show string, patch PreferencePatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.cloneAccountsLocked()
	prefs := s.accounts[account]
	if prefs == nil {
		prefs = &accountPreferences{Shows: map[string]preferenceChoice{}}
		s.accounts[account] = prefs
	}
	key := preferenceKey(library, show)
	value := prefs.Shows[key]
	if patch.AudioLanguage != nil {
		value.AudioLanguage = normalizeLanguage(*patch.AudioLanguage)
	}
	if patch.SubtitleLanguage != nil {
		value.SubtitleLanguage = normalizeLanguage(*patch.SubtitleLanguage)
	}
	if title := sanitizeRememberedTitle(patch.Title); title != "" {
		value.Title = title
	}
	if value.languages().isZero() {
		delete(prefs.Shows, key)
		prefs.Order = removeOrderKey(prefs.Order, key)
	} else {
		prefs.Shows[key] = value
		touchAccountPreference(prefs, key)
	}
	if patch.AudioLanguage != nil && value.AudioLanguage != "" && prefs.Defaults.AudioLanguage == "" {
		prefs.Defaults.AudioLanguage = value.AudioLanguage
	}
	if patch.SubtitleLanguage != nil && value.SubtitleLanguage != "" && prefs.Defaults.SubtitleLanguage == "" {
		prefs.Defaults.SubtitleLanguage = value.SubtitleLanguage
	}
	if prefs.Defaults.isZero() && len(prefs.Shows) == 0 {
		delete(s.accounts, account)
	}
	return s.saveOrRestoreLocked(previous)
}

// SetDefaults updates the account's own default languages; only fields present
// in the patch change.
func (s *PreferenceStore) SetDefaults(account string, patch PreferencePatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.cloneAccountsLocked()
	prefs := s.accounts[account]
	if prefs == nil {
		prefs = &accountPreferences{Shows: map[string]preferenceChoice{}}
		s.accounts[account] = prefs
	}
	if patch.AudioLanguage != nil {
		prefs.Defaults.AudioLanguage = normalizeLanguage(*patch.AudioLanguage)
	}
	if patch.SubtitleLanguage != nil {
		prefs.Defaults.SubtitleLanguage = normalizeLanguage(*patch.SubtitleLanguage)
	}
	if prefs.Defaults.isZero() && len(prefs.Shows) == 0 {
		delete(s.accounts, account)
	}
	return s.saveOrRestoreLocked(previous)
}

func removeOrderKey(order []string, key string) []string {
	filtered := order[:0]
	for _, existing := range order {
		if existing != key {
			filtered = append(filtered, existing)
		}
	}
	return filtered
}

// Forget removes remembered show choices. With an empty library it forgets
// every show for the account, with an empty show every show in that library.
func (s *PreferenceStore) Forget(account, library, show string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prefs := s.accounts[account]
	if prefs == nil {
		return nil
	}
	previous := s.cloneAccountsLocked()
	changed := false
	for key := range prefs.Shows {
		keyLibrary, keyShow := splitPreferenceKey(key)
		matches := false
		switch {
		case library == "":
			matches = true
		case show == "":
			matches = keyLibrary == library
		default:
			matches = keyLibrary == library && keyShow == strings.TrimSpace(show)
		}
		if !matches {
			continue
		}
		delete(prefs.Shows, key)
		prefs.Order = removeOrderKey(prefs.Order, key)
		changed = true
	}
	if !changed {
		return nil
	}
	if prefs.Defaults.isZero() && len(prefs.Shows) == 0 {
		delete(s.accounts, account)
	}
	return s.saveOrRestoreLocked(previous)
}

// DeleteAccount removes every stored preference for an account.
func (s *PreferenceStore) DeleteAccount(account string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.accounts[account]; !exists {
		return nil
	}
	previous := s.cloneAccountsLocked()
	delete(s.accounts, account)
	return s.saveOrRestoreLocked(previous)
}
