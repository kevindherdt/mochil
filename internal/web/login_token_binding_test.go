package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// A form token is only good in the browser it was issued to. Anyone can fetch a token from /login; without the cookie
// binding they could post it from a victim's browser with their own credentials (login CSRF).
func TestALoginTokenFromAnotherBrowserIsRefused(t *testing.T) {
	t.Parallel()
	auth := newSessionAuth("reader", "secret")
	handler := auth.wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}), func(*http.Request) bool { return false })
	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/login", nil))
	form := url.Values{"csrf": {csrfToken(t, page.Body.String())}, "username": {"reader"}, "password": {"secret"}}
	post := func(withCookie bool) int {
		request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if withCookie {
			request.AddCookie(&http.Cookie{Name: loginTokenCookieName, Value: form.Get("csrf")})
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}
	if code := post(false); code != http.StatusBadRequest {
		t.Fatalf("a token with no matching cookie = %d, want 400", code)
	}
	// The failed attempt spent the token, so even the right browser needs a fresh page: one try per token.
	if code := post(true); code != http.StatusBadRequest {
		t.Fatalf("a spent token = %d, want 400", code)
	}
}

// A browser that renders the page twice — a prefetch, a reload, a restored tab — must not end up with a form whose
// token the second render replaced. Firefox loads the login document a second time as an image, so an unconditional
// mint bricked sign-in there for everyone while Chromium signed in fine.
func TestASecondRenderKeepsTheTokenTheBrowserHolds(t *testing.T) {
	t.Parallel()
	auth := newSessionAuth("reader", "secret")
	handler := auth.wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}), func(*http.Request) bool { return false })
	render := func(cookie string) (*httptest.ResponseRecorder, string) {
		request := httptest.NewRequest(http.MethodGet, "/login", nil)
		if cookie != "" {
			request.AddCookie(&http.Cookie{Name: loginTokenCookieName, Value: cookie})
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		for _, c := range response.Result().Cookies() {
			if c.Name == loginTokenCookieName {
				return response, c.Value
			}
		}
		t.Fatalf("the rendered page carried no %s cookie", loginTokenCookieName)
		return nil, ""
	}
	first, firstCookie := render("")
	if token := csrfToken(t, first.Body.String()); token != firstCookie {
		t.Fatalf("first render: form token %q does not match its cookie %q", token, firstCookie)
	}
	// The image fetch: same document, cookie already held.
	second, secondCookie := render(firstCookie)
	if secondCookie != firstCookie {
		t.Fatalf("the second render replaced the bound token: %q then %q", firstCookie, secondCookie)
	}
	// And the form the reader is looking at still signs them in: the token was reused, not merely re-set.
	form := url.Values{"csrf": {csrfToken(t, second.Body.String())}, "username": {"reader"}, "password": {"secret"}}
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(&http.Cookie{Name: loginTokenCookieName, Value: secondCookie})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("signing in after a second render = %d, want 303", response.Code)
	}
}
