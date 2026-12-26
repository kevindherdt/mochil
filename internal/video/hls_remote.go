package video

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"mochil/internal/safely"
	"mochil/internal/transcode"
)

const remoteHLSDirectoryPrefix = "remote-"

// RemoteHLS is a transient ffmpeg HLS transcode of an HTTP(S) source. It
// reuses the local HLS store's quality profiles and encoder arguments, but
// writes segments to a temporary directory that Close removes, so no permanent
// copy is kept on disk. Callers stop it with Close; a failed encoder also
// removes its directory.
type RemoteHLS struct {
	store      *HLSStore
	directory  string
	item       Item
	audioIndex int
	quality    HLSQuality
	profile    hlsProfile
	sourceURL  string

	restartMu  sync.Mutex
	mu         sync.Mutex
	process    *exec.Cmd
	cancel     context.CancelFunc
	done       chan struct{}
	generation uint64
	failed     error
	failures   int
	retryAfter time.Time
	closed     bool
	start      int

	notifyMu sync.Mutex
	notifyCh chan struct{}

	watchStop chan struct{}
	watchDone chan struct{}
}

func (r *RemoteHLS) wake() {
	r.notifyMu.Lock()
	old := r.notifyCh
	r.notifyCh = nil
	r.notifyMu.Unlock()
	if old != nil {
		close(old)
	}
}

func (r *RemoteHLS) waitChannel() chan struct{} {
	r.notifyMu.Lock()
	defer r.notifyMu.Unlock()
	if r.notifyCh == nil {
		r.notifyCh = make(chan struct{})
	}
	return r.notifyCh
}

// watchState reads the encoder generation and start segment under the session
// lock; the watcher outlives individual encoder launches, so it needs both to
// notice a seek (new start) and a restart reusing the same start name.
func (r *RemoteHLS) watchState() (uint64, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.generation, r.start
}

func watchRemoteSegments(stop <-chan struct{}, directory string, wake func(), state ...func() (uint64, int)) {
	var watchState func() (uint64, int)
	if len(state) > 0 {
		watchState = state[0]
	}
	watchRemoteSegmentsWithState(stop, directory, wake, watchState)
}

// watchRemoteSegmentsWithState polls only the next expected segment name (and
// the fMP4 init file) on behalf of every waiter. Counting directory entries
// rescanned the whole segment directory forty times a second and cost about
// half a CPU core for a 12,000-segment stream.
func watchRemoteSegmentsWithState(stop <-chan struct{}, directory string, wake func(), state func() (uint64, int)) {
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	var generation uint64
	var start int
	if state != nil {
		generation, start = state()
	}
	next := start
	initSeen := readyVideoFile(filepath.Join(directory, "init.mp4"))
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
		if state != nil {
			currentGeneration, currentStart := state()
			if currentGeneration != generation {
				generation, start, next = currentGeneration, currentStart, currentStart
				initSeen = readyVideoFile(filepath.Join(directory, "init.mp4"))
			} else if currentStart != start {
				start, next = currentStart, currentStart
			}
		}
		changed := false
		if !initSeen && readyVideoFile(filepath.Join(directory, "init.mp4")) {
			initSeen = true
			changed = true
		}
		for {
			if readyVideoSegmentName(directory, next) == "" {
				break
			}
			next++
			changed = true
		}
		if changed {
			wake()
		}
	}
}

// StartRemote starts a transient HLS transcode of sourceURL with the same
// quality profile and encoder arguments as the local HLS store. The caller
// owns the returned session and must Close it when playback ends.
func (s *HLSStore) StartRemote(sourceURL string, item Item, audioIndex int, quality HLSQuality) (*RemoteHLS, error) {
	sourceURL = strings.TrimSpace(sourceURL)
	if sourceURL == "" || audioIndex < 0 || (len(item.Audio) > 0 && !containsAudioStream(item.Audio, audioIndex)) {
		return nil, errors.New("invalid HLS source")
	}
	if s == nil || strings.TrimSpace(s.command) == "" {
		return nil, errors.New("HLS encoder is unavailable")
	}
	profile := s.profile(quality)
	if err := os.MkdirAll(s.root, 0o750); err != nil {
		return nil, err
	}
	directory, err := os.MkdirTemp(s.root, remoteHLSDirectoryPrefix)
	if err != nil {
		return nil, err
	}
	session := &RemoteHLS{
		store:      s,
		directory:  directory,
		item:       item,
		audioIndex: audioIndex,
		quality:    profile.name,
		profile:    profile,
		sourceURL:  sourceURL,
		watchStop:  make(chan struct{}),
		watchDone:  make(chan struct{}),
	}
	watchStop, watchDone := session.watchStop, session.watchDone
	go safely.Run("video remote HLS watch", func() {
		defer close(watchDone)
		watchRemoteSegments(watchStop, session.directory, session.wake, session.watchState)
	})
	session.restartMu.Lock()
	err = session.launchLocked(0)
	session.restartMu.Unlock()
	if err != nil {
		close(session.watchStop)
		<-session.watchDone
		_ = os.RemoveAll(directory)
		return nil, err
	}
	return session, nil
}

func (r *RemoteHLS) args(startSegment int) []string {
	store := r.store
	profile := r.profile
	args := []string{"-v", "error", "-nostdin", "-y"}
	if store.vaapi {
		args = append(args, "-vaapi_device", store.vaapiDevice)
	}
	if startSegment > 0 {
		args = append(args, "-ss", strconv.Itoa(startSegment*hlsSegmentSeconds))
	}
	args = append(args, "-i", r.sourceURL,
		"-map", "0:v:0", "-map", "0:"+strconv.Itoa(r.audioIndex), "-sn",
	)
	if startSegment > 0 {
		args = append(args, "-output_ts_offset", strconv.Itoa(startSegment*hlsSegmentSeconds))
	}
	if store.vaapi {
		filter := "format=nv12,hwupload"
		if profile.height > 0 {
			filter += ",scale_vaapi=w=" + strconv.Itoa(profile.height*16/9) + ":h=" + strconv.Itoa(profile.height) + ":force_original_aspect_ratio=decrease"
		}
		args = append(args, "-vf", filter, "-c:v", "h264_vaapi", "-qp", "23")
	} else {
		if profile.height > 0 {
			args = append(args, "-vf", "scale=-2:min("+strconv.Itoa(profile.height)+"\\,ih)")
		}
		args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "22")
	}
	if profile.videoBitrate != "" {
		args = append(args, "-maxrate", profile.videoBitrate, "-bufsize", profile.videoBitrate)
	}
	args = append(args,
		"-c:a", "aac", "-ac", "2", "-b:a", profile.audioBitrate,
		"-force_key_frames", "expr:gte(t,n_forced*"+strconv.Itoa(hlsSegmentSeconds)+")",
		"-f", "hls", "-hls_time", strconv.Itoa(hlsSegmentSeconds), "-hls_list_size", "0", "-hls_segment_type", "mpegts",
		"-hls_segment_filename", filepath.Join(r.directory, "seg%05d.ts"),
		"-start_number", strconv.Itoa(startSegment),
		"-hls_flags", "independent_segments+temp_file", filepath.Join(r.directory, "_ffmpeg.m3u8"),
	)
	return args
}

// recordFailureLocked remembers an encoder failure and the earliest time a
// later segment request may launch a fresh encoder. The caller must hold r.mu.
func (r *RemoteHLS) recordFailureLocked(err error) {
	r.failed = err
	r.failures++
	delay := time.Second * time.Duration(1<<min(r.failures, 5))
	r.retryAfter = time.Now().Add(delay)
}

// retryError reports the backoff error for a failed remote encoder.
func remoteRetryError(retryAfter time.Time) error {
	return fmt.Errorf("HLS conversion retry is unavailable until %s", retryAfter.UTC().Format(time.RFC3339))
}

// launchLocked starts one encoder generation. The caller must hold restartMu.
func (r *RemoteHLS) launchLocked(startSegment int) error {
	if err := os.MkdirAll(r.directory, 0o750); err != nil {
		r.mu.Lock()
		r.recordFailureLocked(err)
		r.mu.Unlock()
		return err
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return errors.New("HLS session is closed")
	}
	r.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	command := exec.CommandContext(ctx, r.store.command, r.args(startSegment)...)
	command.WaitDelay = 5 * time.Second
	stderr := &limitedBuffer{remaining: 128 << 10}
	command.Stdout, command.Stderr = io.Discard, stderr

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		cancel()
		return errors.New("HLS session is closed")
	}
	r.generation++
	generation := r.generation
	done := make(chan struct{})
	if err := command.Start(); err != nil {
		// The old generation, if any, was already stopped by the caller.
		r.process, r.cancel, r.done = nil, nil, nil
		r.recordFailureLocked(err)
		r.mu.Unlock()
		cancel()
		return err
	}
	r.process, r.cancel, r.done, r.failed, r.start = command, cancel, done, nil, startSegment
	r.mu.Unlock()

	go safely.Run("video remote HLS encode", func() {
		waitErr := command.Wait()
		ctxErr := ctx.Err()
		r.mu.Lock()
		current := r.generation == generation
		if current {
			r.process = nil
			r.cancel = nil
			if ctxErr != nil {
				waitErr = ctxErr
			} else if waitErr != nil {
				message := strings.TrimSpace(stderr.String())
				if message == "" {
					message = waitErr.Error()
				}
				waitErr = errors.New(message)
			}
			switch {
			case waitErr != nil && !errors.Is(waitErr, context.Canceled):
				r.recordFailureLocked(waitErr)
			case waitErr == nil:
				r.failed, r.failures, r.retryAfter = nil, 0, time.Time{}
			}
		}
		closed := r.closed
		r.mu.Unlock()
		cancel()
		if current && waitErr != nil && !closed && !errors.Is(waitErr, context.Canceled) {
			_ = os.RemoveAll(r.directory)
		}
		close(done)
		r.wake()
	})
	return nil
}

func (r *RemoteHLS) stopProcess(timeout time.Duration) error {
	r.mu.Lock()
	cancel, done := r.cancel, r.done
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done == nil {
		return nil
	}
	if timeout <= 0 {
		timeout = r.store.readyAfter
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return nil
	case <-timer.C:
		return errors.New("previous HLS conversion is still stopping")
	}
}

// EnsureSegment redirects an active encoder to a distant segment, preserving
// the synthetic manifest's absolute timeline. While a failed encoder's retry
// window is open it fails fast instead of respawning the process on every
// segment request.
func (r *RemoteHLS) EnsureSegment(segment int) error {
	if segment < 0 || (r.item.Duration > 0 && float64(segment*hlsSegmentSeconds) >= r.item.Duration+hlsSegmentSeconds) {
		return errors.New("invalid HLS segment")
	}
	if info, err := os.Stat(filepath.Join(r.directory, fmt.Sprintf("seg%05d.ts", segment))); err == nil && info.Size() > 0 {
		return nil
	}
	r.restartMu.Lock()
	defer r.restartMu.Unlock()
	now := time.Now()
	r.mu.Lock()
	closed := r.closed
	failed, retryAfter := r.failed, r.retryAfter
	running := r.process != nil
	start := r.start
	r.mu.Unlock()
	if closed {
		return errors.New("HLS session is closed")
	}
	if failed != nil && now.Before(retryAfter) {
		return remoteRetryError(retryAfter)
	}
	if running {
		highest := highestContiguousSegment(r.directory, start)
		if segment >= start && segment <= highest+10 {
			return nil
		}
	}
	if err := r.stopProcess(r.store.readyAfter); err != nil {
		return err
	}
	// The previous generation may have failed between the check above and
	// stopProcess returning; honor its backoff instead of relaunching.
	r.mu.Lock()
	failed, retryAfter = r.failed, r.retryAfter
	r.mu.Unlock()
	if failed != nil && time.Now().Before(retryAfter) {
		return remoteRetryError(retryAfter)
	}
	return r.launchLocked(segment)
}

// Playlist returns the complete synthetic VOD timeline for this transcode.
func (r *RemoteHLS) Playlist() []byte {
	return transcode.TransportStreamManifest(r.item.Duration, hlsSegmentSeconds)
}

// Open returns one generated segment (or the ffmpeg playlist), waiting briefly
// while the encoder produces it. The caller must close the returned file.
func (r *RemoteHLS) Open(name string) (*os.File, string, error) {
	if name != "index.m3u8" && !hlsSegmentName.MatchString(name) {
		return nil, "", os.ErrNotExist
	}
	path := filepath.Join(r.directory, name)
	deadline := time.Now().Add(r.store.readyAfter)
	for {
		wait := r.waitChannel()
		r.mu.Lock()
		closed := r.closed
		failed := r.failed
		r.mu.Unlock()
		if closed {
			return nil, "", errors.New("HLS session is closed")
		}
		file, err := os.Open(path)
		if err == nil {
			mediaType := "video/mp2t"
			if name == "index.m3u8" {
				mediaType = "application/vnd.apple.mpegurl"
			}
			return file, mediaType, nil
		}
		if failed != nil {
			return nil, "", fmt.Errorf("HLS conversion failed: %w", failed)
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, "", errors.New("HLS segment is not ready")
		}
		timer := time.NewTimer(remaining)
		select {
		case <-wait:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// Close stops the encoder, waits for it to exit, and removes the temporary
// segment directory. It is idempotent.
func (r *RemoteHLS) Close() {
	if r == nil {
		return
	}
	r.restartMu.Lock()
	defer r.restartMu.Unlock()
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	r.mu.Unlock()
	r.wake()
	if r.watchStop != nil {
		close(r.watchStop)
		if r.watchDone != nil {
			<-r.watchDone
		}
	}
	_ = r.stopProcess(r.store.readyAfter)
	_ = os.RemoveAll(r.directory)
}
