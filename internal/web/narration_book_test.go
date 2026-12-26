package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"mochil/internal/catalog"
	"mochil/internal/narration"
)

func narrationBookServer(t *testing.T, modules map[string]bool) (*multiServer, catalog.Book) {
	t.Helper()
	return narrationBookServerWith(t, modules,
		[]string{
			`<h1>Chapter One</h1><p>The lantern swung over the harbour. The old captain counted every rope twice. Nobody spoke.</p><p>Copyright © Someone 2014</p>`,
			`<p>A second chapter with its own words to read aloud.</p>`,
		}, fakeNarrationRuntime(t))
}

func narrationBookServerWith(t *testing.T, modules map[string]bool, chapters []string, python string) (*multiServer, catalog.Book) {
	t.Helper()
	root := t.TempDir()
	writeTestEPUB(t, filepath.Join(root, "One.epub"), chapters...)
	return narrationBookServerOn(t, modules, root, python)
}

func narrationBookServerOn(t *testing.T, modules map[string]bool, root, python string) (*multiServer, catalog.Book) {
	t.Helper()
	store := catalog.NewFilesystemStore(root, filepath.Join(t.TempDir(), "cache.json"), catalog.FilesystemOptions{})
	if _, err := store.Scan(); err != nil {
		t.Fatal(err)
	}
	handler, err := NewMulti(MultiConfig{AllowOpen: true,
		Modules: modules, Narration: narration.Config{Python: python},
		NarrationVoices: filepath.Join(t.TempDir(), "voices"), ReadingState: filepath.Join(t.TempDir(), "reading.json"),
	}, []Library{{ID: "books", Name: "Books", Kind: "books", Store: store}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	m := handler.(*managedHandler).Handler.(*multiServer)
	t.Cleanup(func() {
		if m.narration != nil {
			m.narration.Close()
		}
	})
	return m, store.Books()[0]
}

func get(m *multiServer, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestABookIsReadAloudChapterBySentenceWithAheadWorkDone(t *testing.T) {
	t.Parallel()
	m, book := narrationBookServer(t, map[string]bool{"narration": true})
	base := "/api/narration/book/books/" + book.ID

	chapters := get(m, base)
	var list struct {
		Title    string `json:"title"`
		Chapters []struct {
			Index int    `json:"index"`
			Href  string `json:"href"`
		} `json:"chapters"`
	}
	if chapters.Code != http.StatusOK || json.Unmarshal(chapters.Body.Bytes(), &list) != nil || len(list.Chapters) != 2 || list.Chapters[1].Href != "c1.xhtml" {
		t.Fatalf("chapters: %d %s", chapters.Code, chapters.Body.String())
	}

	text := get(m, base+"/chapters/0")
	var chapter struct {
		Sentences []struct {
			Text        string  `json:"text"`
			Progression float64 `json:"progression"`
		} `json:"sentences"`
	}
	if text.Code != http.StatusOK || json.Unmarshal(text.Body.Bytes(), &chapter) != nil {
		t.Fatalf("chapter: %d %s", text.Code, text.Body.String())
	}
	var got []string
	for _, s := range chapter.Sentences {
		got = append(got, s.Text)
	}
	// the copyright line is left out
	if strings.Join(got, "|") != "Chapter One|The lantern swung over the harbour.|The old captain counted every rope twice.|Nobody spoke." {
		t.Fatalf("sentences: %q", got)
	}

	audio := get(m, base+"/chapters/0/audio/0?voice=cosette")
	if audio.Code != http.StatusOK || audio.Header().Get("Content-Type") != "audio/wav" || !strings.HasPrefix(audio.Body.String(), "RIFF") {
		t.Fatalf("audio: %d %q", audio.Code, audio.Header().Get("Content-Type"))
	}
	// The sentence after it is made without being asked for.
	revision := strconv.FormatInt(book.Size, 10) + "\x00" + strconv.FormatInt(book.Modified.UnixNano(), 10)
	key := func(i string) string {
		return base2(book.ID) + "\x00" + revision + "\x00" + "0" + "\x00" + i + "\x00" + "cosette"
	}
	waitForCondition(t, "next narration sentence to be prepared", func() bool {
		return m.narrationClipStore().has(key("1"))
	})
	if !m.narrationClipStore().has(key("1")) {
		t.Fatal("the next sentence should have been prepared while the first one played")
	}
}

// Two servers can serve a book with the same id at once, as tests do in one process.
// A request on one must not stop the look-ahead of the other.
func TestOneServersRequestDoesNotStopAnotherServersBookLookahead(t *testing.T) {
	t.Parallel()
	chapters := []string{
		`<h1>Chapter One</h1><p>The lantern swung over the harbour. The old captain counted every rope twice. Nobody spoke.</p>`,
		`<p>A second chapter with its own words to read aloud.</p>`,
	}
	python, started, release := blockedNarrationRuntime(t)
	first, firstBook := narrationBookServerWith(t, map[string]bool{"narration": true}, chapters, python)
	// Different content means a different size, so the two servers' clip keys never meet
	// even though both books have the same file name and therefore the same id.
	second, secondBook := narrationBookServerWith(t, map[string]bool{"narration": true},
		[]string{`<p>A different book with its own sentence to read aloud.</p>`}, fakeNarrationRuntime(t))
	if firstBook.ID != secondBook.ID {
		t.Fatalf("fixture book ids differ: %q and %q", firstBook.ID, secondBook.ID)
	}

	base := "/api/narration/book/books/" + firstBook.ID
	if audio := get(first, base+"/chapters/0/audio/0?voice=cosette"); audio.Code != http.StatusOK {
		t.Fatalf("first sentence audio: %d %s", audio.Code, audio.Body.String())
	}
	waitForCondition(t, "the first server's look-ahead to begin the next sentence", func() bool {
		_, err := os.Stat(started)
		return err == nil
	})

	// The other server serves a different book that happens to have the same id. Asking
	// it for a sentence while the first server is still looking ahead must leave the
	// first server alone.
	other := "/api/narration/book/books/" + secondBook.ID
	if audio := get(second, other+"/chapters/0/audio/0?voice=cosette"); audio.Code != http.StatusOK {
		t.Fatalf("audio on the second server: %d %s", audio.Code, audio.Body.String())
	}
	if err := os.WriteFile(release, []byte("go"), 0o600); err != nil {
		t.Fatal(err)
	}

	revision := strconv.FormatInt(firstBook.Size, 10) + "\x00" + strconv.FormatInt(firstBook.Modified.UnixNano(), 10)
	key := func(i string) string {
		return base2(firstBook.ID) + "\x00" + revision + "\x00" + "0" + "\x00" + i + "\x00" + "cosette"
	}
	waitForCondition(t, "the sentence after the blocked one to be prepared on the first server", func() bool {
		return first.narrationClipStore().has(key("2"))
	})
}

// Two servers can serve the same book (same id, size and modification time). The audio one
// server has prepared must not answer another server's request: the second server's own
// voice has to speak the sentence it was asked for.
func TestTwoServersDoNotSharePreparedNarrationClips(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTestEPUB(t, filepath.Join(root, "One.epub"), `<p>The lantern swung over the harbour. Nobody spoke.</p>`)
	firstPython, firstSpoken := recordingNarrationRuntime(t)
	secondPython, secondSpoken := recordingNarrationRuntime(t)
	first, firstBook := narrationBookServerOn(t, map[string]bool{"narration": true}, root, firstPython)
	second, secondBook := narrationBookServerOn(t, map[string]bool{"narration": true}, root, secondPython)
	if firstBook.ID != secondBook.ID || firstBook.Size != secondBook.Size || !firstBook.Modified.Equal(secondBook.Modified) {
		t.Fatalf("fixtures differ: %+v vs %+v", firstBook, secondBook)
	}

	base := "/api/narration/book/books/" + firstBook.ID
	// The last sentence has nothing to look ahead to, so when the first answer arrives
	// its clip is finished and shared state would answer the second server from it.
	for name, server := range map[string]*multiServer{"first": first, "second": second} {
		if audio := get(server, base+"/chapters/0/audio/1?voice=cosette"); audio.Code != http.StatusOK || !strings.HasPrefix(audio.Body.String(), "RIFF") {
			t.Fatalf("%s server audio: %d %s", name, audio.Code, audio.Body.String())
		}
	}
	for name, spoken := range map[string]string{"first": firstSpoken, "second": secondSpoken} {
		raw, err := os.ReadFile(spoken)
		if err != nil || !strings.Contains(string(raw), "Nobody spoke.") {
			t.Fatalf("%s server's voice did not speak the sentence itself: %q %v", name, raw, err)
		}
	}
}

func base2(bookID string) string { return "books/" + bookID }

func TestNarrationBookRejectsWhatIsNotThere(t *testing.T) {
	t.Parallel()
	m, book := narrationBookServer(t, map[string]bool{"narration": true})
	base := "/api/narration/book/books/" + book.ID
	for path, want := range map[string]int{
		"/api/narration/book/books/nope":                    http.StatusNotFound,
		"/api/narration/book/nolibrary/" + book.ID:          http.StatusNotFound,
		base + "/chapters/9":                                http.StatusNotFound,
		base + "/chapters/x":                                http.StatusNotFound,
		base + "/chapters/0/audio/99?voice=cosette":         http.StatusNotFound,
		base + "/chapters/0/audio/0?voice=../../etc/passwd": http.StatusBadRequest,
		base + "/chapters/0/audio/-1?voice=cosette":         http.StatusNotFound,
	} {
		if got := get(m, path).Code; got != want {
			t.Errorf("%s: got %d, want %d", path, got, want)
		}
	}
	post := httptest.NewRecorder()
	m.ServeHTTP(post, httptest.NewRequest(http.MethodPost, base, nil))
	if post.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", post.Code)
	}
}

func TestNarrationBookIsGoneWhenTheModuleIsOff(t *testing.T) {
	t.Parallel()
	m, book := narrationBookServer(t, map[string]bool{"narration": false})
	if got := get(m, "/api/narration/book/books/"+book.ID).Code; got != http.StatusNotFound {
		t.Fatalf("module off: %d", got)
	}
}

func TestTheAndroidAppReadsABookAloudWithItsDeviceToken(t *testing.T) {
	t.Parallel()
	m, book := narrationBookServer(t, map[string]bool{"narration": true})
	devices, err := newAndroidDeviceStore(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	m.androidDevices = devices
	token, _, err := devices.issue(m.readingAccount(nil), "Fixture phone")
	if err != nil {
		t.Fatal(err)
	}
	ask := func(path, credential string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if credential != "" {
			r.Header.Set("Authorization", "Bearer "+credential)
		}
		w := httptest.NewRecorder()
		m.androidAPI(w, r)
		return w
	}
	base := "/api/android/v1/narration/book/books/" + book.ID
	if got := ask(base, "").Code; got != http.StatusUnauthorized {
		t.Fatalf("without a token: %d", got)
	}
	if got := ask(base, token); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"chapters"`) {
		t.Fatalf("chapters: %d %s", got.Code, got.Body.String())
	}
	if got := ask(base+"/chapters/0", token); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "lantern") {
		t.Fatalf("text: %d %s", got.Code, got.Body.String())
	}
	if got := ask(base+"/chapters/0/audio/1?voice=cosette", token); got.Code != http.StatusOK || !strings.HasPrefix(got.Body.String(), "RIFF") {
		t.Fatalf("audio: %d", got.Code)
	}
	if got := ask("/api/android/v1/narration/status", token); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"cosette"`) {
		t.Fatalf("status: %d %s", got.Code, got.Body.String())
	}
}
