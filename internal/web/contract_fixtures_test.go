package web

// Writes real server response fixtures to contracts/api/<endpoint>.json (plan docs/rewrite-plan.md §5.4): the
// server-side half of the contract between Go and the future TypeScript UI. These are not hand-authored shapes that
// could drift from what the server actually returns — they are the real JSON a real handler produces for seeded,
// deterministic data, so a server change that breaks the UI's assumptions fails here before anyone wires up zod in
// Phase 1.
//
// Run with WRITE_CONTRACT_FIXTURES=1 to (re)write the files after a deliberate API change. Without it, the test
// fails if the handler's current output no longer matches the committed fixture — the same "regenerate and diff"
// shape as `npm run tokens:check` (scripts/gen-tokens.mjs), so a fixture can only drift on purpose.
//
// Scope for this slice: the endpoints with a one-line construction (NewMulti + staticBackend, as seen throughout
// this package's own tests) AND a response that is actually deterministic. /api/version was tried and dropped —
// its `started`/`uptime`/`pid` fields change on every process, so a "fixture" for it drifts on every run and proves
// nothing; that endpoint already has its own behavioural tests in about_http_test.go. Endpoints needing a live
// library scan, a device token, or real media files (/api/audio, /api/video-details, modules, /api/accounts,
// /api/collections) are left for a follow-up slice rather than stubbed with fixtures that would not represent what
// those handlers really do — see docs/rewrite-progress.md Phase 0.3.

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"mochil/internal/catalog"
)

// contractFixture names the endpoint, the request that produces it, and the server that must answer it.
type contractFixture struct {
	name    string // contracts/api/<name>.json
	method  string
	path    string
	cookies bool // whether to attach the login cookie before the request
}

func writeOrCheckContractFixture(t *testing.T, handler http.Handler, loginCookie *http.Cookie, fixture contractFixture) {
	t.Helper()

	request := httptest.NewRequest(fixture.method, fixture.path, nil)
	if fixture.cookies && loginCookie != nil {
		request.AddCookie(loginCookie)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("%s %s = %d, want 200: %s", fixture.method, fixture.path, recorder.Code, recorder.Body.String())
	}

	// Re-indent so the fixture is readable in a diff, rather than committing whatever single-line form the
	// handler's json.Encoder happened to produce.
	var decoded any
	if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("%s is not valid JSON: %v (%s)", fixture.path, err, recorder.Body.String())
	}
	pretty, err := json.MarshalIndent(decoded, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	pretty = append(pretty, '\n')

	fixturePath := filepath.Join("..", "..", "contracts", "api", fixture.name+".json")
	current, readErr := os.ReadFile(fixturePath)

	if os.Getenv("WRITE_CONTRACT_FIXTURES") == "1" {
		if err := os.MkdirAll(filepath.Dir(fixturePath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fixturePath, pretty, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}

	if readErr != nil {
		t.Fatalf("no committed fixture at %s — run WRITE_CONTRACT_FIXTURES=1 go test ./internal/web -run TestContractFixtures", fixturePath)
	}
	if string(current) != string(pretty) {
		t.Fatalf("%s has changed since it was recorded — run WRITE_CONTRACT_FIXTURES=1 go test ./internal/web -run TestContractFixtures to re-record it (only do this for a deliberate API change)", fixturePath)
	}
}

func TestContractFixtures(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Deterministic, fixed data: a contract fixture that regenerates with different content every run (timestamps,
	// random ids) is worse than none, because the diff never settles.
	books := staticBackend{books: []catalog.Book{
		{ID: "owner-book", Path: "Owner.epub", Title: "The Bellwether Line", Authors: []string{"Nora Ashcombe"}, Series: "Bellwether", Format: "epub"},
		{ID: "reader-book", Path: "Reader.epub", Title: "A Quiet Harbour", Authors: []string{"Nora Ashcombe"}, Format: "epub"},
	}}

	handler, err := NewMulti(MultiConfig{AllowOpen: true}, []Library{
		{ID: "books", Name: "Books", Kind: "books", Store: books},
	}, logger)
	if err != nil {
		t.Fatal(err)
	}
	if closer, ok := handler.(interface{ Close() }); ok {
		defer closer.Close()
	}

	for _, fixture := range []contractFixture{
		{name: "books", method: http.MethodGet, path: "/api/books"},
		{name: "libraries", method: http.MethodGet, path: "/api/libraries"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			writeOrCheckContractFixture(t, handler, nil, fixture)
		})
	}
}
