package web

import (
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"mochil/internal/appconfig"
	"mochil/internal/statefile"
)

// A server-rendered page (login, setup, TV pairing) wears a theme by carrying data-palette and data-theme on <html>:
// the palette blocks in design-tokens.css are the only place colours are defined, so a page without the attribute
// renders colourless until something sets it. These pages have no React and no CSP-friendly place to run a script
// before paint, so the server writes the attribute itself.
//
// defaultThemeName is what a visitor who has never chosen anything gets. It comes from config (appearance.theme), and
// falls back to the compiled default rather than to an empty string: an empty data-palette is exactly the colourless
// page this exists to prevent.
func defaultThemeName(configured string) string {
	name := appconfig.CanonicalTheme(configured)
	if slices.Contains(appconfig.Themes, name) {
		return name
	}
	return appconfig.DefaultTheme
}

// servedTheme resolves a palette id plus the mode to paint it in. The mode is always one the palette actually defines:
// Latte has no dark colours and Mocha has no light ones, so asking either for its missing mode would paint the same
// colours twice and make the light/dark control look broken.
func servedTheme(configured, requestedMode string) (palette, mode string) {
	palette = defaultThemeName(configured)
	modes := appconfig.ThemeModes[palette]
	mode = strings.ToLower(strings.TrimSpace(requestedMode))
	for _, available := range modes {
		if available == mode {
			return palette, mode
		}
	}
	if len(modes) > 0 {
		return palette, modes[0]
	}
	return palette, "dark"
}

// pageTheme is the (palette, mode) the server-rendered pages wear, with a fallback that cannot be empty: a page
// written with data-palette="" has no colours at all, which looks like a rendering fault rather than a default.
func (a *sessionAuth) pageTheme() (palette, mode string) {
	if source := a.themeSource(); source != nil {
		if palette, mode = source(); palette != "" && mode != "" {
			return palette, mode
		}
	}
	return servedTheme("", "")
}

// themeChoice is one account's answer to "which palette, in which mode". Storing both together matters: a palette the
// visitor never saw in the chosen mode would silently drop half their choice.
type themeChoice struct {
	Palette string `json:"palette"`
	Mode    string `json:"mode"`
}

// themeStore keeps a chosen theme on disk, so it survives the container that wrote it. The browser's localStorage is
// per origin and per device; this is the floor every new browser and every other origin inherits, which is what makes
// a choice feel like a setting rather than a tab-local accident.
type themeStore struct {
	mu   sync.Mutex
	path string
	// choices is keyed by account id. The "" key is the anonymous default: it is what the sign-in and first-run pages
	// wear, and it is written whenever a signed-in account picks a theme, so a fresh browser does not start blank.
	choices map[string]themeChoice
	// configured is appearance.theme from config. It is the answer for any account that has never chosen, and it is
	// read live so a settings change applies without a restart.
	configured func() string
}

// themeStateVersion is the shape of the stored file. A file from another version is refused rather than half-read.
const themeStateVersion = 1

type themeStateFile struct {
	Version int                    `json:"version"`
	Choices map[string]themeChoice `json:"choices"`
}

// openThemeStore reads the file and keeps the store usable even when it cannot: a missing or damaged theme file must
// leave the site themed, not leave every page colourless.
func openThemeStore(path string, configured func() string) *themeStore {
	store := &themeStore{path: path, configured: configured, choices: map[string]themeChoice{}}
	if path == "" {
		return store
	}
	if err := consumeThemeState(store); err != nil && !os.IsNotExist(err) {
		// A version we do not know, or JSON we cannot read: start empty and let the next write replace it. Losing a
		// palette preference is a far smaller harm than refusing to serve the sign-in page.
		store.choices = map[string]themeChoice{}
	}
	return store
}

func consumeThemeState(store *themeStore) error {
	var stored themeStateFile
	if err := statefile.DecodeJSON(store.path, 1<<20, &stored); err != nil {
		return err
	}
	if stored.Version != themeStateVersion {
		return os.ErrInvalid
	}
	for account, choice := range stored.Choices {
		if slices.Contains(appconfig.Themes, choice.Palette) {
			store.choices[account] = choice
		}
	}
	return nil
}

// effective is the choice an account should be shown: its own if it has one, otherwise the anonymous default, and
// failing both the configured theme in whichever mode that palette defines first.
func (s *themeStore) effective(account string) themeChoice {
	if s == nil {
		// A store that was never opened (a handler built by a test, or a page rendered before the stores are up)
		// still has to answer with colours: the alternative is a sign-in page with no theme at all.
		palette, mode := servedTheme("", "")
		return themeChoice{Palette: palette, Mode: mode}
	}
	configured := ""
	if s.configured != nil {
		configured = s.configured()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if choice, ok := s.choices[account]; ok && account != "" {
		return choice
	}
	if choice, ok := s.choices[""]; ok {
		return choice
	}
	palette, mode := servedTheme(configured, "")
	return themeChoice{Palette: palette, Mode: mode}
}

// set records a choice. An empty palette clears the account's entry back to the default, and a signed-in account's
// choice also becomes the anonymous default: the next person to open the sign-in page gets the theme the house is
// already using rather than the one it shipped with.
//
// Only an administrator's pick moves the anonymous default (household=true): the sign-in page is shared by everyone,
// so an ordinary member choosing Latte for themselves must not repaint it for the whole house.
func (s *themeStore) set(account string, choice themeChoice, household bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previousAccount, hadAccount := s.choices[account]
	previousHousehold, hadHousehold := s.choices[""]
	if choice.Palette == "" {
		delete(s.choices, account)
	} else {
		s.choices[account] = choice
		if account != "" && household {
			s.choices[""] = choice
		}
	}
	if err := s.saveLocked(); err != nil {
		if hadAccount {
			s.choices[account] = previousAccount
		} else {
			delete(s.choices, account)
		}
		if account != "" {
			if hadHousehold {
				s.choices[""] = previousHousehold
			} else {
				delete(s.choices, "")
			}
		}
		return err
	}
	return nil
}

func (s *themeStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	stored := themeStateFile{Version: themeStateVersion, Choices: s.choices}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
		return err
	}
	return writeJSONFile(s.path, stored, ".theme-*")
}

// apiTheme reads and writes the stored choice. A GET answers with the caller's effective theme, so a browser that has
// never been to this origin still opens in the right palette; a PUT stores one.
func (m *multiServer) apiTheme(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	identity, _ := identityFromRequest(r)
	switch r.Method {
	case http.MethodGet:
		choice := m.themes.effective(identity.ID)
		writeJSON(w, http.StatusOK, map[string]any{
			"palette": choice.Palette,
			"mode":    choice.Mode,
			"label":   appconfig.ThemeLabels[choice.Palette],
			"default": defaultThemeName(m.defaultTheme()),
			// The modes this palette defines, so a client offers a light/dark control only where it means something.
			"modes": appconfig.ThemeModes[choice.Palette],
			// Which account this answer belongs to. The browser cannot ask "has the account changed?" any other way,
			// and without it a pick made on a shared browser outlives the sign-in that made it.
			"account": identity.ID,
		})
	case http.MethodPut, http.MethodPost:
		var input struct {
			Palette string `json:"palette"`
			Mode    string `json:"mode"`
		}
		if err := decodeJSONRequest(w, r, 4096, &input, true); err != nil {
			http.Error(w, "Invalid theme", http.StatusBadRequest)
			return
		}
		requested := strings.ToLower(strings.TrimSpace(input.Palette))
		if requested == "" {
			// An empty palette means "forget my choice"; the account falls back to the default.
			if err := m.themes.set(identity.ID, themeChoice{}, false); err != nil {
				http.Error(w, "Could not save the theme: "+err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !slices.Contains(appconfig.Themes, requested) {
			http.Error(w, "Unknown theme", http.StatusBadRequest)
			return
		}
		palette, mode := servedTheme(requested, input.Mode)
		if err := m.themes.set(identity.ID, themeChoice{Palette: palette, Mode: mode}, identity.Administrator()); err != nil {
			http.Error(w, "Could not save the theme: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// themedShell writes the palette onto the app shell's <html> tag and repaints its status-bar colour to match. Both are
// string surgery on a document the build produced, which is why they are anchored on the exact tags and a miss is a
// no-op: an app that ships a slightly different <html> line still loads, it just paints in the shipped default.
func themedShell(document, palette, mode string) string {
	return themedShellForAccount(document, palette, mode, "")
}

// themedShellForAccount also names the signed-in account on <html>, so the shell's pre-paint script can tell
// whether a localStorage pick belongs to whoever is looking at this page.
func themedShellForAccount(document, palette, mode, account string) string {
	if palette == "" || mode == "" {
		return document
	}
	attributes := ` data-palette="` + template.HTMLEscapeString(palette) + `" data-theme="` + template.HTMLEscapeString(mode) + `"`
	if account != "" {
		attributes += ` data-account="` + template.HTMLEscapeString(account) + `"`
	}
	document = strings.Replace(document, `<html lang="en">`, `<html lang="en"`+attributes+`>`, 1)
	backgrounds := appconfig.ThemeBackground
	if mode == "light" {
		backgrounds = appconfig.ThemeBackgroundLight
	}
	if background, ok := backgrounds[palette]; ok {
		// The shipped documents carry the default theme's dark background; read that value from the generated token
		// tables rather than repeating it here, so retuning the default palette cannot break the swap silently.
		shipped := appconfig.ThemeBackground[appconfig.DefaultTheme]
		document = strings.Replace(document, `content="`+template.HTMLEscapeString(shipped)+`"`, `content="`+template.HTMLEscapeString(background)+`"`, 1)
	}
	return document
}

// themeAttributes is what the server-rendered pages interpolate into <html>. html/template escapes attribute values,
// and both halves are validated against the generated theme tables before they get here, so this is a plain string.
func (m *multiServer) themeAttributes() (palette, mode string) {
	choice := m.themes.effective("")
	return choice.Palette, choice.Mode
}

// defaultTheme is the theme this server ships with, from config. Only ever read.
func (m *multiServer) defaultTheme() string {
	if m.cfg.DefaultTheme != "" {
		return m.cfg.DefaultTheme
	}
	return appconfig.DefaultTheme
}
