package web

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"opdshelf/internal/musicnames"
)

// hermesMusicNames shows how the files of one album would be named from their tags. It only reads: no file is renamed
// or moved, and nothing is stored. (Applying names is a separate, deliberate step that would also have to carry each
// track's history, playlists and favourites over to its new id, because a track's id comes from its path.)
func (m *multiServer) hermesMusicNames(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	library, ok := m.library(r.URL.Query().Get("library"))
	groupID := strings.TrimSpace(r.URL.Query().Get("group_id"))
	if !ok || library.Audio == nil || library.Kind != "music" || len(groupID) != 32 || library.SourcePath == "" {
		http.NotFound(w, r)
		return
	}
	items := audioGroupItems(library, "albums", "", "", groupID)
	if len(items) == 0 {
		http.NotFound(w, r)
		return
	}
	sortAudioGroupItems(items, "albums")
	tracks := make([]musicnames.Track, len(items))
	for i, item := range items {
		tracks[i] = musicnames.Track{ID: item.ID, Path: item.Path, Title: item.Title, Artist: item.Artist, AlbumArtist: item.AlbumArtist, Album: item.Album, Track: item.Track, Disc: item.Disc}
	}
	taken := func(relative string) bool {
		_, err := os.Lstat(filepath.Join(library.SourcePath, filepath.FromSlash(relative)))
		return err == nil
	}
	proposals := musicnames.Propose(tracks, taken)
	counts := map[string]int{}
	for _, proposal := range proposals {
		counts[proposal.Status]++
	}
	name, _ := androidAudioGroupIdentity(items[0], "albums")
	writeJSON(w, http.StatusOK, map[string]any{"album": name, "tracks": proposals, "change": counts["change"], "same": counts["same"], "problem": counts["problem"]})
}
