package ingest

import (
	"regexp"
	"strings"
)

// creatorRolePattern finds the role attribute of a dc:creator element, in either spelling EPUB allows
// (`opf:role` with the opf namespace declared, or a bare `role`).
var creatorRolePattern = regexp.MustCompile(`<dc:creator\b[^>]*?\b(?:opf:)?role\s*=\s*"([^"]*)"`)

// embeddedCreatorRoles lists the roles carried by the package's dc:creator elements, in document order.
// A creator with no role is an author by convention (EPUB 2), which is why the caller treats "" as fine.
func embeddedCreatorRoles(document string) []string {
	matches := creatorRolePattern.FindAllStringSubmatch(document, -1)
	roles := make([]string, 0, len(matches))
	for _, match := range matches {
		roles = append(roles, strings.TrimSpace(match[1]))
	}
	return roles
}
