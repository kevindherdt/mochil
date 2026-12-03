package ingest

import (
	"strings"
	"testing"
)

// The filesystem limit is on the whole path component, and the extension is part of it. truncatePart only cut names
// that were already longer than 255 bytes, so a title of 251–255 bytes was left alone, ".epub" pushed the component to
// 256–260, and the target every in-function check called valid was refused by the filesystem (or by Plan's own
// confinement check) after the batch had already staged the files.
func TestANameIsTruncatedToLeaveRoomForItsExtension(t *testing.T) {
	for _, length := range []int{250, 251, 252, 255, 256, 400} {
		title := strings.Repeat("a", length)
		path, ok := TargetFor(NamingCalibre, "/incoming/book.epub", Proposal{Kind: Publication, Title: title, Authors: []string{"Author"}})
		if !ok {
			continue // a preset that refuses the row outright is allowed; producing an invalid path is not
		}
		component := path[strings.LastIndexByte(path, '/')+1:]
		if len(component) > maximumPathComponentBytes {
			t.Fatalf("a %d-byte title produced a %d-byte component: the extension was not accounted for", length, len(component))
		}
		if !ValidManagedPath(path) {
			t.Fatalf("a %d-byte title produced an invalid target %q", length, path)
		}
	}
}

// The same limit on the default preset's suggestion, which had no truncation at all: any title of 251 bytes or more
// was a target preview showed and Plan then refused, and one such row fails the whole batch.
func TestTheSuggestedTargetIsAlsoTruncated(t *testing.T) {
	for _, length := range []int{251, 255, 300, 4096} {
		target := suggestedTarget("/incoming/book.epub", Proposal{Kind: Publication, Title: strings.Repeat("b", length)})
		if target == "" {
			t.Fatalf("a %d-byte title produced no target at all", length)
		}
		component := target[strings.LastIndexByte(target, '/')+1:]
		if len(component) > maximumPathComponentBytes {
			t.Fatalf("a %d-byte title produced a %d-byte component", length, len(component))
		}
		if !ValidManagedPath(target) {
			t.Fatalf("a %d-byte title produced an invalid target %q", length, target)
		}
	}
}
