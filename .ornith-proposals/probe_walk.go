package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func main() {
	root, _ := os.MkdirTemp("", "probe")
	defer os.RemoveAll(root)
	// A: a top-level directory containing a media file.
	os.MkdirAll(filepath.Join(root, "A"), 0o700)
	os.WriteFile(filepath.Join(root, "A", "x.mp3"), []byte("x"), 0o600)
	// A!.mp3: a sibling file at root whose name starts with the prefix "A"
	// followed by '!' (0x21), which sorts BELOW '/' (0x2a).
	os.WriteFile(filepath.Join(root, "A!.mp3"), []byte("x"), 0o600)

	var order []string
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		order = append(order, filepath.ToSlash(rel))
		return nil
	})
	fmt.Println("WalkDir relative order:")
	for _, o := range order {
		fmt.Printf("  %q\n", o)
	}

	// Simulate DiscoverNamed pagination with limit=1 and the real cursor rule.
	fmt.Println("\nPagination (limit=1):")
	after := ""
	page := 0
	for {
		page++
		if page > 5 {
			fmt.Println("  (aborting loop)")
			break
		}
		var got []string
		for _, o := range order {
			if o <= after {
				continue
			}
			got = append(got, o)
			if len(got) > 1 {
				break
			}
		}
		if len(got) == 0 {
			break
		}
		fmt.Printf("  page %d returns [%q]\n", page, got[0])
		after = got[0]
	}
	fmt.Println("\nLexicographically sorted order:")
	sorted := append([]string(nil), order...)
	// simple sort
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j] < sorted[i] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	for _, s := range sorted {
		fmt.Printf("  %q\n", s)
	}
}
