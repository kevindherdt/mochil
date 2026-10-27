package transcode

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEvictionProtectsCurrentAndRecentlyUsedSessions(t *testing.T) {
	root := t.TempDir()
	old := time.Now().Add(-time.Hour)
	for _, key := range []string{"old", "recent", "current"} {
		directory := filepath.Join(root, key)
		if err := os.Mkdir(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "seg00000.m4s"), []byte("12345678"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(directory, old, old); err != nil {
			t.Fatal(err)
		}
	}
	engine := &Engine{root: root, maxBytes: 16, sessions: map[string]*session{}, readyAfter: 20 * time.Second}
	engine.sessions["recent"] = &session{key: "recent", directory: filepath.Join(root, "recent"), lastUsed: time.Now()}
	engine.evict("current")
	if _, err := os.Stat(filepath.Join(root, "old")); !os.IsNotExist(err) {
		t.Fatalf("old cache was not evicted: %v", err)
	}
	for _, key := range []string{"recent", "current"} {
		if _, err := os.Stat(filepath.Join(root, key)); err != nil {
			t.Fatalf("protected cache %q removed: %v", key, err)
		}
	}
}
