package artwork

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"mochil/internal/statefile"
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

// Two generators over the same cache root must never share one fixed target+".tmp": racing them used to make
// one rename fail (or overwrite the other's bytes) because both ffmpeg processes wrote the same temporary.
func TestGeneratorUsesUniqueTemporaryNamesAcrossInstances(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "cache")
	markers := filepath.Join(root, "markers")
	if err := os.Mkdir(markers, 0o700); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(root, "temps")
	commandPath := filepath.Join(root, "extract")
	script := "#!/bin/sh\n" +
		"for last do :; done\n" +
		"tag=$(cat <&3)\n" +
		"printf '%s\\n' \"$last\" >> " + strconv.Quote(logPath) + "\n" +
		"printf '%s' \"$tag\" > \"$last\"\n" +
		"touch " + strconv.Quote(markers) + "/$$\n" +
		"while [ \"$(ls " + strconv.Quote(markers) + " | wc -l)\" -lt 2 ]; do sleep 0.01; done\n"
	if err := os.WriteFile(commandPath, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	generators := make([]*Generator, 2)
	for index := range generators {
		generator, err := NewGenerator(cache, commandPath, 1<<20, 1)
		if err != nil {
			t.Fatal(err)
		}
		defer generator.Close()
		generators[index] = generator
	}
	inputs := make([]*os.File, 2)
	for index := range inputs {
		path := filepath.Join(root, "input-"+strconv.Itoa(index))
		if err := os.WriteFile(path, []byte(string(rune('a'+index))), 0o600); err != nil {
			t.Fatal(err)
		}
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		inputs[index] = file
	}
	var group sync.WaitGroup
	problems := make(chan error, len(inputs))
	for index := range inputs {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			if _, err := generators[index].Image(inputs[index], "shared-key"); err != nil {
				problems <- err
			}
		}(index)
	}
	group.Wait()
	close(problems)
	for err := range problems {
		t.Fatalf("concurrent Image failed: %v", err)
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	temps := strings.Fields(string(raw))
	if len(temps) != 2 || temps[0] == temps[1] {
		t.Fatalf("expected two unique temporary names, got %v", temps)
	}
	fixed := filepath.Join(cache, "shared-key.jpg.tmp")
	for _, temporary := range temps {
		if temporary == fixed {
			t.Fatalf("generator still used the shared fixed temporary %s", fixed)
		}
	}
	data, err := os.ReadFile(filepath.Join(cache, "shared-key.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "a" && string(data) != "b" {
		t.Fatalf("published image is neither input: %q", data)
	}
}

func TestGeneratorSyncsTheImageBeforeRenameAndTheDirectoryAfter(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "cache")
	commandPath := filepath.Join(root, "extract")
	script := "#!/bin/sh\nfor last do :; done\nprintf image > \"$last\"\n"
	if err := os.WriteFile(commandPath, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	generator, err := NewGenerator(cache, commandPath, 1<<20, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer generator.Close()
	target := filepath.Join(cache, "key.jpg")
	var events []string
	generator.syncFile = func(path string) error {
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Errorf("target was published before the file sync")
		}
		if info, err := os.Stat(path); err != nil || info.Size() == 0 {
			t.Errorf("temporary %s was not written before sync: %v", path, err)
		}
		events = append(events, "file")
		return statefile.SyncFile(path)
	}
	generator.syncDirectory = func(dir string) error {
		if data, err := os.ReadFile(target); err != nil || string(data) != "image" {
			t.Errorf("directory synced before a complete target existed: %q, %v", data, err)
		}
		events = append(events, "directory")
		return statefile.SyncDirectory(dir)
	}
	inputPath := filepath.Join(root, "input")
	if err := os.WriteFile(inputPath, []byte("source"), 0o600); err != nil {
		t.Fatal(err)
	}
	input, err := os.Open(inputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	if _, err := generator.Image(input, "key"); err != nil {
		t.Fatalf("Image: %v", err)
	}
	if strings.Join(events, ",") != "file,directory" {
		t.Fatalf("durability events = %v, want sync file then sync directory", events)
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
