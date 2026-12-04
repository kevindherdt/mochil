package ingest

import (
	"fmt"
	"strings"
	"testing"

	"mochil/internal/opf"
)

// EPUB 3 states the role in a refinement of the creator element rather than on it. Reading only the attribute made
// every EPUB 3 translator look like an unnamed author, so the embed guard let it through and the rewrite deleted the
// credit for good.
func TestCreatorRolesReadTheEPUB3RefinementForm(t *testing.T) {
	document := `<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:creator id="author">Jane Author</dc:creator>
<dc:creator id="translator">Jane Translator</dc:creator>
<meta refines="#translator" property="role" scheme="marc:relators">trl</meta>
<meta refines="#translator" property="alternate-script">manual</meta>
</metadata>`
	roles := embeddedCreatorRoles(document)
	if len(roles) != 2 || roles[0] != "" || roles[1] != "trl" {
		t.Fatalf("roles = %q, want an author and a translator", roles)
	}
	// A property list may name several, and the attribute value may be single-quoted.
	single := `<metadata><dc:creator opf:role='ill' id='x'>Jane Artist</dc:creator></metadata>`
	if roles := embeddedCreatorRoles(single); len(roles) != 1 || roles[0] != "ill" {
		t.Fatalf("a single-quoted role = %q, want ill", roles)
	}
	multiple := `<metadata><dc:creator id="a">A</dc:creator><meta property="role display-seq" refines="#a">aut</meta></metadata>`
	if roles := embeddedCreatorRoles(multiple); len(roles) != 1 || roles[0] != "aut" {
		t.Fatalf("a multi-valued property = %q, want aut", roles)
	}
}

// One entry per creator, including the ones with no role: the embed rewrite keeps only the authors Mochil knows, so a
// roleless extra creator is lost exactly like a translator unless the count is checked.
func TestCreatorRolesCountRolelessCreators(t *testing.T) {
	document := `<metadata><dc:creator>Jane One</dc:creator><dc:creator>Jane Two</dc:creator></metadata>`
	if roles := embeddedCreatorRoles(document); len(roles) != 2 || roles[0] != "" || roles[1] != "" {
		t.Fatalf("roles = %q, want two roleless creators", roles)
	}
}

// The guard itself: a package crediting a translator must be refused with the sidecar as the way out, on both
// spellings, and a package crediting more contributors than Mochil knows must be refused too.
func TestEmbedRefusesToDropContributors(t *testing.T) {
	base := `<package xmlns:opf="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/">%s</metadata></package>`
	metadata := func(creators string) string { return fmt.Sprintf(base, "<dc:title>Book</dc:title>"+creators) }
	cases := map[string]string{
		"EPUB 2 role attribute": `<dc:creator opf:role="trl">Jane Translator</dc:creator>`,
		"EPUB 3 refinement":     `<dc:creator id="t">Jane Translator</dc:creator><meta refines="#t" property="role" scheme="marc:relators">trl</meta>`,
		"extra roleless":        `<dc:creator>Jane One</dc:creator><dc:creator>Jane Two</dc:creator>`,
	}
	for name, creators := range cases {
		if _, err := embedInPackage(metadata(creators), opf.Metadata{Title: "Book", Authors: []string{"Jane One"}}); err == nil || !strings.Contains(err.Error(), "sidecar") {
			t.Fatalf("%s: embedding was not refused with the sidecar as the answer: %v", name, err)
		}
	}
	// The ordinary case still embeds: one roleless creator, one known author.
	if _, err := embedInPackage(metadata(`<dc:creator>Jane One</dc:creator>`), opf.Metadata{Title: "Book", Authors: []string{"Jane One"}}); err != nil {
		t.Fatalf("a plain single-author package was refused: %v", err)
	}
}
