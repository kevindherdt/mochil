package artwork

import (
	"archive/zip"
	"bytes"
	"testing"
)

func archiveWith(t *testing.T, names ...string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range names {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		entry.Write([]byte(name))
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// Every "cover" entry was prepended, so the last one in the archive won: back-cover.jpg listed after
// cover.jpg became the book's cover.
func TestAnEarlierCoverIsNotReplacedByALaterBackCover(t *testing.T) {
	data := archiveWith(t, "OEBPS/images/cover.jpg", "OEBPS/images/back-cover.jpg", "OEBPS/images/p1.jpg")
	image, _, ok := FromArchive(data)
	if !ok || string(image) != "OEBPS/images/cover.jpg" {
		t.Fatalf("cover = %q (ok=%v), want cover.jpg", image, ok)
	}
}

func TestACoverNamedFileBeatsAPlainImageListedFirst(t *testing.T) {
	data := archiveWith(t, "p1.jpg", "p2.jpg", "my-cover-art.png")
	image, _, _ := FromArchive(data)
	if string(image) != "my-cover-art.png" {
		t.Fatalf("cover = %q", image)
	}
}

func TestAPlainImageBeatsABackCover(t *testing.T) {
	data := archiveWith(t, "back-cover.jpg", "p1.jpg")
	image, _, _ := FromArchive(data)
	if string(image) != "p1.jpg" {
		t.Fatalf("cover = %q", image)
	}
}
