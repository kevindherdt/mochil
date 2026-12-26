package video

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	defaultRemoteSubtitleTimeout = 120 * time.Second

	// SubtitleWindowSize is the fixed, aligned window length shared by web
	// clients and the server's subtitle cache. Every window begins on a multiple
	// of this length, starting at zero, so two viewers share cached windows.
	SubtitleWindowSize = 60 * time.Second
	// subtitleWindowLead is read before the window start so a line already on
	// screen at the start is included in the window's cues.
	subtitleWindowLead = 10 * time.Second
)

var errSubtitleOutputLimit = errors.New("subtitle output exceeded limit")

// RemoteSubtitleExtractor extracts one text subtitle stream from a remote
// (typically loopback-proxied) media URL as WebVTT. Unlike SubtitleExtractor,
// which reads a local *os.File, this feeds ffmpeg a URL directly.
type RemoteSubtitleExtractor interface {
	Extract(ctx context.Context, sourceURL string, streamIndex int) ([]byte, error)
}

// RemoteSubtitleWindowExtractor is the streaming, time-windowed form used for
// remote files: only one aligned window is read, cues are emitted as ffmpeg
// writes them, and timestamps stay on the whole video's timeline.
type RemoteSubtitleWindowExtractor interface {
	ExtractWindow(ctx context.Context, sourceURL string, streamIndex int, start, end time.Duration, emit func([]byte) error) ([]byte, error)
}

// FFmpegRemoteSubtitleExtractor runs ffmpeg on a remote input URL, selecting
// one text subtitle stream and writing WebVTT to stdout. The URL should be a
// short-lived Mochil loopback proxy so credentials never reach ffmpeg's argv.
type FFmpegRemoteSubtitleExtractor struct {
	command string
	timeout time.Duration
}

func NewFFmpegRemoteSubtitleExtractor(command string, timeout time.Duration) (*FFmpegRemoteSubtitleExtractor, error) {
	resolved, err := exec.LookPath(command)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = defaultRemoteSubtitleTimeout
	}
	return &FFmpegRemoteSubtitleExtractor{command: resolved, timeout: timeout}, nil
}

// NewRemoteSubtitleExtractor builds a remote subtitle extractor from the same
// resolved ffmpeg binary the HLS store uses. The command path comes from the
// server configuration; no caller-supplied flags ever reach argv.
func (s *HLSStore) NewRemoteSubtitleExtractor(timeout time.Duration) (*FFmpegRemoteSubtitleExtractor, error) {
	if s == nil || strings.TrimSpace(s.command) == "" {
		return nil, errors.New("subtitle extractor is unavailable")
	}
	if timeout <= 0 {
		timeout = defaultRemoteSubtitleTimeout
	}
	return &FFmpegRemoteSubtitleExtractor{command: s.command, timeout: timeout}, nil
}

// trimSubtitlePrefix drops a leading byte-order mark and whitespace before the
// WEBVTT header. Written with byte comparisons so no control characters need to
// appear in a Go string literal.
func trimSubtitlePrefix(data []byte) []byte {
	for len(data) > 0 {
		switch data[0] {
		case 0x09, 0x0a, 0x0d, 0x20:
			data = data[1:]
		case 0xef:
			if len(data) >= 3 && data[1] == 0xbb && data[2] == 0xbf {
				data = data[3:]
				continue
			}
			return data
		default:
			return data
		}
	}
	return data
}

func validSubtitleHeader(data []byte) bool {
	return bytes.HasPrefix(trimSubtitlePrefix(data), []byte("WEBVTT"))
}

func (e *FFmpegRemoteSubtitleExtractor) Extract(parent context.Context, sourceURL string, streamIndex int) ([]byte, error) {
	sourceURL = strings.TrimSpace(sourceURL)
	if e == nil || strings.TrimSpace(e.command) == "" || sourceURL == "" || streamIndex < 0 || streamIndex > 1_000_000 {
		return nil, errors.New("invalid subtitle input")
	}
	ctx, cancel := context.WithTimeout(parent, e.timeout)
	defer cancel()
	output := &boundedWriter{remaining: maximumSubtitleBytes}
	stderr := &limitedBuffer{remaining: 64 << 10}
	command := exec.CommandContext(ctx, e.command,
		"-v", "error", "-nostdin",
		"-i", sourceURL,
		"-map", "0:"+strconv.Itoa(streamIndex),
		"-c:s", "webvtt",
		"-f", "webvtt",
		"pipe:1",
	)
	command.WaitDelay = 5 * time.Second
	command.Stdout, command.Stderr = output, stderr
	runErr := command.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if output.overflowed || errors.Is(runErr, errSubtitleOutputLimit) {
		return nil, errSubtitleOutputLimit
	}
	if runErr != nil {
		// Never surface ffmpeg stderr here: it can echo the remote URL and
		// response details. Callers map this to a generic bad response.
		return nil, errors.New("subtitle extraction failed")
	}
	data := output.Bytes()
	if len(data) == 0 || !validSubtitleHeader(data) {
		return nil, errors.New("subtitle extraction returned no WebVTT")
	}
	return append([]byte(nil), data...), nil
}

func subtitleSeconds(value time.Duration) string {
	if value < 0 {
		value = 0
	}
	return strconv.FormatFloat(value.Seconds(), 'f', -1, 64)
}

// ExtractWindow runs ffmpeg with an input seek a little before the window start
// and `-copyts` so cue timestamps remain on the whole video's timeline. Cues are
// passed to emit as ffmpeg produces them; a window with no lines is a valid
// result (its WebVTT header only).
func (e *FFmpegRemoteSubtitleExtractor) ExtractWindow(parent context.Context, sourceURL string, streamIndex int, start, end time.Duration, emit func([]byte) error) ([]byte, error) {
	sourceURL = strings.TrimSpace(sourceURL)
	if e == nil || strings.TrimSpace(e.command) == "" || sourceURL == "" ||
		streamIndex < 0 || streamIndex > 1_000_000 || start < 0 || end <= start {
		return nil, errors.New("invalid subtitle input")
	}
	seekStart := start - subtitleWindowLead
	if seekStart < 0 {
		seekStart = 0
	}
	ctx, cancel := context.WithTimeout(parent, e.timeout)
	defer cancel()
	command := exec.CommandContext(ctx, e.command,
		"-v", "error", "-nostdin",
		"-ss", subtitleSeconds(seekStart), "-copyts",
		"-i", sourceURL,
		"-map", "0:"+strconv.Itoa(streamIndex),
		"-to", subtitleSeconds(end),
		"-flush_packets", "1",
		"-c:s", "webvtt",
		"-f", "webvtt",
		"pipe:1",
	)
	command.WaitDelay = 5 * time.Second
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, errors.New("subtitle extraction failed")
	}
	stderr := &limitedBuffer{remaining: 64 << 10}
	command.Stderr = stderr
	if err := command.Start(); err != nil {
		return nil, errors.New("subtitle extraction failed")
	}
	output := &boundedWriter{remaining: maximumSubtitleBytes}
	readBuffer := make([]byte, 32<<10)
	var emitErr error
	for {
		read, readErr := stdout.Read(readBuffer)
		if read > 0 {
			if _, writeErr := output.Write(readBuffer[:read]); writeErr != nil {
				emitErr = errSubtitleOutputLimit
				cancel()
				break
			}
			if emit != nil {
				chunk := append([]byte(nil), readBuffer[:read]...)
				if err := emit(chunk); err != nil {
					emitErr = err
					cancel()
					break
				}
			}
		}
		if readErr != nil {
			break
		}
	}
	runErr := command.Wait()
	if output.overflowed || errors.Is(emitErr, errSubtitleOutputLimit) {
		return nil, errSubtitleOutputLimit
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if emitErr != nil {
		return nil, emitErr
	}
	if runErr != nil {
		// Never surface ffmpeg stderr here; it can echo the remote URL.
		return nil, errors.New("subtitle extraction failed")
	}
	data := output.Bytes()
	if len(data) == 0 {
		data = []byte("WEBVTT\n")
		if emit != nil {
			if err := emit(append([]byte(nil), data...)); err != nil {
				return nil, err
			}
		}
	}
	if !validSubtitleHeader(data) {
		return nil, errors.New("subtitle extraction returned no WebVTT")
	}
	return append([]byte(nil), data...), nil
}
