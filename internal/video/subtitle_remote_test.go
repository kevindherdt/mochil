package video

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func writeScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ffmpeg.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func waitGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("process %d survived", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("file %s never appeared", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRemoteSubtitleExtractorArgsAndOutput(t *testing.T) {
	root := t.TempDir()
	capture := filepath.Join(root, "argv.txt")
	script := writeScript(t, fmt.Sprintf(`printf '%%s\n' "$@" > %q
printf 'WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nHello\n'
`, capture))
	extractor, err := NewFFmpegRemoteSubtitleExtractor(script, 0)
	if err != nil {
		t.Fatal(err)
	}
	const sourceURL = "http://127.0.0.1:43210/stream/opaque"
	data, err := extractor.Extract(context.Background(), sourceURL, 3)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if !strings.Contains(string(data), "Hello") || !strings.HasPrefix(string(data), "WEBVTT") {
		t.Fatalf("data = %q", data)
	}
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-v", "error", "-nostdin", "-i", sourceURL, "-map", "0:3", "-c:s", "webvtt", "-f", "webvtt", "pipe:1"}
	got := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("argv = %q, want %q", got, want)
	}

	// The same extractor plumbing is available from the HLS store.
	store, err := NewHLSStore(filepath.Join(root, "hls"), script, 1<<20, 1, 1080, "")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	fromStore, err := store.NewRemoteSubtitleExtractor(time.Second)
	if err != nil {
		t.Fatalf("NewRemoteSubtitleExtractor: %v", err)
	}
	if _, err := fromStore.Extract(context.Background(), sourceURL, 3); err != nil {
		t.Fatalf("store extractor: %v", err)
	}
}

func TestRemoteSubtitleExtractorRejectsInvalidInputAndOutput(t *testing.T) {
	extractor, err := NewFFmpegRemoteSubtitleExtractor("true", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := extractor.Extract(context.Background(), "", 1); err == nil {
		t.Fatal("empty source URL accepted")
	}
	if _, err := extractor.Extract(context.Background(), "http://127.0.0.1:9/x", -1); err == nil {
		t.Fatal("negative stream index accepted")
	}

	nonVTT := writeScript(t, "printf 'not a subtitle\\n'\n")
	nonVTTExtractor, err := NewFFmpegRemoteSubtitleExtractor(nonVTT, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := nonVTTExtractor.Extract(context.Background(), "http://127.0.0.1:9/x", 1); err == nil {
		t.Fatal("non-WebVTT output accepted")
	}

	failing := writeScript(t, "echo 'http://127.0.0.1:9/stream/secret?Token=leak' >&2\nexit 1\n")
	failingExtractor, err := NewFFmpegRemoteSubtitleExtractor(failing, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, err = failingExtractor.Extract(context.Background(), "http://127.0.0.1:9/x", 1)
	if err == nil {
		t.Fatal("failing encoder returned no error")
	}
	for _, forbidden := range []string{"http://", "Token=", "leak"} {
		if strings.Contains(err.Error(), forbidden) {
			t.Fatalf("error leaked %q: %v", forbidden, err)
		}
	}
}

func TestRemoteSubtitleExtractorBoundedOutput(t *testing.T) {
	script := writeScript(t, "dd if=/dev/zero bs=1048576 count=17 2>/dev/null\n")
	extractor, err := NewFFmpegRemoteSubtitleExtractor(script, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, err = extractor.Extract(context.Background(), "http://127.0.0.1:9/x", 1)
	if !errors.Is(err, errSubtitleOutputLimit) {
		t.Fatalf("oversize output error = %v, want errSubtitleOutputLimit", err)
	}
}

func TestRemoteSubtitleExtractorTimeoutAndCancelKillProcess(t *testing.T) {
	root := t.TempDir()
	pidPath := filepath.Join(root, "pid.txt")
	script := writeScript(t, fmt.Sprintf("echo $$ > %q\nexec sleep 30\n", pidPath))
	extractor, err := NewFFmpegRemoteSubtitleExtractor(script, 80*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	_, err = extractor.Extract(context.Background(), "http://127.0.0.1:9/x", 1)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout error = %v, want DeadlineExceeded", err)
	}
	if time.Since(started) > 5*time.Second {
		t.Fatalf("timeout took %s", time.Since(started))
	}
	waitForFile(t, pidPath)
	raw, readErr := os.ReadFile(pidPath)
	if readErr != nil {
		t.Fatal(readErr)
	}
	pid, parseErr := strconv.Atoi(strings.TrimSpace(string(raw)))
	if parseErr != nil {
		t.Fatalf("pid %q: %v", raw, parseErr)
	}
	waitGone(t, pid)

	cancelPidPath := filepath.Join(root, "cancel-pid.txt")
	cancelScript := writeScript(t, fmt.Sprintf("echo $$ > %q\nexec sleep 30\n", cancelPidPath))
	cancelExtractor, err := NewFFmpegRemoteSubtitleExtractor(cancelScript, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, extractErr := cancelExtractor.Extract(ctx, "http://127.0.0.1:9/x", 1)
		done <- extractErr
	}()
	waitForFile(t, cancelPidPath)
	cancel()
	select {
	case extractErr := <-done:
		if !errors.Is(extractErr, context.Canceled) {
			t.Fatalf("cancel error = %v, want Canceled", extractErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not stop extraction")
	}
	raw, readErr = os.ReadFile(cancelPidPath)
	if readErr != nil {
		t.Fatal(readErr)
	}
	pid, parseErr = strconv.Atoi(strings.TrimSpace(string(raw)))
	if parseErr != nil {
		t.Fatalf("pid %q: %v", raw, parseErr)
	}
	waitGone(t, pid)
}

func TestRemoteSubtitleExtractorRealFFmpegSmoke(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	root := t.TempDir()
	subtitleFile := filepath.Join(root, "subs.srt")
	if err := os.WriteFile(subtitleFile, []byte("1\n00:00:00,000 --> 00:00:01,000\nHello remote\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mediaFile := filepath.Join(root, "sample.mkv")
	build := exec.Command(ffmpeg, "-v", "error", "-y",
		"-f", "lavfi", "-i", "color=c=black:s=64x64:d=2",
		"-f", "lavfi", "-i", "anullsrc=r=8000:cl=mono",
		"-i", subtitleFile,
		"-t", "2", "-c:v", "mpeg4", "-c:a", "aac", "-c:s", "ass", "-f", "matroska", mediaFile)
	if output, buildErr := build.CombinedOutput(); buildErr != nil {
		t.Skipf("could not build sample media: %v %s", buildErr, output)
	}
	next, err := os.ReadFile(mediaFile)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "sample.mkv", time.Time{}, bytes.NewReader(next))
	}))
	defer server.Close()
	extractor, err := NewFFmpegRemoteSubtitleExtractor(ffmpeg, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	data, err := extractor.Extract(context.Background(), server.URL+"/sample.mkv", 2)
	if err != nil {
		t.Fatalf("extract from real ffmpeg: %v", err)
	}
	if !strings.HasPrefix(string(data), "WEBVTT") || !strings.Contains(string(data), "Hello remote") {
		t.Fatalf("extracted WebVTT = %q", data)
	}
}
