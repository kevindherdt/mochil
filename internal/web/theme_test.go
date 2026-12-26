package web

// The theme has to survive three separate things, and each one failed silently before this:
//
//   · a page painted before any CSS runs — the generated stylesheet defines colours only inside [data-palette]
//     blocks, so a document without the attribute has no background and no text colour at all;
//   · a palette that does not define the requested mode — Latte ships light only and Mocha dark only, so asking
//     either for the other paints the same colours twice and makes the mode control look broken;
//   · a container rebuild — the choice lived in localStorage, which is per origin and dies with the browser
//     profile, so "the theme I picked" was really "the theme I picked in this tab on this device".
//
// These assert the decisions rather than the colours: the values come from design/tokens.json and are regenerated,
// so pinning them here would just make the gate disagree with the generator.
import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mochil/internal/accounts"
	"mochil/internal/appconfig"
)

func shippedDefaultShell() string {
	return `<html lang="en"><head><meta name="theme-color" content="` + appconfig.ThemeBackground[appconfig.DefaultTheme] + `" /></head></html>`
}

func TestDefaultThemeNameFallsBackRatherThanGoingBlank(t *testing.T) {
	t.Parallel()
	cases := []struct{ configured, want string }{
		{"", appconfig.DefaultTheme},
		{"  ", appconfig.DefaultTheme},
		{"  DUSK ", "dusk"},
		{"no-such-palette", appconfig.DefaultTheme},
		{appconfig.Themes[0], appconfig.Themes[0]},
	}
	for _, c := range cases {
		if got := defaultThemeName(c.configured); got != c.want {
			t.Errorf("defaultThemeName(%q) = %q, want %q", c.configured, got, c.want)
		}
		if got := defaultThemeName(c.configured); got == "" {
			t.Errorf("defaultThemeName(%q) returned an empty palette; that renders a page with no colours", c.configured)
		}
	}
}

// A palette asked for a mode it does not define must answer with a mode it does. This is the bug that made the
// light/dark control look broken on Latte and Mocha: the attribute was written as asked, and the stylesheet had no
// block to match it, so the page kept the previous colours.
func TestServedThemeOnlyEverReturnsAModeThePaletteDefines(t *testing.T) {
	t.Parallel()
	for _, palette := range appconfig.Themes {
		modes := appconfig.ThemeModes[palette]
		if len(modes) == 0 {
			t.Fatalf("%s declares no modes; servedTheme would answer dark for a palette that has no dark block", palette)
		}
		for _, requested := range []string{"dark", "light", "", "sepia", "DARK"} {
			gotPalette, gotMode := servedTheme(palette, requested)
			if gotPalette != palette {
				t.Errorf("servedTheme(%q, %q) palette = %q, want %q", palette, requested, gotPalette, palette)
			}
			found := false
			for _, mode := range modes {
				if mode == gotMode {
					found = true
				}
			}
			if !found {
				t.Errorf("servedTheme(%q, %q) mode = %q, which %s does not define (%v)", palette, requested, gotMode, palette, modes)
			}
		}
	}
}

// A store that was never opened still has to answer. Handlers are built in tests, and pages are rendered during
// startup before the stores come up; a nil store that panicked or answered "" would take the sign-in page with it.
func TestUnopenedThemeStoreStillAnswersWithColours(t *testing.T) {
	t.Parallel()
	var store *themeStore
	choice := store.effective("")
	if choice.Palette == "" || choice.Mode == "" {
		t.Fatalf("nil store answered %+v; a page carrying data-palette=\"\" has no colours", choice)
	}
}

func TestThemeStoreKeepsAChoiceAcrossReopening(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "theme.json")
	store := openThemeStore(path, func() string { return "" })
	if err := store.set("account-1", themeChoice{Palette: "latte", Mode: "light"}, true); err != nil {
		t.Fatal(err)
	}

	// Reopening is what a rebuilt container does.
	reopened := openThemeStore(path, func() string { return "" })
	if got := reopened.effective("account-1"); got.Palette != "latte" || got.Mode != "light" {
		t.Fatalf("after reopening, effective(account-1) = %+v, want latte/light", got)
	}
	// And the anonymous default too: the sign-in page is drawn before anyone has an identity.
	if got := reopened.effective(""); got.Palette != "latte" || got.Mode != "light" {
		t.Fatalf("after reopening, the anonymous default = %+v, want latte/light (the sign-in page wears it)", got)
	}
}

func TestThemeStoreRollsBackWhenSaveFails(t *testing.T) {
	t.Parallel()
	store := openThemeStore("", func() string { return "" })
	if err := store.set("admin", themeChoice{Palette: "latte", Mode: "light"}, true); err != nil {
		t.Fatal(err)
	}
	// A regular file where the state directory should be makes the write fail even when running as root.
	blocker := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	store.path = filepath.Join(blocker, "theme.json")

	if err := store.set("admin", themeChoice{Palette: "mocha", Mode: "dark"}, true); err == nil {
		t.Fatal("set succeeded against an unwritable theme path")
	}
	if got := store.effective("admin"); got.Palette != "latte" || got.Mode != "light" {
		t.Fatalf("failed set left the account theme as %+v, want latte/light", got)
	}
	if got := store.effective(""); got.Palette != "latte" || got.Mode != "light" {
		t.Fatalf("failed set left the household theme as %+v, want latte/light", got)
	}

	if err := store.set("admin", themeChoice{}, false); err == nil {
		t.Fatal("clearing the theme succeeded against an unwritable theme path")
	}
	if got := store.effective("admin"); got.Palette != "latte" {
		t.Fatalf("failed clear lost the account theme: %+v", got)
	}
}

func TestThemeStoreIgnoresAPaletteItNoLongerShips(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "theme.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"choices":{"":{"palette":"retired","mode":"dark"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := openThemeStore(path, func() string { return "" })
	if got := store.effective(""); got.Palette != appconfig.DefaultTheme {
		t.Fatalf("effective() = %+v; a retired palette id must fall through to the default, not be served", got)
	}
}

// The app shell is the one document whose attributes decide whether the first paint has colours. Both edits are
// anchored on the shipped tags, so this also catches a build that changes them.
func TestThemeShellWritesThePaletteIntoTheDocument(t *testing.T) {
	t.Parallel()
	shell := shippedDefaultShell()
	shipped := appconfig.ThemeBackground[appconfig.DefaultTheme]
	got := themedShell(shell, "latte", "light")
	if !strings.Contains(got, `data-palette="latte"`) || !strings.Contains(got, `data-theme="light"`) {
		t.Fatalf("themedShell did not write the palette onto <html>: %s", got)
	}
	if strings.Contains(got, `content="`+shipped+`"`) {
		t.Fatalf("themedShell left the status-bar colour on the shipped default %s: %s", shipped, got)
	}
	if want := appconfig.ThemeBackground["latte"]; !strings.Contains(got, `content="`+want+`"`) {
		t.Fatalf("themedShell wrote %s, want latte's own background %s", got, want)
	}
	// An empty answer must not take the pattern with it: the document is served either way.
	if got := themedShell(`<html lang="en"></html>`, "", ""); got != `<html lang="en"></html>` {
		t.Fatalf("themedShell with no palette changed the document: %s", got)
	}
}

// A signed-in member's app shell must arrive already wearing their own palette, not the household default that
// React only corrects after /api/theme answers.
func TestAppShellWearsTheMembersTheme(t *testing.T) {
	t.Parallel()
	store := openThemeStore(filepath.Join(t.TempDir(), "theme.json"), func() string { return "" })
	if err := store.set("admin", themeChoice{Palette: "mocha", Mode: "dark"}, true); err != nil {
		t.Fatal(err)
	}
	if err := store.set("member", themeChoice{Palette: "latte", Mode: "light"}, false); err != nil {
		t.Fatal(err)
	}
	m := &multiServer{themes: store, cfg: MultiConfig{DefaultTheme: "mocha"}}
	shell := []byte(shippedDefaultShell())

	memberRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	memberRequest = memberRequest.WithContext(contextWithIdentity(memberRequest.Context(), accounts.Identity{ID: "member", Username: "member"}))
	recorder := httptest.NewRecorder()
	m.writeNextShell(recorder, memberRequest, shell)
	body := recorder.Body.String()
	for _, want := range []string{`data-palette="latte"`, `data-theme="light"`, `data-account="member"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("member app shell missing %s: %s", want, body)
		}
	}

	anonymous := httptest.NewRecorder()
	m.writeNextShell(anonymous, httptest.NewRequest(http.MethodGet, "/", nil), shell)
	if got := anonymous.Body.String(); !strings.Contains(got, `data-palette="mocha"`) || strings.Contains(got, `data-account=`) {
		t.Fatalf("anonymous app shell = %s, want the household theme with no account marker", got)
	}
}

func TestThemeEndpointRejectsAnUnknownPalette(t *testing.T) {
	t.Parallel()
	handler := newTestHandler(t, MultiConfig{AllowOpen: true})
	request := httptest.NewRequest(http.MethodPut, "/api/theme", strings.NewReader(`{"palette":"no-such-palette","mode":"dark"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("PUT /api/theme with an unknown palette = %d, want 400", recorder.Code)
	}
}

func TestThemeEndpointStoresAChoiceAndReadsItBack(t *testing.T) {
	t.Parallel()
	handler := newTestHandler(t, MultiConfig{AllowOpen: true})
	put := httptest.NewRequest(http.MethodPut, "/api/theme", strings.NewReader(`{"palette":"dusk","mode":"light"}`))
	put.Header.Set("Content-Type", "application/json")
	putRecorder := httptest.NewRecorder()
	handler.ServeHTTP(putRecorder, put)
	if putRecorder.Code != http.StatusNoContent {
		t.Fatalf("PUT /api/theme = %d (%s), want 204", putRecorder.Code, putRecorder.Body.String())
	}

	get := httptest.NewRequest(http.MethodGet, "/api/theme", nil)
	getRecorder := httptest.NewRecorder()
	handler.ServeHTTP(getRecorder, get)
	body := getRecorder.Body.String()
	if !strings.Contains(body, `"palette":"dusk"`) || !strings.Contains(body, `"mode":"light"`) {
		t.Fatalf("GET /api/theme = %s, want the choice just stored", body)
	}
}

// The sign-in page is where "the theme did not stick" was most visible: it shipped data-theme="dark" and a palette
// of its own, so it could not follow any setting at all.
func TestLoginPageIsServedInTheConfiguredPalette(t *testing.T) {
	t.Parallel()
	// Username/password, so the request really reaches the sign-in page. With AllowOpen the app shell answers /login
	// instead and this would pass while the template stayed hardcoded.
	handler := newTestHandler(t, MultiConfig{Username: "owner", Password: "owner password", DefaultTheme: "latte"})
	request := httptest.NewRequest(http.MethodGet, "/login", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	body := recorder.Body.String()
	if !strings.Contains(body, `data-palette="latte"`) {
		t.Fatalf("sign-in page was not served in the configured palette (latte)")
	}
	// Latte is light-only, so the mode has to be the one it defines rather than the hardcoded dark.
	if !strings.Contains(body, `data-theme="light"`) {
		t.Fatalf("sign-in page asked for a mode latte does not define")
	}
}

func TestAMembersThemeDoesNotRepaintTheHousehold(t *testing.T) {
	t.Parallel()
	store := openThemeStore(filepath.Join(t.TempDir(), "theme.json"), func() string { return "" })
	if err := store.set("member", themeChoice{Palette: "latte", Mode: "light"}, false); err != nil {
		t.Fatal(err)
	}
	if got := store.effective("member"); got.Palette != "latte" {
		t.Fatalf("the member's own pick was lost: %+v", got)
	}
	if got := store.effective(""); got.Palette != appconfig.DefaultTheme {
		t.Fatalf("a member's pick became the household default: %+v", got)
	}
	if err := store.set("admin", themeChoice{Palette: "mocha", Mode: "dark"}, true); err != nil {
		t.Fatal(err)
	}
	if got := store.effective(""); got.Palette != "mocha" {
		t.Fatalf("an administrator's pick should set the household default, got %+v", got)
	}
}

func TestRetiredPaletteNamesResolveInConfigAndShell(t *testing.T) {
	t.Parallel()
	if got := defaultThemeName("Catppuccin-Mocha"); got != "mocha" {
		t.Fatalf("defaultThemeName(catppuccin-mocha) = %q, want mocha", got)
	}
	shell := shippedDefaultShell()
	got := themedShell(shell, "latte", "light")
	if want := appconfig.ThemeBackgroundLight["latte"]; want == "" || !strings.Contains(got, `content="`+want+`"`) {
		t.Fatalf("light mode should use the light background %q: %s", want, got)
	}
}

// The shipped documents that repeat the default theme colour must read it from the generated token tables too;
// this pins the static files to tokens.json so retuning the default palette cannot leave a stale status bar behind.
func TestShippedDocumentsCarryTheDefaultThemeColour(t *testing.T) {
	t.Parallel()
	shipped := appconfig.ThemeBackground[appconfig.DefaultTheme]
	page, err := staticFiles.ReadFile("static/404.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), `content="`+shipped+`"`) {
		t.Errorf("static/404.html does not carry the default theme colour %s", shipped)
	}
	manifest, err := staticFiles.ReadFile("static/manifest.webmanifest")
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"background_color", "theme_color"} {
		if !strings.Contains(string(manifest), `"`+field+`": "`+shipped+`"`) {
			t.Errorf("static/manifest.webmanifest %s does not match the default theme colour %s", field, shipped)
		}
	}
}

// The 404 page used to be hardcoded to the Mochil palette in dark, so a reader on Latte who mistyped a URL was thrown
// into a page from a theme they were not using. It now wears whatever the household is wearing.
func TestNotFoundPageWearsTheHouseholdTheme(t *testing.T) {
	t.Parallel()
	handler := newTestHandler(t, MultiConfig{AllowOpen: true, DefaultTheme: "latte"})
	// A dotted path is served by the static branded page rather than the React shell (which paints itself from the
	// same tokens anyway), so this is the page that had the palette baked in.
	request := httptest.NewRequest(http.MethodGet, "/missing.css", nil)
	request.Header.Set("Sec-Fetch-Dest", "style")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("GET /missing.css = %d, want 404", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, `data-palette="latte"`) || !strings.Contains(body, `data-theme="light"`) {
		t.Fatalf("404 page did not wear the configured theme (latte/light): %s", firstLine(body))
	}
}

// The browser cannot ask "is this still my account?" any other way, and without the answer a pick made on a shared
// browser outlives the sign-in that made it and overrides every later account's own theme.
func TestThemeEndpointNamesTheAccountItsAnswerBelongsTo(t *testing.T) {
	t.Parallel()
	handler := newTestHandler(t, MultiConfig{AllowOpen: true})
	request := httptest.NewRequest(http.MethodGet, "/api/theme", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if body := recorder.Body.String(); !strings.Contains(body, `"account"`) {
		t.Fatalf("GET /api/theme = %s, want the account the answer belongs to", body)
	}
}

func firstLine(body string) string {
	if index := strings.IndexByte(body, '\n'); index >= 0 {
		return body[:index]
	}
	return body
}

// A device and the browser of the same account must see one theme, and one account's pick must not leak into another's.
// A live reload reuses the session auth because the credentials did not change. The sign-in and setup pages
// must wear the new handler's theme source rather than the closure captured by the first handler.
func TestLoginPageUsesTheLatestThemeSourceAfterReload(t *testing.T) {
	t.Parallel()
	sessions := NewSessionContinuity()
	open := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	bypass := func(*http.Request) bool { return false }

	sessions.SetThemeSource(func() (string, string) { return "latte", "light" })
	first := sessions.wrap("owner", "owner password", nil, nil, open, bypass)
	login := func(handler http.Handler) string {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/login", nil))
		if response.Code != http.StatusOK {
			t.Fatalf("GET /login = %d, want 200", response.Code)
		}
		return response.Body.String()
	}
	if body := login(first); !strings.Contains(body, `data-palette="latte"`) {
		t.Fatalf("first handler did not use its theme source: %s", firstLine(body))
	}

	sessions.SetThemeSource(func() (string, string) { return "mocha", "dark" })
	second := sessions.wrap("owner", "owner password", nil, nil, open, bypass)
	if body := login(second); !strings.Contains(body, `data-palette="mocha"`) {
		t.Fatalf("login page kept the first handler's theme source after reload: %s", firstLine(body))
	}
}

func TestAndroidThemeIsTheSameStoreAsTheBrowsers(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	store, err := accounts.Open(filepath.Join(directory, "accounts.json"), "owner", "owner password")
	if err != nil {
		t.Fatal(err)
	}
	reader, err := store.Create("reader", "reader password", accounts.RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.Create("other", "other password", accounts.RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	devices, err := newAndroidDeviceStore(filepath.Join(directory, "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	m := &multiServer{androidDevices: devices, cfg: MultiConfig{Username: "owner"}}
	m.accountsStoreField.Store(store)
	m.themes = openThemeStore(filepath.Join(directory, "theme.json"), func() string { return "" })
	readerToken, _, _ := devices.issue(reader.ID, "Reader phone")
	otherToken, _, _ := devices.issue(other.ID, "Other phone")

	call := func(token, method, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/android/v1/theme", strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		m.androidAPI(w, r)
		return w
	}
	if got := call("", http.MethodGet, ""); got.Code != http.StatusUnauthorized {
		t.Fatalf("no token: %d, want 401", got.Code)
	}
	if got := call(readerToken, http.MethodPut, `{"palette":"nope","mode":"dark"}`); got.Code != http.StatusBadRequest {
		t.Fatalf("unknown palette: %d, want 400", got.Code)
	}
	if got := call(readerToken, http.MethodPut, `{"palette":"latte","mode":"dark"}`); got.Code != http.StatusNoContent {
		t.Fatalf("PUT: %d %s", got.Code, got.Body.String())
	}
	got := call(readerToken, http.MethodGet, "")
	for _, want := range []string{`"palette":"latte"`, `"mode":"light"`, `"modes":["light"]`, `"label"`, `"default"`} {
		if !strings.Contains(got.Body.String(), want) {
			t.Fatalf("GET after PUT = %s, missing %s", got.Body.String(), want)
		}
	}
	// What the browser (same account, session identity) reads is the same record.
	if choice := m.themes.effective(reader.ID); choice.Palette != "latte" {
		t.Fatalf("store holds %+v for the account, want latte", choice)
	}
	if body := call(otherToken, http.MethodGet, "").Body.String(); strings.Contains(body, `"palette":"latte"`) {
		t.Fatalf("another account inherited the pick: %s", body)
	}
}
