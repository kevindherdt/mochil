package web

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mochil/internal/catalog"
	"mochil/internal/ingest"
)

// metadataFileServer is the transfer fixture: a real folder with the books in it, plus the executor that writes into a
// library. Without managed ingest there is no executor, and the editor refuses rather than guessing at a path.
func metadataFileServer(t *testing.T) (*multiServer, string) {
	t.Helper()
	server, one, _ := transferServer(t)
	incoming := filepath.Join(t.TempDir(), "incoming")
	if err := os.MkdirAll(incoming, 0o700); err != nil {
		t.Fatal(err)
	}
	executor, err := ingest.NewExecutor(incoming, filepath.Join(t.TempDir(), "managed"), ingest.NewJournalStore(filepath.Join(t.TempDir(), "journal.json")), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	server.managedIngest = executor
	return server, one
}

func readSidecar(t *testing.T, root, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

// The whole point of this file: what Mochil was told about a book has to leave Mochil. Calibre reads metadata.opf when
// it adds a folder, so the corrections made in the editor — which live in Mochil's own override store until now — have
// to be written there, from the stored fields rather than from anything the EPUB was born with.
func TestWritingMetadataFilesPutsTheSavedFieldsBesideTheBook(t *testing.T) {
	server, one := metadataFileServer(t)
	if err := server.metadataOverrides.Apply("books", map[string]map[string]string{
		"a1": {"title": "Dune (fixed)", "identifiers": "isbn:9780441172719, hardcover:644"},
	}); err != nil {
		t.Fatal(err)
	}
	response := editorCall(server, "POST", "/api/metadata/editor/metadata-files", `{"library":"books","ids":["a1","n1"]}`)
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"written":2`) {
		t.Fatalf("%d %s", response.Code, response.Body.String())
	}
	// The name matters as much as the content: Calibre reads "metadata.opf" from a folder that holds one book, and pairs
	// "<book>.opf" with "<book>.epub" when it holds several. Writing the wrong one is a sidecar nobody reads.
	if !present(one, "metadata.opf") || !present(one, "Dune/Dune 1.opf") {
		t.Fatal("a lone book gets metadata.opf; a folder of several pairs its sidecars by name")
	}
	sidecar := readSidecar(t, one, "Dune/Dune 1.opf")
	if !strings.Contains(sidecar, "Dune (fixed)") || !strings.Contains(sidecar, "9780441172719") || !strings.Contains(sidecar, "hardcover") {
		t.Fatalf("the sidecar does not carry what was saved: %s", sidecar)
	}
	// The book file itself is untouched: writing a sidecar must never be a way to lose an EPUB.
	if body, err := os.ReadFile(filepath.Join(one, "Dune", "Dune 1.epub")); err != nil || string(body) != "d1" {
		t.Fatalf("the book was changed: %q %v", body, err)
	}

	// A sidecar that is already there is left alone, because Calibre may have written it and we cannot know whose it is.
	again := editorCall(server, "POST", "/api/metadata/editor/metadata-files", `{"library":"books","ids":["a1","n1"]}`)
	if !strings.Contains(again.Body.String(), `"exists":2`) || !strings.Contains(again.Body.String(), "left alone") {
		t.Fatalf("a second write must not overwrite: %s", again.Body.String())
	}

	if err := server.metadataOverrides.Apply("books", map[string]map[string]string{"a1": {"title": "Dune (fixed again)"}}); err != nil {
		t.Fatal(err)
	}
	over := editorCall(server, "POST", "/api/metadata/editor/metadata-files", `{"library":"books","ids":["a1"],"overwrite":true}`)
	if !strings.Contains(over.Body.String(), `"written":1`) || !strings.Contains(readSidecar(t, one, "Dune/Dune 1.opf"), "Dune (fixed again)") {
		t.Fatalf("overwrite = %s", over.Body.String())
	}
}

// Calibre owns its own metadata.opf inside its own book folders. Writing ours over it would be the second-writer
// problem in the one place it is least forgivable, so the editor refuses and says why.
func TestWritingMetadataFilesRefusesACalibreLibrary(t *testing.T) {
	server, one := metadataFileServer(t)
	server.libraries[0].SourceType = "calibre"
	response := editorCall(server, "POST", "/api/metadata/editor/metadata-files", `{"library":"books","ids":["a1"]}`)
	if response.Code != 409 || !strings.Contains(response.Body.String(), "Calibre") {
		t.Fatalf("%d %s", response.Code, response.Body.String())
	}
	if present(one, "Dune/metadata.opf") {
		t.Fatal("a Calibre library's folder was written to")
	}
}

func buildTestEPUB(t *testing.T, path string) {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	stored, _ := archive.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	stored.Write([]byte("application/epub+zip"))
	container, _ := archive.Create("META-INF/container.xml")
	container.Write([]byte(`<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="c.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`))
	pkg, _ := archive.Create("c.opf")
	pkg.Write([]byte(`<package xmlns="http://www.idpf.org/2007/opf" version="2.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Old</dc:title></metadata></package>`))
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// "Embed" is what makes the fix survive a drag of the EPUB alone, with no sidecar beside it. A book that cannot be
// embedded keeps its sidecar and is reported failed, because embedding was asked for and did not happen.
func TestWritingMetadataFilesCanEmbedIntoTheEPUBAndSaysWhenItCannot(t *testing.T) {
	server, one := metadataFileServer(t)
	buildTestEPUB(t, filepath.Join(one, "Dune", "Dune 1.epub"))
	if err := server.metadataOverrides.Apply("books", map[string]map[string]string{"a1": {"title": "Dune (embedded)"}}); err != nil {
		t.Fatal(err)
	}
	response := editorCall(server, "POST", "/api/metadata/editor/metadata-files", `{"library":"books","ids":["a1","a2"],"embed":true}`)
	if response.Code != 200 {
		t.Fatalf("%d %s", response.Code, response.Body.String())
	}
	if got, err := ingest.ReadEmbedded(filepath.Join(one, "Dune", "Dune 1.epub")); err != nil || got.Title != "Dune (embedded)" {
		t.Fatalf("the EPUB was not embedded: %+v %v", got, err)
	}
	body := response.Body.String()
	// a2 is not a real EPUB in this fixture, so it cannot be embedded: it must say so rather than claim success.
	if !strings.Contains(body, `"written":1`) || !strings.Contains(body, `"failed":1`) || !strings.Contains(body, "not a valid zip") {
		t.Fatalf("%s", body)
	}
	if !present(one, "Dune/Dune 1.epub") || !present(one, "Dune/Dune 2.epub") {
		t.Fatal("a book disappeared")
	}
}

func TestWritingMetadataFilesRejectsAnEmptyOrOversizedBatch(t *testing.T) {
	server, _ := metadataFileServer(t)
	if response := editorCall(server, "POST", "/api/metadata/editor/metadata-files", `{"library":"books","ids":[]}`); response.Code != 400 {
		t.Fatalf("empty = %d", response.Code)
	}
	many := make([]string, editorMaximumSidecars+1)
	for i := range many {
		many[i] = `"x"`
	}
	if response := editorCall(server, "POST", "/api/metadata/editor/metadata-files", `{"library":"books","ids":[`+strings.Join(many, ",")+`]}`); response.Code != 400 {
		t.Fatalf("oversized = %d", response.Code)
	}
	if _, ok := server.library("books"); !ok {
		t.Fatal("fixture")
	}
	var _ = catalog.Book{}
}
