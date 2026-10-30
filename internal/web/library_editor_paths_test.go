package web

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestTheEditorSaysWhereTheLibraryLivesAndCanSortByPath(t *testing.T) {
	server := editorTestServer(t)
	server.libraries[0].SourcePath = "/media/calibre/books"
	response := editorCall(server, http.MethodGet, "/api/metadata/editor/books?library=books&sort=path&dir=desc", "")
	var body struct {
		LibraryFolder string      `json:"library_folder"`
		Items         []editorRow `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != http.StatusOK {
		t.Fatalf("%d %v", response.Code, err)
	}
	if body.LibraryFolder != "/media/calibre/books" {
		t.Fatalf("library folder = %q", body.LibraryFolder)
	}
	paths := make([]string, len(body.Items))
	for i, item := range body.Items {
		paths[i] = item.Path
	}
	for i := 1; i < len(paths); i++ {
		if paths[i-1] < paths[i] {
			t.Fatalf("descending by path, got %v", paths)
		}
	}
}
