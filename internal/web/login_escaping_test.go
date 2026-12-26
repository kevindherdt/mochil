package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// The sign-in page is reachable without a session, and `next` comes straight from the query string. It
// lands in a hidden input's value, so a quote in it used to end the attribute and let the rest of the
// value become markup — an injected meta refresh on the page a person is about to type their password
// into. The template engine is now html/template; this pins that the escaping is what does the work.
func TestLoginPageEscapesTheNextParameter(t *testing.T) {
	t.Parallel()
	hostile := "/?x=\"><meta http-equiv=refresh content=\"0;url=https://evil.example/\">"
	if got := safeNext(hostile); !strings.Contains(got, `"`) {
		t.Fatalf("safeNext stripped the quote, so this test no longer exercises escaping: %q", got)
	}
	var rendered strings.Builder
	if err := loginPageTemplate.Execute(&rendered, map[string]string{
		"Next":    safeNext(hostile),
		"Message": "",
		"CSRF":    "token",
	}); err != nil {
		t.Fatalf("execute: %v", err)
	}
	page := rendered.String()
	if strings.Contains(page, "<meta http-equiv=refresh") {
		t.Fatalf("the injected meta tag reached the page:\n%s", page)
	}
	if !strings.Contains(page, "&#34;") && !strings.Contains(page, "&quot;") {
		t.Fatalf("the quote was not escaped:\n%s", page)
	}
}

// A message from a failed sign-in is rendered into the same page; it must not be able to inject markup either.
func TestLoginPageEscapesTheMessage(t *testing.T) {
	t.Parallel()
	var rendered strings.Builder
	if err := loginPageTemplate.Execute(&rendered, map[string]string{
		"Next":    "/",
		"Message": `<script>alert(1)</script>`,
		"CSRF":    "token",
	}); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if strings.Contains(rendered.String(), "<script>alert(1)</script>") {
		t.Fatalf("the message was inserted as markup:\n%s", rendered.String())
	}
}

// /next/… is an auth-exempt prefix kept alive for old bookmarks. Trimming "/next" off "/next//host/path"
// left a protocol-relative target, and http.Redirect sends a Location of exactly what it is given — so a
// crafted link on any host bounced the browser to an attacker's origin without a sign-in.
func TestNextPrefixCannotBecomeAProtocolRelativeRedirect(t *testing.T) {
	t.Parallel()
	handler, err := NewMulti(MultiConfig{AllowOpen: true}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/next//evil.example/x", "/next///evil.example", `/next/\evil.example`} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		location := recorder.Header().Get("Location")
		if location == "" {
			t.Fatalf("%s: no Location (status %d)", path, recorder.Code)
		}
		parsed, err := url.Parse(location)
		if err != nil {
			t.Fatalf("%s: Location %q does not parse: %v", path, location, err)
		}
		// Same origin or it is a bug: a protocol-relative target ("//host") and an absolute one both
		// carry a host, and http.Redirect would hand either to the browser unchanged.
		if parsed.Host != "" || parsed.Scheme != "" {
			t.Fatalf("%s redirected off-origin to %q", path, location)
		}
		if !strings.HasPrefix(location, "/") || strings.HasPrefix(location, "//") {
			t.Fatalf("%s redirected to %q, which is not a plain path", path, location)
		}
	}
}
