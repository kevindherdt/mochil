package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"opdshelf/internal/accounts"
)

func continuity(path string) (*SessionContinuity, http.Handler) {
	sessions := NewSessionContinuity()
	sessions.SetStorePath(path)
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	return sessions, sessions.wrap("reader", "secret", nil, nil, ok, func(*http.Request) bool { return false })
}

func signIn(t *testing.T, handler http.Handler, remember bool) *http.Cookie {
	t.Helper()
	form := url.Values{"username": {"reader"}, "password": {"secret"}, "next": {"/"}}
	if remember {
		form.Set("remember", "1")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, loginPOST(t, handler, form))
	cookies := response.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("sign-in cookies = %#v", cookies)
	}
	return cookies[0]
}

func openWith(handler http.Handler, cookie *http.Cookie) int {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response.Code
}

func TestARememberedSignInSurvivesARestartButAnOrdinaryOneDoesNot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	_, before := continuity(path)
	remembered, ordinary := signIn(t, before, true), signIn(t, before, false)
	if openWith(before, remembered) != http.StatusNoContent || openWith(before, ordinary) != http.StatusNoContent {
		t.Fatal("both sign-ins should work before the restart")
	}
	_, after := continuity(path) // a fresh process reading the same file
	if got := openWith(after, remembered); got != http.StatusNoContent {
		t.Fatalf("the remembered sign-in should survive a restart, got %d", got)
	}
	if got := openWith(after, ordinary); got == http.StatusNoContent {
		t.Fatal("an ordinary sign-in must not survive a restart")
	}
}

func TestTheSessionFileHoldsOnlyHashesIsPrivateAndDiesWithAPasswordChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	_, before := continuity(path)
	cookie := signIn(t, before, true)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), cookie.Value) || strings.Contains(string(data), "secret") {
		t.Fatalf("the file must hold neither the token nor the password: %s", data)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("the file must be private, got %v", info.Mode().Perm())
	}
	changed := NewSessionContinuity()
	changed.SetStorePath(path)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	handler := changed.wrap("reader", "another-password", nil, nil, next, func(*http.Request) bool { return false })
	if got := openWith(handler, cookie); got == http.StatusNoContent {
		t.Fatal("a password change must end remembered sign-ins")
	}
}

func TestSigningOutRemovesTheRememberedSessionFromDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	_, before := continuity(path)
	cookie := signIn(t, before, true)
	request := httptest.NewRequest(http.MethodPost, "/logout", nil)
	request.AddCookie(cookie)
	before.ServeHTTP(httptest.NewRecorder(), request)
	_, after := continuity(path)
	if got := openWith(after, cookie); got == http.StatusNoContent {
		t.Fatal("a signed-out session must not come back after a restart")
	}
}

func TestLogoutStaysLoggedOutAfterConcurrentPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	identity := accounts.Identity{ID: "acct_reader", Username: "reader", Role: accounts.RoleUser}
	auth := newSessionAuth("owner", "pw")
	auth.store = newSessionStore(path, "owner", "pw")
	token, _ := auth.createSession(identity, true)
	var wait sync.WaitGroup
	for range 20 {
		wait.Add(1)
		go func() { defer wait.Done(); auth.persist() }()
	}
	auth.mu.Lock()
	delete(auth.sessions, sessionKey(token))
	auth.mu.Unlock()
	auth.persist()
	wait.Wait()
	if len(newSessionStore(path, "owner", "pw").load(time.Now())) != 0 {
		t.Fatal("a signed-out remembered session came back from disk")
	}
}
