package web

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// The theme pre-paint script and the avatar's inline bootstrap both lived in the retired shell. Nothing the server
// still answers carries an inline script, so the hash path has no page to exercise it through any more — but the
// policy builder keeps it, because a page that grew one would otherwise be silently blocked and the failure looks like
// "my theme is wrong", not "my script was refused". Assert the builder itself rather than a page that no longer exists.
func TestPolicyCarriesTheHashOfAnInlineScript(t *testing.T) {
	t.Parallel()
	inline := `document.documentElement.dataset.palette = "eink";`
	body := `<!doctype html><html><head><script>` + inline + `</script></head><body></body></html>`

	policy := documentPolicy(inlineScriptHashes(body), policyOptions{})
	sum := sha256.Sum256([]byte(inline))
	want := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	if !strings.Contains(policy, want) {
		t.Fatalf("policy %q does not carry the hash of the inline script (%s)", policy, want)
	}
}

// A page with no inline script must not carry a stray empty hash directive.
func TestPolicyOmitsTheHashWhenThereIsNoInlineScript(t *testing.T) {
	t.Parallel()
	policy := documentPolicy(inlineScriptHashes(`<!doctype html><html><body></body></html>`), policyOptions{})
	if strings.Contains(policy, "sha256-") {
		t.Fatalf("policy %q carries a hash for a page with no inline script", policy)
	}
}

// The reader ships and draws covers as data: and blob: images — the navigator paints stand-in covers and scene
// backgrounds that way, and a policy of img-src 'self' alone renders them blank.
func TestTheReaderStillAllowsGeneratedCovers(t *testing.T) {
	t.Parallel()
	server := &multiServer{}
	response := httptest.NewRecorder()
	server.serveStatic(response, httptest.NewRequest(http.MethodGet, "/reader", nil), "static/reader-readium.html")
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d", response.Code)
	}
	policy := response.Header().Get("Content-Security-Policy")
	for _, directive := range []string{"img-src 'self' data: blob:", "media-src 'self' data: blob:"} {
		if !strings.Contains(policy, directive) {
			t.Fatalf("policy %q dropped %q", policy, directive)
		}
	}
}

// The Readium reader renders chapters in blob: frames that inherit the reader's policy, and WebKit
// refuses them when frame-ancestors is 'none'. The reader route must allow its own frames; every
// other page keeps 'none'.
func TestTheReaderAllowsItsOwnBlobFrames(t *testing.T) {
	t.Parallel()
	server := &multiServer{}
	response := httptest.NewRecorder()
	server.reader(response, httptest.NewRequest(http.MethodGet, "/reader/library/book", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d", response.Code)
	}
	policy := response.Header().Get("Content-Security-Policy")
	if !strings.Contains(policy, "frame-ancestors 'self'") || strings.Contains(policy, "frame-ancestors 'none'") {
		t.Fatalf("reader policy %q must allow frame-ancestors 'self' and not 'none'", policy)
	}
}

func TestEveryOtherPageKeepsFrameAncestorsNone(t *testing.T) {
	t.Parallel()
	themes := openThemeStore(filepath.Join(t.TempDir(), "theme.json"), func() string { return "" })
	server := &multiServer{themes: themes, androidPairings: newAndroidPairingStore()}

	shell := httptest.NewRecorder()
	server.writeNextShell(shell, httptest.NewRequest(http.MethodGet, "/", nil), []byte(`<!doctype html><html><head></head><body></body></html>`))

	auth := newSessionAuth("someone", "a-password")
	login := httptest.NewRecorder()
	auth.loginPage(login, httptest.NewRequest(http.MethodGet, "/login", nil), http.StatusOK, "")
	setup := httptest.NewRecorder()
	auth.setupPage(setup, httptest.NewRequest(http.MethodGet, "/setup", nil), http.StatusOK, "")
	pairing := httptest.NewRecorder()
	server.androidPairingPage(pairing, httptest.NewRequest(http.MethodGet, "/pair", nil))

	pages := map[string]*httptest.ResponseRecorder{
		"shell": shell, "login": login, "setup": setup, "pairing": pairing,
	}
	for name, response := range pages {
		policy := response.Header().Get("Content-Security-Policy")
		if !strings.Contains(policy, "frame-ancestors 'none'") || strings.Contains(policy, "frame-ancestors 'self'") {
			t.Errorf("%s policy %q must keep frame-ancestors 'none'", name, policy)
		}
	}
}

// The sign-in page draws its field icons from data: images and was refusing them, so the lock and the user
// icon were broken on the screen that asks for a password.
func TestTheSignInPageAllowsItsOwnIcons(t *testing.T) {
	t.Parallel()
	auth := newSessionAuth("someone", "a-password")
	response := httptest.NewRecorder()
	auth.loginPage(response, httptest.NewRequest(http.MethodGet, "/login", nil), http.StatusOK, "")
	policy := response.Header().Get("Content-Security-Policy")
	if !strings.Contains(policy, "img-src 'self' data:") {
		t.Fatalf("policy %q blocks the page's own icons", policy)
	}
}
