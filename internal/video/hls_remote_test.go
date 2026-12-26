package video

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHLSEvictSkipsTransientRemoteDirectories(t *testing.T) {
	root := t.TempDir()
	stale := filepath.Join(root, "localsession")
	remote := filepath.Join(root, remoteHLSDirectoryPrefix+"abc")
	for _, directory := range []string{stale, remote} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "seg00000.ts"), make([]byte, 1024), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store := &HLSStore{root: root, maxBytes: 16, sessions: map[string]*hlsSession{}, readyAfter: time.Second}
	store.evict("keep")
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale local session was not evicted: %v", err)
	}
	if _, err := os.Stat(remote); err != nil {
		t.Fatalf("transient remote directory was evicted: %v", err)
	}
}

func TestRemoteHLSStartSeekAndCloseCleanup(t *testing.T) {
	root := t.TempDir()
	script := filepath.Join(root, "encoder.sh")
	capture := filepath.Join(root, "argv.txt")
	pidPath := filepath.Join(root, "pid.txt")
	body := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %q
start=0
seg=""
while [ $# -gt 0 ]; do
  case "$1" in
    -start_number) start="$2"; shift 2 ;;
    -hls_segment_filename) seg="$2"; shift 2 ;;
    *) shift ;;
  esac
done
echo $$ > %q
path=$(printf "$seg" "$start")
dir=$(dirname "$path")
printf 'segment-%%s' "$start" > "$path"
printf '#EXTM3U\n#EXT-X-VERSION:3\n#EXTINF:2.0,\nseg%%05d.ts\n#EXT-X-ENDLIST\n' "$start" > "$dir/_ffmpeg.m3u8"
exec sleep 30
`, capture, pidPath)
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := NewHLSStore(filepath.Join(root, "hls"), script, 1<<20, 2, 1080, "")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	item := Item{LibraryID: "jellyfin-srv:conn:view", ID: "movie", Revision: "rev", Duration: 120, Audio: []AudioStream{{Index: 1}}}
	session, err := store.StartRemote("http://127.0.0.1:9/stream/opaque", item, 1, HLSQualityLow)
	if err != nil {
		t.Fatalf("StartRemote: %v", err)
	}
	segment, mediaType, err := session.Open("seg00000.ts")
	if err != nil {
		t.Fatalf("open first segment: %v", err)
	}
	first, _ := os.ReadFile(segment.Name())
	segment.Close()
	if mediaType != "video/mp2t" || string(first) != "segment-0" {
		t.Fatalf("first segment = %q type %q", first, mediaType)
	}
	args, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	argv := string(args)
	for _, want := range []string{"http://127.0.0.1:9/stream/opaque", "-map\n0:1", "-maxrate\n1500k", "-b:a\n80k"} {
		if !strings.Contains(argv, want) {
			t.Fatalf("remote encoder argv lacks %q: %s", want, argv)
		}
	}
	if err := session.EnsureSegment(30); err != nil {
		t.Fatalf("EnsureSegment: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		data, _ := os.ReadFile(capture)
		encoded := string(data)
		if strings.Contains(encoded, "-start_number\n30") && strings.Contains(encoded, "-ss\n60") && strings.Contains(encoded, "-output_ts_offset\n60") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("seeked remote encoder argv not observed: %s", encoded)
		}
		time.Sleep(10 * time.Millisecond)
	}
	seeked, _, err := session.Open("seg00030.ts")
	if err != nil {
		t.Fatalf("open seeked segment: %v", err)
	}
	seekedBody, _ := os.ReadFile(seeked.Name())
	seeked.Close()
	if string(seekedBody) != "segment-30" {
		t.Fatalf("seeked segment = %q", seekedBody)
	}
	pidData, _ := os.ReadFile(pidPath)
	pid := strings.TrimSpace(string(pidData))
	directory := session.directory
	session.Close()
	if _, err := os.Stat(directory); !os.IsNotExist(err) {
		t.Fatalf("remote directory survived Close: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat("/proc/" + pid); os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("encoder process %s survived Close", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRemoteHLSFailureRemovesDirectory(t *testing.T) {
	root := t.TempDir()
	script := filepath.Join(root, "encoder.sh")
	launches := filepath.Join(root, "launches.txt")
	if err := os.WriteFile(script, []byte(fmt.Sprintf("#!/bin/sh\nprintf 'launch\\n' >> %q\nexit 1\n", launches)), 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := NewHLSStore(filepath.Join(root, "hls"), script, 1<<20, 1, 1080, "")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	item := Item{LibraryID: "jellyfin-srv:conn:view", ID: "movie", Revision: "rev", Duration: 30, Audio: []AudioStream{{Index: 1}}}
	session, err := store.StartRemote("http://127.0.0.1:9/stream/opaque", item, 1, HLSQualityHigh)
	if err != nil {
		t.Fatal(err)
	}
	directory := session.directory
	if _, _, err := session.Open("seg00000.ts"); err == nil {
		t.Fatal("failed encoder unexpectedly produced a segment")
	}
	if _, err := os.Stat(directory); !os.IsNotExist(err) {
		t.Fatalf("failed remote encoder left its directory: %v", err)
	}
	launchCount := func() int {
		data, err := os.ReadFile(launches)
		if os.IsNotExist(err) {
			return 0
		}
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(data), "launch\n")
	}
	if got := launchCount(); got != 1 {
		t.Fatalf("initial launches = %d, want 1", got)
	}
	// Repeated requests during the failure backoff must not respawn ffmpeg.
	for attempt := 0; attempt < 5; attempt++ {
		if err := session.EnsureSegment(0); err == nil {
			t.Fatalf("EnsureSegment during backoff succeeded on attempt %d", attempt)
		}
		if _, _, err := session.Open("seg00000.ts"); err == nil {
			t.Fatalf("Open during backoff succeeded on attempt %d", attempt)
		}
	}
	if got := launchCount(); got != 1 {
		t.Fatalf("launches after repeated failed requests = %d, want 1", got)
	}
	// Once the retry window elapses one new attempt is allowed.
	session.mu.Lock()
	session.retryAfter = time.Now().Add(-time.Second)
	session.mu.Unlock()
	if err := session.EnsureSegment(0); err != nil {
		t.Fatalf("EnsureSegment after retry window: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for launchCount() != 2 {
		if time.Now().After(deadline) {
			t.Fatalf("launch after retry window = %d, want 2", launchCount())
		}
		time.Sleep(10 * time.Millisecond)
	}
	session.Close()
}
