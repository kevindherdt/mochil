package jellyfinsource

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestArtworkProxyAuthPathsContentTypeAndBounds(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	fake := newCatalogueFake(t)
	views := []View{{ID: "view-movies", Name: "Movies", CollectionType: "movies", Count: 1}}
	service, store, connectionID := seedCatalogueService(t, fake, views, time.Now())
	libraryID := LibraryID(connectionID, "view-movies")

	fake.artworkBody = []byte("poster-bytes")
	poster, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
	if err != nil {
		t.Fatalf("poster: %v", err)
	}
	if !bytes.Equal(poster.Data, fake.artworkBody) || poster.ContentType != "image/jpeg" {
		t.Fatalf("poster = %#v", poster)
	}
	if len(fake.artworkRequests) != 1 {
		t.Fatalf("artwork requests = %d", len(fake.artworkRequests))
	}
	request := fake.artworkRequests[0]
	if request.Path != "/Items/movie-1/Images/Primary" || request.Query.Get("maxHeight") != "440" || request.Query.Get("quality") != "90" {
		t.Fatalf("poster request = %+v", request)
	}
	if !strings.Contains(request.Header.Get("X-Emby-Authorization"), `Token="`+fake.token+`"`) {
		t.Fatalf("poster auth header = %q", request.Header.Get("X-Emby-Authorization"))
	}
	if request.Query.Get("api_key") != "" || request.Query.Get("Token") != "" {
		t.Fatalf("token leaked into query: %v", request.Query)
	}

	fake.artworkBody = []byte("backdrop-bytes")
	backdrop, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "backdrop")
	if err != nil {
		t.Fatalf("backdrop: %v", err)
	}
	if !bytes.Equal(backdrop.Data, fake.artworkBody) {
		t.Fatalf("backdrop data = %q", backdrop.Data)
	}
	last := fake.artworkRequests[len(fake.artworkRequests)-1]
	if last.Path != "/Items/movie-1/Images/Backdrop/0" || last.Query.Get("maxWidth") != "960" {
		t.Fatalf("backdrop request = %+v", last)
	}

	// Ownership, malformed ids and unsupported views never reach Jellyfin.
	before := len(fake.artworkRequests)
	for _, check := range []struct {
		account, library, item string
	}{
		{"other", libraryID, "movie-1"},
		{"acct", LibraryID(connectionID, "view-missing"), "movie-1"},
		{"acct", "jellyfin:" + connectionID + ":view-movies", "movie-1"},
		{"acct", libraryID, "bad/../id"},
		{"acct", libraryID, "has space"},
	} {
		if _, err := service.Artwork(context.Background(), check.account, check.library, check.item, "poster"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Artwork(%+v) error = %v, want ErrNotFound", check, err)
		}
	}
	if len(fake.artworkRequests) != before {
		t.Fatal("invalid artwork request reached Jellyfin")
	}

	fake.artworkContentType = "text/html"
	if _, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster"); !errors.Is(err, ErrBadResponse) {
		t.Fatalf("non-image content type error = %v", err)
	}
	fake.artworkContentType = "image/png; charset=binary"
	fake.artworkBody = []byte("png")
	if artwork, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster"); err != nil || artwork.ContentType != "image/png" {
		t.Fatalf("parameterised image content type = %#v, %v", artwork, err)
	}

	fake.artworkContentType = "image/jpeg"
	fake.artworkBody = make([]byte, maximumArtworkBytes+1)
	if _, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster"); !errors.Is(err, ErrBadResponse) {
		t.Fatalf("oversized artwork error = %v", err)
	}
	fake.artworkBody = make([]byte, maximumArtworkBytes)
	if artwork, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster"); err != nil || len(artwork.Data) != maximumArtworkBytes {
		t.Fatalf("max-size artwork error = %v len=%d", err, len(artwork.Data))
	}

	fake.artworkStatus = http.StatusNotFound
	if _, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("upstream 404 error = %v", err)
	}
	fake.artworkStatus = http.StatusFound
	if _, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster"); !errors.Is(err, ErrRedirect) {
		t.Fatalf("redirect error = %v", err)
	}
	fake.artworkStatus = http.StatusForbidden
	if _, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster"); !errors.Is(err, ErrReauth) {
		t.Fatalf("403 error = %v", err)
	}
	if list := store.ListSummaries("acct"); list[0].Status != StatusReauth {
		t.Fatalf("status after artwork 403 = %q", list[0].Status)
	}
}
