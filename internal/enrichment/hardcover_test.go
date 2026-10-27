package enrichment

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestHardcoverSearchUsesBearerTokenAndPreservesSearchOrder(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		calls++
		if request.URL.String() != hardcoverEndpoint || request.Method != http.MethodPost || request.Header.Get("Authorization") != "Bearer private-token" {
			t.Fatalf("unexpected request: %s", request.URL)
		}
		body, _ := io.ReadAll(request.Body)
		var response string
		if strings.Contains(string(body), "SearchBooks") {
			if !strings.Contains(string(body), `Dune Frank Herbert`) {
				t.Fatalf("author was not included in search: %s", body)
			}
			response = `{"data":{"search":{"ids":[2,1]}}}`
		} else {
			response = `{"data":{"books":[{"id":1,"title":"Dune Messiah","release_year":1969,"slug":"dune-messiah","contributions":[{"author":{"name":"Frank Herbert"}}]},{"id":2,"title":"Dune","release_year":1965,"slug":"dune","description":"Desert politics.","cached_image":{"url":"https://assets.hardcover.app/dune.jpg"},"contributions":[{"author":{"name":"Frank Herbert"}}]}]}}`
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response))}, nil
	})}
	provider := NewHardcover("private-token", client)
	for range 2 {
		results, err := provider.Search(context.Background(), Query{Title: "Dune", Author: "Frank Herbert"})
		if err != nil || len(results) != 2 || results[0].Title != "Dune" || results[0].Year != 1965 || results[0].Authors[0] != "Frank Herbert" || results[0].CoverURL == "" {
			t.Fatalf("results=%#v err=%v", results, err)
		}
	}
	if calls != 2 {
		t.Fatalf("requests=%d, want two provider calls followed by cache hit", calls)
	}
}

func TestHardcoverRejectsMissingTokenAndGraphQLErrors(t *testing.T) {
	if _, err := NewHardcover("", nil).Search(context.Background(), Query{Title: "Book"}); err == nil {
		t.Fatal("missing token was accepted")
	}
	provider := NewHardcover("token", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"errors":[{"message":"no"}]}`))}, nil
	})})
	if _, err := provider.Search(context.Background(), Query{Title: "Book"}); err == nil {
		t.Fatal("GraphQL error was accepted")
	}
}

func TestHardcoverConnectionCheckUsesCurrentUser(t *testing.T) {
	provider := NewHardcover("private-token", &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(request.Body)
		if !strings.Contains(string(body), "ConnectionStatus") || request.Header.Get("Authorization") != "Bearer private-token" {
			t.Fatalf("unexpected connection request: %s", body)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"data":{"me":[{"id":7}]}}`))}, nil
	})})
	if err := provider.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
}
