package artwork

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestGeneratorCoalescesMatchingImageRequests(t *testing.T) {
	root := t.TempDir()
	countPath := filepath.Join(root, "runs")
	commandPath := filepath.Join(root, "extract")
	script := "#!/bin/sh\n" +
		"printf x >> " + strconv.Quote(countPath) + "\n" +
		"sleep 0.05\n" +
		"for last do :; done\n" +
		"printf image > \"$last\"\n"
	if err := os.WriteFile(commandPath, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	generator, err := NewGenerator(filepath.Join(root, "cache"), commandPath, 1<<20, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer generator.Close()
	inputs := make([]*os.File, 2)
	for index := range inputs {
		path := filepath.Join(root, "input-"+strconv.Itoa(index))
		if err := os.WriteFile(path, []byte("source"), 0o600); err != nil {
			t.Fatal(err)
		}
		inputs[index], err = os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
	}
	var wait sync.WaitGroup
	errors := make(chan error, len(inputs))
	for _, input := range inputs {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, imageErr := generator.Image(input, "same-key")
			errors <- imageErr
		}()
	}
	wait.Wait()
	close(errors)
	for imageErr := range errors {
		if imageErr != nil {
			t.Fatal(imageErr)
		}
	}
	runs, err := os.ReadFile(countPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(runs) != "x" {
		t.Fatalf("extractor ran %d times", len(runs))
	}
}

// The cache used to be walked and every entry stat-ed after each image job. The running total makes that walk
// rare, and eviction stops at a low-water mark so a burst of previews does not walk once per frame.
func TestEvictionGoesToALowWaterMarkAndKeepsTheNewest(t *testing.T) {
	cache := t.TempDir()
	paths := make([]string, 4)
	for index := range paths {
		paths[index] = filepath.Join(cache, "frame-"+strconv.Itoa(index)+".jpg")
		if err := os.WriteFile(paths[index], make([]byte, 30), 0o600); err != nil {
			t.Fatal(err)
		}
		stamp := time.Unix(int64(index+1), 0)
		if err := os.Chtimes(paths[index], stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	generator := &Generator{root: cache, maxBytes: 100}
	generator.evict(paths[3], 0)
	if generator.total != 90 {
		t.Fatalf("total after eviction = %d, want 90", generator.total)
	}
	if _, err := os.Stat(paths[0]); !os.IsNotExist(err) {
		t.Fatal("the oldest frame survived eviction")
	}
	for _, path := range paths[1:] {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s was evicted below the low-water mark: %v", filepath.Base(path), err)
		}
	}
	// Under the cap, nothing is even read: one more small file must not evict anything.
	if err := os.WriteFile(filepath.Join(cache, "extra.jpg"), make([]byte, 5), 0o600); err != nil {
		t.Fatal(err)
	}
	generator.evict(filepath.Join(cache, "extra.jpg"), 5)
	if generator.total != 95 {
		t.Fatalf("total under the cap = %d, want 95", generator.total)
	}
	for _, path := range paths[1:] {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s was evicted while under the cap", filepath.Base(path))
		}
	}
}
