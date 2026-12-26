package video

import (
	"bufio"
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
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRemoteSubtitleWindowExtractorArgsAndStreams(t *testing.T) {
	root := t.TempDir()
	capture := filepath.Join(root, "argv.txt")
	script := writeScript(t, fmt.Sprintf(`printf '%%s\n' "$@" > %q
printf 'WEBVTT\n\n00:01:00.000 --> 00:01:01.000\nfirst line\n\n'
sleep 0.3
printf '00:01:02.000 --> 00:01:03.000\nsecond line\n'
`, capture))
	extractor, err := NewFFmpegRemoteSubtitleExtractor(script, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	const sourceURL = "http://127.0.0.1:43210/stream/opaque"
	firstChunk := make(chan string, 4)
	var final []byte
	done := make(chan error, 1)
	go func() {
		data, extractErr := extractor.ExtractWindow(context.Background(), sourceURL, 3,
			60*time.Second, 120*time.Second, func(chunk []byte) error {
				firstChunk <- string(chunk)
				return nil
			})
		final = data
		done <- extractErr
	}()
	select {
	case chunk := <-firstChunk:
		if !strings.Contains(chunk, "first line") {
			t.Fatalf("first chunk = %q, want first line", chunk)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no streamed chunk arrived")
	}
	select {
	case err := <-done:
		t.Fatalf("ExtractWindow returned before the script finished: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := <-done; err != nil {
		t.Fatalf("ExtractWindow: %v", err)
	}
	if !strings.Contains(string(final), "first line") || !strings.Contains(string(final), "second line") {
		t.Fatalf("final data = %q", final)
	}
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	want := []string{
		"-v", "error", "-nostdin", "-ss", "50", "-copyts", "-i", sourceURL,
		"-map", "0:3", "-to", "120", "-flush_packets", "1", "-c:s", "webvtt", "-f", "webvtt", "pipe:1",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("argv = %q, want %q", got, want)
	}
}

func TestRemoteSubtitleWindowExtractorCancelsProcessAndAcceptsEmptyWindow(t *testing.T) {
	root := t.TempDir()
	pidPath := filepath.Join(root, "pid.txt")
	script := writeScript(t, fmt.Sprintf("echo $$ > %q\nprintf 'WEBVTT\n\n00:01:00.000 --> 00:01:01.000\nfirst\n'\nexec sleep 30\n", pidPath))
	extractor, err := NewFFmpegRemoteSubtitleExtractor(script, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, extractErr := extractor.ExtractWindow(ctx, "http://127.0.0.1:9/x", 3, 60*time.Second, 120*time.Second, func([]byte) error { return nil })
		done <- extractErr
	}()
	waitForFile(t, pidPath)
	cancel()
	select {
	case extractErr := <-done:
		if !errors.Is(extractErr, context.Canceled) {
			t.Fatalf("cancel error = %v, want Canceled", extractErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not stop window extraction")
	}
	raw, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	waitGone(t, pid)

	emptyScript := writeScript(t, "printf 'WEBVTT\\n'")
	emptyExtractor, err := NewFFmpegRemoteSubtitleExtractor(emptyScript, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	empty, err := emptyExtractor.ExtractWindow(context.Background(), "http://127.0.0.1:9/x", 3, 360*time.Second, 420*time.Second, func([]byte) error { return nil })
	if err != nil {
		t.Fatalf("empty window returned an error: %v", err)
	}
	if strings.TrimSpace(string(empty)) != "WEBVTT" {
		t.Fatalf("empty window data = %q", empty)
	}
}

func buildWindowFixture(t *testing.T, root string) (string, string) {
	t.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	subtitleFile := filepath.Join(root, "subs.srt")
	body := "1\n00:00:10,000 --> 00:00:12,000\nearly\n\n" +
		"2\n00:04:58,000 --> 00:05:02,000\ncrossing border\n\n" +
		"3\n00:05:01,000 --> 00:05:03,000\ninside window\n\n" +
		"4\n00:09:58,000 --> 00:09:59,000\nlast window\n"
	if err := os.WriteFile(subtitleFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	// MP4 with mov_text subtitles: the windowed ffmpeg pass stops reading at
	// the window end, unlike the matroska demuxer used by the whole-file smoke
	// test (ffmpeg 9 keeps scanning matroska through EOF when only a subtitle
	// stream is mapped).
	mediaFile := filepath.Join(root, "sample.mp4")
	build := exec.Command(ffmpeg, "-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=s=320x240:d=600:r=10",
		"-f", "lavfi", "-i", "anullsrc=r=8000:cl=mono",
		"-i", subtitleFile,
		"-t", "600", "-c:v", "mpeg4", "-q:v", "3", "-c:a", "aac", "-c:s", "mov_text",
		"-movflags", "+faststart", mediaFile)
	if output, buildErr := build.CombinedOutput(); buildErr != nil {
		t.Skipf("could not build sample media: %v %s", buildErr, output)
	}
	return ffmpeg, mediaFile
}

type throttledRangeServer struct {
	server *httptest.Server
	bytes  atomic.Int64
	limit  int // bytes per second
}

func newThrottledRangeServer(t *testing.T, path string, bytesPerSecond int) *throttledRangeServer {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	throttled := &throttledRangeServer{limit: bytesPerSecond}
	throttled.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		start, end := 0, len(data)-1
		status := http.StatusOK
		if header := r.Header.Get("Range"); strings.HasPrefix(header, "bytes=") {
			spec := strings.TrimPrefix(header, "bytes=")
			pieces := strings.SplitN(spec, "-", 2)
			if len(pieces) == 2 {
				if parsed, parseErr := strconv.Atoi(pieces[0]); parseErr == nil && parsed >= 0 && parsed < len(data) {
					start = parsed
				}
				if parsed, parseErr := strconv.Atoi(pieces[1]); parseErr == nil && parsed >= start && parsed < len(data) {
					end = parsed
				}
				status = http.StatusPartialContent
			}
		}
		slice := data[start : end+1]
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Length", strconv.Itoa(len(slice)))
		if status == http.StatusPartialContent {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
		}
		w.WriteHeader(status)
		if r.Method == http.MethodHead {
			return
		}
		flusher, _ := w.(http.Flusher)
		chunk := 32 << 10
		if bytesPerSecond > 0 {
			if scaled := bytesPerSecond / 20; scaled > 0 && scaled < chunk {
				chunk = scaled
			}
		}
		started := time.Now()
		written := 0
		for written < len(slice) {
			size := min(chunk, len(slice)-written)
			n, writeErr := w.Write(slice[written : written+size])
			if n > 0 {
				written += n
				throttled.bytes.Add(int64(n))
				if flusher != nil {
					flusher.Flush()
				}
				if bytesPerSecond > 0 {
					expected := time.Duration(float64(written)/float64(bytesPerSecond)*float64(time.Second)) - time.Since(started)
					if expected > 0 {
						time.Sleep(expected)
					}
				}
			}
			if writeErr != nil {
				return
			}
		}
	}))
	t.Cleanup(throttled.server.Close)
	return throttled
}

func parseVTTByText(t *testing.T, data []byte) map[string]string {
	t.Helper()
	result := map[string]string{}
	var block []string
	flush := func() {
		if len(block) < 2 {
			block = nil
			return
		}
		timing := ""
		timingIndex := -1
		for index, line := range block {
			if strings.Contains(line, "-->") {
				timing = strings.TrimSpace(line)
				timingIndex = index
				break
			}
		}
		if timingIndex >= 0 {
			text := strings.TrimSpace(strings.Join(block[timingIndex+1:], "\n"))
			result[text] = timing
		}
		block = nil
	}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		block = append(block, line)
	}
	flush()
	return result
}

func TestRemoteSubtitleWindowRealFFmpegStreamsEarlyAndMatchesWholeTimestamps(t *testing.T) {
	root := t.TempDir()
	ffmpeg, mediaFile := buildWindowFixture(t, root)
	info, err := os.Stat(mediaFile)
	if err != nil {
		t.Fatal(err)
	}
	throttled := newThrottledRangeServer(t, mediaFile, 4<<20)
	sourceURL := throttled.server.URL + "/sample.mkv"

	wholeExtractor, err := NewFFmpegRemoteSubtitleExtractor(ffmpeg, 60*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	whole, err := wholeExtractor.Extract(context.Background(), sourceURL, 2)
	if err != nil {
		t.Fatalf("whole Extract: %v", err)
	}
	wholeTimings := parseVTTByText(t, whole)
	if len(wholeTimings) < 4 {
		t.Fatalf("whole cues = %#v (body %q)", wholeTimings, whole)
	}

	// A fresh server for the measured window so byte counts are not polluted by the whole pass.
	measured := newThrottledRangeServer(t, mediaFile, 4<<20)
	extractor, err := NewFFmpegRemoteSubtitleExtractor(ffmpeg, 60*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	firstCueAt := make(chan time.Time, 1)
	firstCueText := make(chan string, 1)
	var firstCueOnce sync.Once
	started := time.Now()
	windowData, err := extractor.ExtractWindow(context.Background(), measured.server.URL+"/sample.mkv", 2,
		300*time.Second, 360*time.Second, func(chunk []byte) error {
			// Prove the cue at the playhead itself is streamed while the window is still being read,
			// not merely the WEBVTT header ahead of the end.
			if strings.Contains(string(chunk), "crossing border") {
				firstCueOnce.Do(func() {
					firstCueAt <- time.Now()
					firstCueText <- string(chunk)
				})
			}
			return nil
		})
	if err != nil {
		t.Fatalf("window ExtractWindow: %v", err)
	}
	finished := time.Now()
	select {
	case at := <-firstCueAt:
		if at.Sub(started) >= finished.Sub(started) {
			t.Fatalf("playhead cue arrived at %s, after finish %s", at.Sub(started), finished.Sub(started))
		}
		if text := <-firstCueText; !strings.Contains(text, "crossing border") {
			t.Fatalf("first streamed cue chunk = %q, want crossing border", text)
		}
	default:
		t.Fatal("ExtractWindow never streamed the playhead cue in a chunk before finishing")
	}
	totalRead := measured.bytes.Load()
	if totalRead <= 0 || totalRead >= info.Size()/4 {
		t.Fatalf("window read %d of %d bytes, want a small part of the file", totalRead, info.Size())
	}
	windowTimings := parseVTTByText(t, windowData)
	if windowTimings["crossing border"] != wholeTimings["crossing border"] {
		t.Fatalf("crossing cue timing = %q, whole = %q", windowTimings["crossing border"], wholeTimings["crossing border"])
	}
	if windowTimings["inside window"] != wholeTimings["inside window"] {
		t.Fatalf("inside cue timing = %q, whole = %q", windowTimings["inside window"], wholeTimings["inside window"])
	}
	if _, present := windowTimings["early"]; present {
		t.Fatalf("middle window included an early cue: %#v", windowTimings)
	}

	lastData, err := extractor.ExtractWindow(context.Background(), measured.server.URL+"/sample.mkv", 2,
		540*time.Second, 600*time.Second, func([]byte) error { return nil })
	if err != nil {
		t.Fatalf("last window ExtractWindow: %v", err)
	}
	lastTimings := parseVTTByText(t, lastData)
	if lastTimings["last window"] != wholeTimings["last window"] {
		t.Fatalf("last window timing = %q, whole = %q", lastTimings["last window"], wholeTimings["last window"])
	}

	emptyData, err := extractor.ExtractWindow(context.Background(), sourceURL, 2,
		360*time.Second, 420*time.Second, func([]byte) error { return nil })
	if err != nil {
		t.Fatalf("empty window error: %v", err)
	}
	if cues := parseVTTByText(t, emptyData); len(cues) != 0 {
		t.Fatalf("empty window cues = %#v", cues)
	}
	if !strings.HasPrefix(strings.TrimSpace(string(emptyData)), "WEBVTT") {
		t.Fatalf("empty window data = %q", emptyData)
	}
}
