package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The limit counts wrong guesses per address. Clearing it on any success let someone with a valid account of their own
// (or anyone sharing a proxy address with one) alternate nine wrong guesses against another account with one correct
// sign-in, and never be locked out.
func TestASuccessfulSignInDoesNotWipeTheFailuresBeforeIt(t *testing.T) {
	t.Parallel()
	handler := newSessionAuth("reader", "secret").wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }), func(*http.Request) bool { return false })
	attempt := func(password string) int {
		request := httptest.NewRequest(http.MethodGet, "/opds", nil)
		request.RemoteAddr = "192.0.2.77:5000"
		request.SetBasicAuth("reader", password)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}
	for round := 0; round < 3; round++ {
		for guess := 0; guess < 4; guess++ {
			attempt("wrong")
		}
		attempt("secret") // the attacker's own valid account
	}
	// 12 wrong guesses have been made in total; the next one must be refused outright, even with the right password.
	if code := attempt("secret"); code != http.StatusTooManyRequests {
		t.Fatalf("after 12 wrong guesses interleaved with successes, a request = %d, want 429", code)
	}
}
