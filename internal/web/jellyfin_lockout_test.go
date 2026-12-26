package web

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"mochil/internal/accounts"
)

func TestJellyfinSignInLocksOutPasswordGuessing(t *testing.T) {
	t.Parallel()
	handler, err := NewMulti(MultiConfig{Username: "reader", Password: "secret"}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer handler.(interface{ Close() }).Close()
	attempt := func(password string) int {
		request := httptest.NewRequest(http.MethodPost, "/Users/AuthenticateByName", bytes.NewBufferString(`{"Username":"reader","Pw":"`+password+`"}`))
		request.RemoteAddr = "203.0.113.9:5555"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}
	for i := 0; i < jellyfinFailureLimit; i++ {
		if code := attempt("wrong"); code != http.StatusUnauthorized {
			t.Fatalf("guess %d: status %d", i, code)
		}
	}
	if code := attempt("secret"); code != http.StatusTooManyRequests {
		t.Fatalf("even the right password must wait once locked out, got %d", code)
	}
}

func TestJellyfinSignInSuccessDoesNotClearFailureCount(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	accountsPath := filepath.Join(directory, "accounts.json")
	accountStore, err := accounts.Open(accountsPath, "owner", "owner password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accountStore.Create("reader", "reader password", accounts.RoleUser); err != nil {
		t.Fatal(err)
	}
	handler, err := NewMulti(MultiConfig{
		PublicURL:     "https://media.example",
		Username:      "owner",
		Password:      "owner password",
		AccountsState: accountsPath,
		ReadingState:  filepath.Join(directory, "reading.json"),
	}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer handler.(interface{ Close() }).Close()
	attempt := func(username, password string) int {
		body := bytes.NewBufferString(`{"Username":"` + username + `","Pw":"` + password + `"}`)
		request := httptest.NewRequest(http.MethodPost, "/Users/AuthenticateByName", body)
		request.Header.Set("Content-Type", "application/json")
		request.RemoteAddr = "203.0.113.9:5555"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}
	for round := 0; round < 3; round++ {
		for i := 0; i < jellyfinFailureLimit-1; i++ {
			attempt("owner", "wrong")
		}
		attempt("reader", "reader password")
	}
	if code := attempt("owner", "owner password"); code != http.StatusTooManyRequests {
		t.Fatalf("a successful sign-in for another account cleared the guesses; status = %d, want 429", code)
	}
}
