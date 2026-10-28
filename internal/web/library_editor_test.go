package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"opdshelf/internal/catalog"
)

func editorTestServer(t *testing.T) *multiServer {
	t.Helper()
	server, _ := browseTestServer(t)
	overrides, err := catalog.OpenOverrideStore(filepath.Join(t.TempDir(), "overrides.json"))
	if err != nil {
		t.Fatal(err)
	}
	server.metadataOverrides = overrides
	backend := staticBackend{books: []catalog.Book{
		{ID: "a1", Path: "Dune/Dune 1.epub", Title: "Dune", Authors: []string{"Frank Herbert"}, Series: "Dune", SeriesIndex: ptr(1)},
		{ID: "a2", Path: "Dune/Dune 2.epub", Title: "Dune Messiah", Authors: []string{"Frank Herbert"}, Series: "Dune", SeriesIndex: ptr(1)},
		{ID: "n1", Path: "n.epub", Title: "Neuromancer", Authors: []string{"Unknown"}},
		{ID: "s1", Path: "s.epub", Title: "Roxy (Side Story)", Authors: []string{"A"}, Series: "Mushoku", SeriesIndex: ptr(5)},
		{ID: "u1", Path: "u.epub", Title: "Unnumbered", Authors: []string{"B"}, Series: "Other"},
	}}
	server.libraries = []Library{{ID: "books", Name: "Books", Kind: "books", Store: overrides.Wrap("books", backend)}}
	return server
}

func editorCall(server *multiServer, method, path, body string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	server.apiEditor(response, httptest.NewRequest(method, path, strings.NewReader(body)))
	return response
}

type editorList struct {
	Total  int            `json:"total"`
	Counts map[string]int `json:"counts"`
	Items  []editorRow    `json:"items"`
}

func listEditor(t *testing.T, server *multiServer, query string) editorList {
	t.Helper()
	response := editorCall(server, http.MethodGet, "/api/metadata/editor/books?library=books"+query, "")
	var out editorList
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &out) != nil {
		t.Fatalf("list = %d %s", response.Code, response.Body.String())
	}
	return out
}

func TestEditorListsBooksWithWhatNeedsAttention(t *testing.T) {
	server := editorTestServer(t)
	all := listEditor(t, server, "")
	if all.Total != 5 || all.Items[0].Series != "Dune" || all.Items[len(all.Items)-1].Series != "" {
		t.Fatalf("order or size wrong: %+v", all.Items)
	}
	if all.Counts["duplicate"] != 2 || all.Counts["no_author"] != 1 || all.Counts["no_number"] != 1 || all.Counts["side_story"] != 1 {
		t.Fatalf("counts = %v", all.Counts)
	}
	if got := listEditor(t, server, "&filter=duplicate"); got.Total != 2 {
		t.Fatalf("duplicates = %d", got.Total)
	}
	if got := listEditor(t, server, "&filter=issues"); got.Total != 4 {
		t.Fatalf("issues = %d, a side story alone is not a problem but the others are", got.Total)
	}
	if got := listEditor(t, server, "&q=herbert+messiah"); got.Total != 1 || got.Items[0].ID != "a2" {
		t.Fatalf("search = %+v", got.Items)
	}
	if got := listEditor(t, server, "&limit=3&offset=3"); len(got.Items) != 2 || got.Total != 5 {
		t.Fatalf("paging = %+v", got)
	}
}

func TestEditorPreviewChangesNothingAndApplyAndResetWork(t *testing.T) {
	server := editorTestServer(t)
	body := `{"library":"books","changes":{"a2":{"series_index":"2"},"n1":{"authors":"William Gibson","series":"Sprawl"}},"preview":true}`
	response := editorCall(server, http.MethodPost, "/api/metadata/editor/edit", body)
	var preview struct{ Changes []editorChange }
	if err := json.Unmarshal(response.Body.Bytes(), &preview); err != nil || len(preview.Changes) != 3 {
		t.Fatalf("preview = %d %s", response.Code, response.Body.String())
	}
	if listEditor(t, server, "&filter=edited").Total != 0 {
		t.Fatal("previewing saved something")
	}
	response = editorCall(server, http.MethodPost, "/api/metadata/editor/edit", strings.Replace(body, `"preview":true`, `"preview":false`, 1))
	if response.Code != http.StatusOK {
		t.Fatalf("apply = %d %s", response.Code, response.Body.String())
	}
	after := listEditor(t, server, "")
	byID := map[string]editorRow{}
	for _, row := range after.Items {
		byID[row.ID] = row
	}
	if *byID["a2"].SeriesIndex != 2 || byID["n1"].Authors[0] != "William Gibson" || byID["n1"].Series != "Sprawl" || !byID["n1"].Edited {
		t.Fatalf("edits not visible: %+v", byID)
	}
	if after.Counts["duplicate"] != 0 || after.Counts["no_author"] != 0 {
		t.Fatalf("fixed problems still counted: %v", after.Counts)
	}
	// an empty value takes just that field back to the files
	editorCall(server, http.MethodPost, "/api/metadata/editor/edit", `{"library":"books","changes":{"n1":{"series":""}}}`)
	if row := listEditor(t, server, "&q=neuromancer").Items[0]; row.Series != "" || row.Authors[0] != "William Gibson" {
		t.Fatalf("partial reset wrong: %+v", row)
	}
	editorCall(server, http.MethodPost, "/api/metadata/editor/edit", `{"library":"books","reset":["a2","n1"]}`)
	if listEditor(t, server, "&filter=edited").Total != 0 {
		t.Fatal("reset left edits")
	}
}

func TestEditorUndoTakesBackOnlyTheNewestBatch(t *testing.T) {
	server := editorTestServer(t)
	call := func(body string) string {
		response := editorCall(server, http.MethodPost, "/api/metadata/editor/edit", body)
		var out struct{ Undo string }
		if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil || out.Undo == "" {
			t.Fatalf("%d %s", response.Code, response.Body.String())
		}
		return out.Undo
	}
	first := call(`{"library":"books","changes":{"a1":{"title":"First edit"}}}`)
	second := call(`{"library":"books","changes":{"a2":{"title":"Second edit"}}}`)
	if response := editorCall(server, http.MethodPost, "/api/metadata/editor/undo", `{"token":"`+first+`"}`); response.Code != http.StatusGone {
		t.Fatalf("an older batch was undone: %d", response.Code)
	}
	if response := editorCall(server, http.MethodPost, "/api/metadata/editor/undo", `{"token":"`+second+`"}`); response.Code != http.StatusOK {
		t.Fatalf("undo = %d", response.Code)
	}
	if listEditor(t, server, "&q=first+edit").Total != 1 || listEditor(t, server, "&q=second+edit").Total != 0 {
		t.Fatal("undo took back the wrong batch")
	}
	if response := editorCall(server, http.MethodPost, "/api/metadata/editor/undo", `{"token":"`+first+`"}`); response.Code != http.StatusOK {
		t.Fatalf("the earlier batch is the newest now: %d", response.Code)
	}
}

func TestEditorRejectsBadEdits(t *testing.T) {
	server := editorTestServer(t)
	for name, body := range map[string]string{
		"unknown field":   `{"library":"books","changes":{"a1":{"colour":"red"}}}`,
		"unknown book":    `{"library":"books","changes":{"zzz":{"title":"x"}}}`,
		"bad number":      `{"library":"books","changes":{"a1":{"series_index":"two"}}}`,
		"zero number":     `{"library":"books","changes":{"a1":{"series_index":"0"}}}`,
		"empty title":     `{"library":"books","changes":{"a1":{"title":" "}}}`,
		"nothing":         `{"library":"books"}`,
		"unknown library": `{"library":"nope","changes":{"a1":{"title":"x"}}}`,
		"extra field":     `{"library":"books","changes":{"a1":{"title":"x"}},"surprise":1}`,
	} {
		if response := editorCall(server, http.MethodPost, "/api/metadata/editor/edit", body); response.Code < 400 {
			t.Errorf("%s was accepted: %d", name, response.Code)
		}
	}
	if listEditor(t, server, "&filter=edited").Total != 0 {
		t.Fatal("a rejected request saved something")
	}
}

func TestEditorIsOffUntilTheModuleIsOn(t *testing.T) {
	server := editorTestServer(t)
	server.cfg.Modules = map[string]bool{"editor": false}
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/metadata/editor/books?library=books", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("module off = %d", response.Code)
	}
}

func TestEditorSortsByAnyColumnBothWays(t *testing.T) {
	server := editorTestServer(t)
	order := func(query string) string {
		var ids []string
		for _, row := range listEditor(t, server, query).Items {
			ids = append(ids, row.ID)
		}
		return strings.Join(ids, ",")
	}
	// books: a1 Dune/1, a2 Dune Messiah/Dune/1, n1 Neuromancer (no author, no series), s1 Roxy/Mushoku/5, u1 Unnumbered/Other
	if got := order(""); got != "a1,a2,s1,u1,n1" {
		t.Fatalf("default (series) order = %s", got)
	}
	if got := order("&sort=title"); got != "a1,a2,n1,s1,u1" {
		t.Fatalf("by title = %s", got)
	}
	if got := order("&sort=title&dir=desc"); got != "u1,s1,n1,a2,a1" {
		t.Fatalf("by title descending = %s", got)
	}
	if got := order("&sort=author"); got != "s1,u1,a1,a2,n1" {
		t.Fatalf("by author = %s (books without an author go last)", got)
	}
	if got := order("&sort=number"); got != "a1,a2,s1,u1,n1" {
		t.Fatalf("by number = %s (books without a number go last)", got)
	}
	if got := order("&sort=nonsense"); got != "a1,a2,s1,u1,n1" {
		t.Fatalf("an unknown column should keep the default order, got %s", got)
	}
}

func TestEditorEditsTheCalibreStyleFields(t *testing.T) {
	server := editorTestServer(t)
	body := `{"library":"books","changes":{"a1":{"tags":"Sci-Fi, Classic","publisher":"Ace","rating":"4.5","identifiers":"isbn:9780441172719","language":"en","description":"Spice.","title_sort":"Dune","author_sort":"Herbert, Frank","published":"1965"}}}`
	if response := editorCall(server, http.MethodPost, "/api/metadata/editor/edit", body); response.Code != http.StatusOK {
		t.Fatalf("%d %s", response.Code, response.Body.String())
	}
	var dune editorRow
	for _, row := range listEditor(t, server, "&q=dune").Items {
		if row.ID == "a1" {
			dune = row
		}
	}
	if len(dune.Tags) != 2 || dune.Publisher != "Ace" || dune.Rating != 4.5 || dune.Identifiers != "isbn:9780441172719" || dune.Language != "en" || dune.Description != "Spice." || dune.TitleSort != "Dune" || dune.AuthorSort != "Herbert, Frank" || dune.Published != "1965" {
		t.Fatalf("%+v", dune)
	}
	for name, change := range map[string]string{"stars": `{"rating":"7"}`, "id without scheme": `{"identifiers":"9780441172719"}`, "id with markup": `{"identifiers":"a<b:1"}`} {
		response := editorCall(server, http.MethodPost, "/api/metadata/editor/edit", `{"library":"books","changes":{"a2":`+change+`}}`)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s = %d", name, response.Code)
		}
	}
	editorCall(server, http.MethodPost, "/api/metadata/editor/edit", `{"library":"books","changes":{"a1":{"rating":"","tags":""}}}`)
	if row := listEditor(t, server, "&q=dune").Items[0]; row.Rating != 0 || len(row.Tags) != 0 || row.Publisher != "Ace" {
		t.Fatalf("empty values should reset only those fields: %+v", row)
	}
	if got := listEditor(t, server, "&sort=publisher&dir=desc").Items[0].ID; got != "a1" {
		t.Fatalf("sorting by publisher, got %s first", got)
	}
}
