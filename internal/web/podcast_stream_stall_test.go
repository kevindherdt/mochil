package web

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mochil/internal/podcast"
)

type zeroStream struct{}

func (zeroStream) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

type testPipeListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newTestPipeListener(conn net.Conn) *testPipeListener {
	listener := &testPipeListener{conns: make(chan net.Conn, 1), closed: make(chan struct{})}
	listener.conns <- conn
	return listener
}

func (l *testPipeListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *testPipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *testPipeListener) Addr() net.Addr { return testPipeAddr{} }

type testPipeAddr struct{}

func (testPipeAddr) Network() string { return "pipe" }
func (testPipeAddr) String() string  { return "pipe" }

// A client that stops reading the relayed podcast body must not pin the handler (and the upstream response) forever.
func TestPodcastMediaStalledClientIsReleased(t *testing.T) {
	previousTimeout, previousRefresh := writeStallTimeout, writeStallRefresh
	writeStallTimeout, writeStallRefresh = 100*time.Millisecond, 10*time.Millisecond
	defer func() { writeStallTimeout, writeStallRefresh = previousTimeout, previousRefresh }()

	state := filepath.Join(t.TempDir(), "podcasts.json")
	data := `{"version":1,"feeds":[{"id":"first","url":"https://example.com/feed","title":"First Show","episodes":[{"id":"episode","feed_id":"first","feed_title":"First Show","title":"One","media_url":"https://example.com/episode.mp3","media_type":"audio/mpeg"}]}]}`
	if err := os.WriteFile(state, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := podcast.Open(state, nil)
	if err != nil {
		t.Fatal(err)
	}
	downloader := podcast.NewDownloader(t.TempDir(), http.DefaultClient, 1<<20)
	defer downloader.Close()

	previousClient := podcastPublicClient
	podcastPublicClient = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"audio/mpeg"}},
			Body:       io.NopCloser(zeroStream{}),
			Request:    request,
		}, nil
	})}
	defer func() { podcastPublicClient = previousClient }()

	m := multiServer{podcasts: store, podcastDownloads: downloader}
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()
	listener := newTestPipeListener(serverConn)
	returned := make(chan struct{})
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.podcastMedia(w, r)
		close(returned)
	})}
	go server.Serve(listener)
	defer server.Close()

	go func() {
		_, _ = io.WriteString(clientConn, "GET /podcast-media/episode HTTP/1.1\r\nHost: test\r\n\r\n")
	}()

	select {
	case <-returned:
	case <-time.After(3 * time.Second):
		_ = clientConn.Close()
		<-returned
		t.Fatal("podcast relay stayed blocked after the client stopped reading")
	}
}

// A downloaded episode streamed through ServeContent needs the same write deadline guard as the relay.
func TestPodcastMediaDownloadedFileStalledClientIsReleased(t *testing.T) {
	previousTimeout, previousRefresh := writeStallTimeout, writeStallRefresh
	writeStallTimeout, writeStallRefresh = 100*time.Millisecond, 10*time.Millisecond
	defer func() { writeStallTimeout, writeStallRefresh = previousTimeout, previousRefresh }()

	root := t.TempDir()
	state := filepath.Join(root, "podcasts.json")
	data := `{"version":1,"feeds":[{"id":"first","url":"https://example.com/feed","title":"First Show","episodes":[{"id":"episode","feed_id":"first","feed_title":"First Show","title":"One","media_url":"https://example.com/episode.mp3","media_type":"audio/mpeg"}]}]}`
	if err := os.WriteFile(state, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := podcast.Open(state, nil)
	if err != nil {
		t.Fatal(err)
	}
	downloader := podcast.NewDownloader(filepath.Join(root, "downloads"), http.DefaultClient, 1<<20)
	defer downloader.Close()
	downloaded := filepath.Join(root, "downloads", "episode.media")
	if err := os.WriteFile(downloaded, []byte(strings.Repeat("a", 1<<20)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, exists := downloader.Path("episode"); !exists {
		t.Fatalf("downloader did not see the seeded file at %s", downloaded)
	}
	m := multiServer{podcasts: store, podcastDownloads: downloader}
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()
	listener := newTestPipeListener(serverConn)
	returned := make(chan struct{})
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.podcastMedia(w, r)
		close(returned)
	})}
	go server.Serve(listener)
	defer server.Close()

	go func() {
		_, _ = io.WriteString(clientConn, "GET /podcast-media/episode HTTP/1.1\r\nHost: test\r\n\r\n")
	}()

	select {
	case <-returned:
	case <-time.After(3 * time.Second):
		_ = clientConn.Close()
		<-returned
		t.Fatal("downloaded podcast stream stayed blocked after the client stopped reading")
	}
}
