package jellyfinsource

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func artworkRedirectLibrary(t *testing.T) (*Service, *catalogueFake, string) {
	t.Helper()
	fake := newCatalogueFake(t)
	views := []View{{ID: "view-movies", Name: "Movies", CollectionType: "movies", Count: 1}}
	service, _, connectionID := seedCatalogueService(t, fake, views, time.Now())
	return service, fake, LibraryID(connectionID, "view-movies")
}

func artworkRedirectServer(t *testing.T, location string, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			hits.Add(1)
		}
		w.Header().Set("Location", location)
		w.WriteHeader(http.StatusFound)
	}))
	t.Cleanup(server.Close)
	return server
}

func artworkImageServer(t *testing.T, contentType string, body []byte, hits *atomic.Int32) (*httptest.Server, *sync.Mutex, *[]string, *[]string, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var authHeaders, cookieHeaders, methods []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if hits != nil {
			hits.Add(1)
		}
		authHeaders = append(authHeaders, r.Header.Get("X-Emby-Authorization"))
		cookieHeaders = append(cookieHeaders, r.Header.Get("Cookie"))
		methods = append(methods, r.Method)
		mu.Unlock()
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	return server, &mu, &authHeaders, &cookieHeaders, &methods
}

func TestArtworkPosterRedirectToPublicTargetWithoutAuthForwarding(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	service, fake, libraryID := artworkRedirectLibrary(t)
	target, mu, authHeaders, cookieHeaders, methods := artworkImageServer(t, "image/jpeg", []byte("cdn-poster"), nil)
	fake.artworkLocation = target.URL + "/poster/s332/img?size=large"

	poster, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
	if err != nil {
		t.Fatalf("redirected poster: %v", err)
	}
	if !bytes.Equal(poster.Data, []byte("cdn-poster")) || poster.ContentType != "image/jpeg" {
		t.Fatalf("redirected poster = %#v", poster)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*authHeaders) != 1 || (*authHeaders)[0] != "" {
		t.Fatalf("redirected target auth headers = %#v", *authHeaders)
	}
	if len(*cookieHeaders) != 1 || (*cookieHeaders)[0] != "" {
		t.Fatalf("redirected target cookie headers = %#v", *cookieHeaders)
	}
	if len(*methods) != 1 || (*methods)[0] != http.MethodGet {
		t.Fatalf("redirected target methods = %#v", *methods)
	}
	if len(fake.artworkRequests) != 1 {
		t.Fatalf("original artwork requests = %d", len(fake.artworkRequests))
	}
	if !strings.Contains(fake.artworkRequests[0].Header.Get("X-Emby-Authorization"), `Token="`+fake.token+`"`) {
		t.Fatalf("original request lost auth header: %q", fake.artworkRequests[0].Header.Get("X-Emby-Authorization"))
	}
}

func TestArtworkBackdropRedirectWorks(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	service, fake, libraryID := artworkRedirectLibrary(t)
	target, _, authHeaders, cookieHeaders, _ := artworkImageServer(t, "image/png", []byte("cdn-backdrop"), nil)
	fake.artworkLocation = target.URL + "/backdrop.png"

	backdrop, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "backdrop")
	if err != nil {
		t.Fatalf("redirected backdrop: %v", err)
	}
	if !bytes.Equal(backdrop.Data, []byte("cdn-backdrop")) || backdrop.ContentType != "image/png" {
		t.Fatalf("redirected backdrop = %#v", backdrop)
	}
	if len(fake.artworkRequests) != 1 || fake.artworkRequests[0].Path != "/Items/movie-1/Images/Backdrop/0" {
		t.Fatalf("backdrop original request = %#v", fake.artworkRequests)
	}
	if len(*authHeaders) != 1 || (*authHeaders)[0] != "" || len(*cookieHeaders) != 1 || (*cookieHeaders)[0] != "" {
		t.Fatalf("backdrop target headers auth=%#v cookie=%#v", *authHeaders, *cookieHeaders)
	}
}

func TestArtworkRelativeRedirectLocation(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	service, fake, libraryID := artworkRedirectLibrary(t)
	fake.artworkLocation = "/cdn/relative-poster.jpg"

	poster, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
	if err != nil {
		t.Fatalf("relative redirect poster: %v", err)
	}
	if !bytes.Equal(poster.Data, []byte("cdn-relative-image")) || poster.ContentType != "image/jpeg" {
		t.Fatalf("relative redirect poster = %#v", poster)
	}
	last := fake.requests[len(fake.requests)-1]
	if last.Path != "/cdn/relative-poster.jpg" || last.Method != http.MethodGet {
		t.Fatalf("relative redirect request = %+v", last)
	}
	if last.Header.Get("X-Emby-Authorization") != "" || last.Header.Get("Cookie") != "" {
		t.Fatalf("relative redirect forwarded credentials: %v", last.Header)
	}
}

func TestArtworkRedirectChainAcceptsThreeHopsAndRejectsFour(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")

	t.Run("three hops accepted", func(t *testing.T) {
		service, fake, libraryID := artworkRedirectLibrary(t)
		final, _, _, _, _ := artworkImageServer(t, "image/jpeg", []byte("three-hop-image"), nil)
		hop2 := artworkRedirectServer(t, final.URL+"/final.jpg", nil)
		hop1 := artworkRedirectServer(t, hop2.URL+"/hop2", nil)
		fake.artworkLocation = hop1.URL + "/hop1"

		poster, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
		if err != nil {
			t.Fatalf("three-hop poster: %v", err)
		}
		if !bytes.Equal(poster.Data, []byte("three-hop-image")) {
			t.Fatalf("three-hop poster data = %q", poster.Data)
		}
	})

	t.Run("four hops rejected", func(t *testing.T) {
		service, fake, libraryID := artworkRedirectLibrary(t)
		var finalHits atomic.Int32
		final, _, _, _, _ := artworkImageServer(t, "image/jpeg", []byte("four-hop-image"), &finalHits)
		hop3 := artworkRedirectServer(t, final.URL+"/final.jpg", nil)
		hop2 := artworkRedirectServer(t, hop3.URL+"/hop3", nil)
		hop1 := artworkRedirectServer(t, hop2.URL+"/hop2", nil)
		fake.artworkLocation = hop1.URL + "/hop1"

		_, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
		if !errors.Is(err, ErrRedirect) {
			t.Fatalf("four-hop error = %v, want ErrRedirect", err)
		}
		if finalHits.Load() != 0 {
			t.Fatalf("fourth redirect target was contacted %d times", finalHits.Load())
		}
		if strings.Contains(err.Error(), fake.token) || strings.Contains(err.Error(), final.URL) {
			t.Fatalf("error leaked token or URL: %v", err)
		}
	})
}

func TestArtworkRedirectLoopIsRejected(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	service, fake, libraryID := artworkRedirectLibrary(t)
	fake.artworkLocation = "/Items/movie-1/Images/Primary?maxHeight=440&quality=90"

	_, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
	if !errors.Is(err, ErrRedirect) {
		t.Fatalf("redirect loop error = %v, want ErrRedirect", err)
	}
	if strings.Contains(err.Error(), fake.token) {
		t.Fatalf("redirect loop error leaked token: %v", err)
	}
}

func TestArtworkRedirectFinalResponseValidation(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")

	t.Run("non-image rejected", func(t *testing.T) {
		service, fake, libraryID := artworkRedirectLibrary(t)
		target, _, _, _, _ := artworkImageServer(t, "text/html", []byte("<html>not an image</html>"), nil)
		fake.artworkLocation = target.URL + "/secret-cdn-path"

		_, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
		if !errors.Is(err, ErrBadResponse) {
			t.Fatalf("non-image redirect error = %v, want ErrBadResponse", err)
		}
		if strings.Contains(err.Error(), fake.token) || strings.Contains(err.Error(), "secret-cdn-path") || strings.Contains(err.Error(), "127.0.0.1") {
			t.Fatalf("error leaked token or location: %v", err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		service, fake, libraryID := artworkRedirectLibrary(t)
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		t.Cleanup(target.Close)
		fake.artworkLocation = target.URL + "/missing.jpg"

		_, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing redirect target error = %v, want ErrNotFound", err)
		}
	})

	t.Run("redirected target unauthorized does not flag connection reauth", func(t *testing.T) {
		service, fake, libraryID := artworkRedirectLibrary(t)
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}))
		t.Cleanup(target.Close)
		fake.artworkLocation = target.URL + "/private.jpg"

		_, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
		if !errors.Is(err, ErrBadResponse) {
			t.Fatalf("redirected 401 error = %v, want ErrBadResponse", err)
		}
		if summaries := service.List("acct"); len(summaries) != 1 || summaries[0].Status != StatusConnected {
			t.Fatalf("redirected 401 flagged connection: %#v", summaries)
		}
	})
}

func TestArtworkRedirectToBlockedTargetIsRefusedAndNeverHit(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")

	t.Run("link-local metadata address", func(t *testing.T) {
		service, fake, libraryID := artworkRedirectLibrary(t)
		fake.artworkLocation = "http://169.254.169.254/latest/meta-data/?marker=hidden-location"

		_, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
		if !errors.Is(err, ErrAddressNotAllowed) {
			t.Fatalf("blocked redirect error = %v, want ErrAddressNotAllowed", err)
		}
		if strings.Contains(err.Error(), fake.token) || strings.Contains(err.Error(), "169.254") || strings.Contains(err.Error(), "hidden-location") {
			t.Fatalf("blocked redirect error leaked token or location: %v", err)
		}
	})

	t.Run("loopback target refused after escape hatch is off", func(t *testing.T) {
		service, fake, libraryID := artworkRedirectLibrary(t)
		var targetHits atomic.Int32
		target, _, _, _, _ := artworkImageServer(t, "image/jpeg", []byte("must-not-load"), &targetHits)
		fake.artworkLocation = target.URL + "/private-target"
		fake.artworkBeforeRedirect = func() {
			_ = os.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "")
		}

		_, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
		_ = os.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
		if !errors.Is(err, ErrAddressNotAllowed) {
			t.Fatalf("loopback redirect error = %v, want ErrAddressNotAllowed", err)
		}
		if targetHits.Load() != 0 {
			t.Fatalf("loopback redirect target was contacted %d times", targetHits.Load())
		}
		if strings.Contains(err.Error(), fake.token) || strings.Contains(err.Error(), target.URL) {
			t.Fatalf("loopback redirect error leaked token or URL: %v", err)
		}
	})

	t.Run("redirect URL with credentials refused", func(t *testing.T) {
		service, fake, libraryID := artworkRedirectLibrary(t)
		fake.artworkLocation = "http://user:super-secret@127.0.0.1:1/poster.jpg"

		_, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
		if !errors.Is(err, ErrAddressNotAllowed) {
			t.Fatalf("credentialed redirect error = %v, want ErrAddressNotAllowed", err)
		}
		if strings.Contains(err.Error(), "super-secret") || strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), fake.token) {
			t.Fatalf("credentialed redirect error leaked detail: %v", err)
		}
	})

	t.Run("non-http scheme refused", func(t *testing.T) {
		service, fake, libraryID := artworkRedirectLibrary(t)
		fake.artworkLocation = "file:///etc/passwd"

		_, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
		if !errors.Is(err, ErrAddressNotAllowed) {
			t.Fatalf("file redirect error = %v, want ErrAddressNotAllowed", err)
		}
		if strings.Contains(err.Error(), "/etc/passwd") {
			t.Fatalf("file redirect error leaked location: %v", err)
		}
	})
}

func TestArtworkDirectResponseUnchangedWithRedirectSupport(t *testing.T) {
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	service, fake, libraryID := artworkRedirectLibrary(t)
	fake.artworkBody = []byte("direct-image")

	artwork, err := service.Artwork(context.Background(), "acct", libraryID, "movie-1", "poster")
	if err != nil {
		t.Fatalf("direct artwork: %v", err)
	}
	if !bytes.Equal(artwork.Data, []byte("direct-image")) || artwork.ContentType != "image/jpeg" {
		t.Fatalf("direct artwork = %#v", artwork)
	}
	if len(fake.artworkRequests) != 1 {
		t.Fatalf("direct artwork requests = %d", len(fake.artworkRequests))
	}
	if request := fake.artworkRequests[0]; request.Path != "/Items/movie-1/Images/Primary" || !strings.Contains(request.Header.Get("X-Emby-Authorization"), `Token="`+fake.token+`"`) {
		t.Fatalf("direct artwork request = %+v", request)
	}
}
