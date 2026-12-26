package web

import "testing"

// The SPA ships `img-src 'self' data: blob:` (csp.go), so a match list that hands the browser a raw
// image.tmdb.org URL renders a broken poster with no error the person can see. Kevin hit exactly that: "The movies
// and anime and tv series media doesnt show cover anymore on the build".
func TestPortraitProxyURLRewritesTMDBStillsOnly(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "tmdb poster becomes the server proxy",
			in:   "https://image.tmdb.org/t/p/w342/pB8BM7pdSp6B6Ih7QZ4DrQ3PmJK.jpg",
			want: "/api/tmdb-portrait?path=/pB8BM7pdSp6B6Ih7QZ4DrQ3PmJK.jpg",
		},
		{
			name: "original-size poster keeps its path",
			in:   "https://image.tmdb.org/t/p/original/abc123.jpg",
			want: "/api/tmdb-portrait?path=/abc123.jpg",
		},
		{
			name: "already-proxied path is left alone",
			in:   "/api/video-metadata-artwork/movies/abc",
			want: "/api/video-metadata-artwork/movies/abc",
		},
		{
			name: "an unrelated provider keeps its absolute URL",
			in:   "https://covers.openlibrary.org/b/id/1234-M.jpg",
			want: "https://covers.openlibrary.org/b/id/1234-M.jpg",
		},
		{
			name: "empty stays empty",
			in:   "",
			want: "",
		},
		{
			// A TMDB host without a filename would make the proxy fetch a directory; leave it untouched so the
			// failure is visible rather than being rewritten into a 502.
			name: "tmdb url with no path segment is not rewritten",
			in:   "https://image.tmdb.org/t/p/",
			want: "https://image.tmdb.org/t/p/",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := portraitProxyURL(c.in); got != c.want {
				t.Fatalf("portraitProxyURL(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}
