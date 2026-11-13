package webpub

import (
	"bytes"
	"testing"
)

// A chapter whose file name contains "#" must be percent-encoded in the OPF,
// because a literal "#" there starts a fragment. Unescaping before splitting the
// fragment turned "chapter#1.xhtml" into "chapter" and lost the chapter.
func TestBuildKeepsAnEncodedHashInAChapterName(t *testing.T) {
	data := buildEPUB(t, map[string]string{
		"META-INF/container.xml": container,
		"OEBPS/content.opf": `<package xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:title>Hashed</dc:title><dc:identifier>urn:x</dc:identifier></metadata>
<manifest><item id="c1" href="text/chapter%231.xhtml" media-type="application/xhtml+xml"/>
<item id="c2" href="text/after.xhtml" media-type="application/xhtml+xml"/></manifest>
<spine><itemref idref="c1"/><itemref idref="c2"/></spine></package>`,
		"OEBPS/text/chapter#1.xhtml": "<html><body><p>one</p></body></html>",
		"OEBPS/text/after.xhtml":     "<html><body><p>two</p></body></html>",
	})
	manifest, err := Build(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.ReadingOrder) != 2 {
		t.Fatalf("reading order: %+v", manifest.ReadingOrder)
	}
	if got := manifest.ReadingOrder[0].Href; got != "OEBPS/text/chapter#1.xhtml" {
		t.Fatalf("href = %q, want %q: an encoded # belongs to the file name", got, "OEBPS/text/chapter#1.xhtml")
	}
	if size := manifest.sizes["OEBPS/text/chapter#1.xhtml"]; size == 0 {
		t.Fatalf("chapter was not matched to its archive entry; sizes = %v", manifest.sizes)
	}
}
