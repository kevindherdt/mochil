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
