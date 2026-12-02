package ingest

import (
	"regexp"
	"strings"
)

// The roles a package credits its contributors with come in two spellings, and both have to be read: EPUB 2 puts the
// role on the element (`<dc:creator opf:role="trl">`), EPUB 3 puts it in a separate refinement
// (`<meta refines="#translator" property="role" scheme="marc:relators">trl</meta>`). Reading only the attribute let
// every EPUB 3 translator, illustrator and editor through the embed guard, which then deleted them for good.
var (
	creatorElementPattern    = regexp.MustCompile(`(?is)<dc:creator\b([^>]*?)(?:/>|>.*?</dc:creator\s*>)`)
	roleAttributePattern     = regexp.MustCompile(`\b(?:opf:)?role\s*=\s*["']([^"']*)["']`)
	creatorIDPattern         = regexp.MustCompile(`\bid\s*=\s*["']([^"']*)["']`)
	refinementElementPattern = regexp.MustCompile(`(?is)<(?:opf:)?meta\b([^>]*)>(.*?)</(?:opf:)?meta\s*>`)
	refinesAttributePattern  = regexp.MustCompile(`\brefines\s*=\s*["']#([^"']*)["']`)
	propertyAttributePattern = regexp.MustCompile(`\bproperty\s*=\s*["']([^"']*)["']`)
)

// embeddedCreatorRoles lists the roles of the package's dc:creator elements, in document order, one entry per creator.
// A creator with no role is an author by convention (EPUB 2), and an empty entry says exactly that -- the caller still
// has to account for it, because embedding rewrites the creator list from the fields Mochil knows, so a roleless
// creator it does not know is dropped like any other.
func embeddedCreatorRoles(document string) []string {
	roles := make([]string, 0, 4)
	byID := map[string]int{}
	for _, element := range creatorElementPattern.FindAllStringSubmatch(document, -1) {
		role := ""
		if attribute := roleAttributePattern.FindStringSubmatch(element[1]); attribute != nil {
			role = strings.TrimSpace(attribute[1])
		}
		roles = append(roles, role)
		if id := creatorIDPattern.FindStringSubmatch(element[1]); id != nil && role == "" {
			byID[strings.TrimSpace(id[1])] = len(roles) - 1
		}
	}
	for _, refinement := range refinementElementPattern.FindAllStringSubmatch(document, -1) {
		if !refinesRole(refinement[1]) {
			continue
		}
		refines := refinesAttributePattern.FindStringSubmatch(refinement[1])
		if refines == nil {
			continue
		}
		index, ok := byID[strings.TrimSpace(refines[1])]
		if !ok || roles[index] != "" {
			continue
		}
		roles[index] = strings.TrimSpace(refinement[2])
	}
	return roles
}

// refinesRole reports whether a meta element's property attribute names the role, which EPUB 3 allows to be one of
// several space-separated properties.
func refinesRole(attributes string) bool {
	property := propertyAttributePattern.FindStringSubmatch(attributes)
	if property == nil {
		return false
	}
	for _, name := range strings.Fields(property[1]) {
		if name == "role" {
			return true
		}
	}
	return false
}
