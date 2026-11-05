package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opdshelf/internal/appconfig"
	"opdshelf/internal/document"
	"opdshelf/internal/vaultwriter"
)

func polishServer(t *testing.T, note string, reply string, features map[string]bool) (*multiServer, string, *string, string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "Linux", "keys.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(note), 0o644); err != nil {
		t.Fatal(err)
	}
	store := document.NewVaultStore("vault", root, "")
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	writer, err := vaultwriter.New(root)
	if err != nil {
		t.Fatal(err)
	}
	var sent string
	hermes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		payload, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": reply}}}})
		_, _ = w.Write(payload)
	}))
	t.Cleanup(hermes.Close)
	m := &multiServer{
		cfg:       MultiConfig{Hermes: appconfig.Hermes{URL: hermes.URL, Key: "k", Features: features}},
		libraries: []Library{{ID: "vault", Name: "Vault", Kind: "vault", Documents: store, VaultWriter: writer}},
	}
	return m, store.Items()[0].ID, &sent, path
}

func polishRequest(m *multiServer, page string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	m.apiHermes(w, httptest.NewRequest(http.MethodPost, "/api/hermes/polish", strings.NewReader(`{"library":"vault","page":"`+page+`"}`)))
	return w
}

func TestHermesPolishProposesWithoutSavingAndKeepsFrontMatter(t *testing.T) {
	note := "---\ntags: [linux]\n---\nkeys\nsee [[Server]]\nrestart: sudo systemctl restart x\n"
	reply := "# Keys\n\n- See [[Server]]\n- Restart: `sudo systemctl restart x`"
	m, page, sent, path := polishServer(t, note, reply, nil)
	w := polishRequest(m, page)
	if w.Code != http.StatusOK {
		t.Fatalf("polish = %d %s", w.Code, w.Body.String())
	}
	var got struct {
		Original, Proposal, Revision string
		Lost                         []string
		Same, Writable               bool
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Original != note || !strings.HasPrefix(got.Proposal, "---\ntags: [linux]\n---\n# Keys") || !strings.HasSuffix(got.Proposal, "`\n") {
		t.Fatalf("proposal = %q", got.Proposal)
	}
	if len(got.Lost) != 0 || got.Same || !got.Writable || got.Revision != vaultwriter.Revision([]byte(note)) {
		t.Fatalf("response = %+v", got)
	}
	if strings.Contains(*sent, "tags: [linux]") || !strings.Contains(*sent, "see [[Server]]") {
		t.Fatalf("front matter must stay out of the request: %s", *sent)
	}
	if onDisk, _ := os.ReadFile(path); string(onDisk) != note {
		t.Fatalf("the note must not be changed by a proposal: %q", onDisk)
	}
}

func TestHermesPolishReportsWhatTheProposalLost(t *testing.T) {
	note := "keys\nsee [[Server]]\ntoken eyJhbGciOiJIUzI1NiJ9.abcdefghijklmnopqrstuvwxyz0123\n"
	reply := "# Keys\n\nSee the server page.\nToken: eyJhbGciOiJ..."
	m, page, _, _ := polishServer(t, note, reply, nil)
	w := polishRequest(m, page)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "link: [[Serv") || !strings.Contains(w.Body.String(), "key or token:") {
		t.Fatalf("lost items expected: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "abcdefghijklmnopqrstuvwxyz0123\"") && strings.Contains(w.Body.String(), `"lost":["`+"key or token: eyJhbGciOiJIUzI1NiJ9.abcdefghijklmnopqrstuvwxyz0123") {
		t.Fatalf("a secret was echoed in the lost list: %s", w.Body.String())
	}
}

func TestHermesPolishRefusesAnAnswerThatIsNotTheNoteAndHonoursTheSwitch(t *testing.T) {
	note := strings.Repeat("a line of the note\n", 20)
	m, page, _, _ := polishServer(t, note, "Sorry, I can't help with that.", nil)
	if w := polishRequest(m, page); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a refusal must not be proposed: %d %s", w.Code, w.Body.String())
	}
	off, page, _, _ := polishServer(t, note, note, map[string]bool{"polish": false})
	if w := polishRequest(off, page); w.Code != http.StatusForbidden {
		t.Fatalf("switched off = %d", w.Code)
	}
}
