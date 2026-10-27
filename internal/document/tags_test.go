package document

import (
	"reflect"
	"testing"
)

func TestPageTagsReadsFrontmatterAndInlineTagsButNotCode(t *testing.T) {
	content := "---\ntitle: X\ntags:\n  - Project\n  - \"#Deep/Work\"\n---\n# Heading\nText #idea and (#Idea) with a [[Page#Section]] and https://x.test/#anchor.\n`#code` and #2024 are not tags\n```\n#fenced\n```\n#last-one\n"
	got := pageTags(content)
	want := []string{"project", "deep/work", "idea", "last-one"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tags = %#v, want %#v", got, want)
	}
}

func TestFrontmatterTagsInlineForms(t *testing.T) {
	for _, front := range []string{"tags: [a, b]\n", "tags: a, b\n", "tag: a b\n"} {
		if got := pageTags("---\n" + front + "---\nBody"); !reflect.DeepEqual(got, []string{"a", "b"}) {
			t.Fatalf("%q => %#v", front, got)
		}
	}
	if got := pageTags("No frontmatter, #solo"); !reflect.DeepEqual(got, []string{"solo"}) {
		t.Fatalf("got %#v", got)
	}
}
