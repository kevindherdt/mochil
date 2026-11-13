package web

import (
	"net/http"
	"testing"
)

func TestEditorRefusesMetadataCalibreOwns(t *testing.T) {
	server := editorTestServer(t)
	server.libraries[0].SourceType = "calibre"

	refused := editorCall(server, http.MethodPost, "/api/metadata/editor/edit",
		`{"library":"books","changes":{"a1":{"title":"A title Calibre would overwrite"}}}`)
	if refused.Code != http.StatusConflict {
		t.Fatalf("calibre title edit = %d, want %d: %s", refused.Code, http.StatusConflict, refused.Body.String())
	}

	allowed := editorCall(server, http.MethodPost, "/api/metadata/editor/edit",
		`{"library":"books","changes":{"a1":{"rating":"4"}}}`)
	if allowed.Code != http.StatusOK {
		t.Fatalf("calibre rating edit = %d, want 200: %s", allowed.Code, allowed.Body.String())
	}

	reset := editorCall(server, http.MethodPost, "/api/metadata/editor/edit",
		`{"library":"books","reset":["a1"]}`)
	if reset.Code != http.StatusConflict {
		t.Fatalf("calibre reset = %d, want %d: %s", reset.Code, http.StatusConflict, reset.Body.String())
	}
}

func TestEditorStillEditsMetadataInANonCalibreLibrary(t *testing.T) {
	server := editorTestServer(t)
	edit := editorCall(server, http.MethodPost, "/api/metadata/editor/edit",
		`{"library":"books","changes":{"a1":{"title":"A title BoboBooks owns"}}}`)
	if edit.Code != http.StatusOK {
		t.Fatalf("plain library edit = %d, want 200: %s", edit.Code, edit.Body.String())
	}
}
