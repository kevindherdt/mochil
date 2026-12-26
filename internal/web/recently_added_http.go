package web

import (
	"fmt"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"mochil/internal/audio"
	"mochil/internal/catalog"
	"mochil/internal/jellyfinsource"
)

const (
	recentAddedWindow = 30 * 24 * time.Hour
	recentAddedLimit  = 20
)

type recentAddedView struct {
	ID          string `json:"id"`
	LibraryID   string `json:"library_id"`
	LibraryName string `json:"library_name"`
	Kind        string `json:"kind"`
	EntryKind   string `json:"entry_kind"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle"`
	ArtworkURL  string `json:"artwork_url"`
	AddedAt     int64  `json:"added_at"`
	Count       int    `json:"count"`
	ItemID      string `json:"item_id,omitempty"`
}

type recentAddedEntry struct {
	key       string
	view      recentAddedView
	addedAt   time.Time
	count     int
	countNoun string
}

type recentAddedCollector struct {
	now     time.Time
	cutoff  time.Time
	entries map[string]*recentAddedEntry
}

func newRecentAddedCollector(now time.Time) *recentAddedCollector {
	return &recentAddedCollector{now: now, cutoff: now.Add(-recentAddedWindow), entries: map[string]*recentAddedEntry{}}
}

func (c *recentAddedCollector) add(key string, view recentAddedView, addedAt time.Time, countNoun string) {
	if addedAt.Before(c.cutoff) {
		return
	}
	if entry, exists := c.entries[key]; exists {
		entry.count++
		if addedAt.After(entry.addedAt) || (addedAt.Equal(entry.addedAt) && view.ItemID < entry.view.ItemID) {
			entry.view, entry.addedAt, entry.countNoun = view, addedAt, countNoun
		}
		return
	}
	view.ID = key
	c.entries[key] = &recentAddedEntry{key: key, view: view, addedAt: addedAt, count: 1, countNoun: countNoun}
}

func (c *recentAddedCollector) result(limit int) []recentAddedView {
	entries := make([]*recentAddedEntry, 0, len(c.entries))
	for _, entry := range c.entries {
		entry.view.Count = entry.count
		entry.view.AddedAt = entry.addedAt.UTC().UnixMilli()
		if entry.countNoun != "" {
			entry.view.Subtitle = pluralCount(entry.count, entry.countNoun)
		}
		entries = append(entries, entry)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		left, right := entries[i], entries[j]
		if !left.addedAt.Equal(right.addedAt) {
			return left.addedAt.After(right.addedAt)
		}
		if left.view.LibraryName != right.view.LibraryName {
			return left.view.LibraryName < right.view.LibraryName
		}
		if left.view.Title != right.view.Title {
			return catalog.NaturalLess(left.view.Title, right.view.Title)
		}
		return left.key < right.key
	})
	if len(entries) > limit {
		entries = entries[:limit]
	}
	out := make([]recentAddedView, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entry.view)
	}
	return out
}

func pluralCount(count int, singular string) string {
	if count == 1 {
		return "1 " + singular
	}
	return fmt.Sprintf("%d %ss", count, singular)
}

func (m *multiServer) apiRecentlyAdded(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if m.added == nil {
		writeJSON(w, http.StatusOK, []recentAddedView{})
		return
	}
	collector := newRecentAddedCollector(m.added.Now())
	for _, library := range m.libraries {
		// Jellyfin-backed libraries are intentionally left out: their catalogs
		// change on the server and have no local scan to remember a first sight.
		if library.ID == "" || jellyfinsource.IsLibraryID(library.ID) {
			continue
		}
		switch {
		case library.Video != nil:
			m.collectRecentVideo(collector, library)
		case library.Audio != nil:
			m.collectRecentAudio(collector, library)
		case library.Store != nil:
			m.collectRecentBooks(collector, library)
		}
	}
	writeJSON(w, http.StatusOK, collector.result(recentAddedLimit))
}

func (m *multiServer) collectRecentBooks(collector *recentAddedCollector, library Library) {
	times := m.added.Times(library.ID)
	if len(times) == 0 {
		return
	}
	for _, book := range library.Store.Books() {
		addedAt, ok := times[book.Path]
		if !ok {
			continue
		}
		view := recentAddedView{
			LibraryID:   library.ID,
			LibraryName: library.Name,
			Kind:        library.Kind,
			ArtworkURL:  m.bookView(library, book).CoverURL,
			ItemID:      book.ID,
		}
		subtitle := strings.Join(book.Authors, ", ")
		if subtitle == "" {
			subtitle = "Unknown author"
		}
		view.Subtitle = subtitle
		series := strings.TrimSpace(book.Series)
		if series != "" && !strings.EqualFold(series, strings.TrimSpace(book.Title)) {
			author := ""
			if len(book.AuthorSort) > 0 {
				author = book.AuthorSort[0]
			} else if len(book.Authors) > 0 {
				author = book.Authors[0]
			}
			view.EntryKind = "series"
			view.Title = series
			key := library.ID + "|series:" + strings.ToLower(series) + "|" + strings.ToLower(strings.TrimSpace(author))
			collector.add(key, view, addedAt, "")
			continue
		}
		view.EntryKind = "book"
		view.Title = book.Title
		collector.add(library.ID+"|book:"+book.ID, view, addedAt, "")
	}
}

func (m *multiServer) collectRecentAudio(collector *recentAddedCollector, library Library) {
	if strings.EqualFold(strings.TrimSpace(library.Kind), "podcasts") {
		m.collectRecentPodcasts(collector, library)
		return
	}
	times := m.added.Times(library.ID)
	if len(times) == 0 {
		return
	}
	items, _ := library.Audio.Snapshot()
	for _, item := range items {
		addedAt, ok := times[item.Path]
		if !ok {
			continue
		}
		view := recentAddedView{
			LibraryID:   library.ID,
			LibraryName: library.Name,
			Kind:        library.Kind,
			ArtworkURL:  audioArtworkURL(library.ID, item, audio.ArtworkCard),
			ItemID:      item.ID,
		}
		if strings.EqualFold(strings.TrimSpace(library.Kind), "music") {
			m.addRecentMusicItem(collector, library.ID, view, item, addedAt)
			continue
		}
		m.addRecentAudiobookItem(collector, library.ID, view, item, addedAt)
	}
}

func (m *multiServer) addRecentMusicItem(collector *recentAddedCollector, libraryID string, view recentAddedView, item audio.Item, addedAt time.Time) {
	album, artist := androidAudioGroupIdentity(item, "albums")
	if strings.TrimSpace(album) != "" {
		view.EntryKind = "album"
		view.Title = album
		view.Subtitle = artist
		if view.Subtitle == "" {
			view.Subtitle = "Unknown artist"
		}
		collector.add(libraryID+"|album:"+audioGroupItemID(libraryID, "albums", item), view, addedAt, "")
		return
	}
	view.EntryKind = "track"
	view.Title = item.Title
	view.Subtitle = firstNonEmptyText(item.Artist, item.AlbumArtist, "Unknown artist")
	collector.add(libraryID+"|track:"+item.ID, view, addedAt, "")
}

func (m *multiServer) addRecentAudiobookItem(collector *recentAddedCollector, libraryID string, view recentAddedView, item audio.Item, addedAt time.Time) {
	artist := firstNonEmptyText(item.Artist, item.AlbumArtist)
	subtitle := artist
	if subtitle == "" {
		subtitle = "Audiobook"
	}
	view.Subtitle = subtitle
	series := strings.TrimSpace(item.Series)
	album := strings.TrimSpace(item.Album)
	switch {
	case series != "":
		view.EntryKind = "series"
		view.Title = series
		collector.add(libraryID+"|series:"+strings.ToLower(series)+"|"+strings.ToLower(artist), view, addedAt, "")
	case album != "":
		view.EntryKind = "audiobook"
		view.Title = album
		collector.add(libraryID+"|audiobook:"+strings.ToLower(album)+"|"+strings.ToLower(artist), view, addedAt, "")
	default:
		parent := path.Dir(strings.TrimSpace(item.Path))
		if parent != "" && parent != "." && parent != "/" {
			view.EntryKind = "audiobook"
			view.Title = path.Base(parent)
			collector.add(libraryID+"|folder:"+strings.ToLower(parent), view, addedAt, "")
			return
		}
		view.EntryKind = "audiobook"
		view.Title = item.Title
		collector.add(libraryID+"|audio:"+item.ID, view, addedAt, "")
	}
}

func (m *multiServer) collectRecentVideo(collector *recentAddedCollector, library Library) {
	times := m.added.Times(library.ID)
	if len(times) == 0 {
		return
	}
	items := library.Video.Items()
	canonicalShows := map[string]videoShowIdentity{}
	for _, item := range items {
		show := strings.TrimSpace(item.Show)
		if show == "" {
			continue
		}
		key := strings.ToLower(show)
		if _, exists := canonicalShows[key]; !exists {
			canonicalShows[key] = videoShowIdentity{id: item.ID, revision: item.Revision}
		}
	}
	for _, item := range items {
		addedAt, ok := times[item.Path]
		if !ok {
			continue
		}
		show := strings.TrimSpace(item.Show)
		if show != "" {
			identity := canonicalShows[strings.ToLower(show)]
			displayShow, artwork := show, "/api/video-artwork/"+url.PathEscape(library.ID)+"/"+url.PathEscape(identity.id)+"?scope=show&v="+url.QueryEscape(identity.revision)
			if m.videoMetadata != nil {
				if override, exists := m.videoMetadata.GetShow(library.ID, show); exists {
					if override.Title != "" {
						displayShow = override.Title
					}
					if override.ArtworkURL != "" {
						artwork = "/api/video-show-metadata-artwork/" + url.PathEscape(library.ID) + "?show=" + url.QueryEscape(show)
					}
				}
			}
			view := recentAddedView{
				LibraryID:   library.ID,
				LibraryName: library.Name,
				Kind:        library.Kind,
				EntryKind:   "show",
				Title:       displayShow,
				ArtworkURL:  artwork,
				ItemID:      identity.id,
			}
			collector.add(library.ID+"|show:"+strings.ToLower(show), view, addedAt, "new episode")
			continue
		}
		itemView := m.videoView("", library, item)
		entryKind := "video"
		if strings.EqualFold(strings.TrimSpace(library.Kind), "movies") {
			entryKind = "movie"
		}
		subtitle := "Video"
		if itemView.Year > 0 {
			subtitle = fmt.Sprintf("%d", itemView.Year)
		} else if entryKind == "movie" {
			subtitle = "Movie"
		}
		view := recentAddedView{
			LibraryID:   library.ID,
			LibraryName: library.Name,
			Kind:        library.Kind,
			EntryKind:   entryKind,
			Title:       itemView.Title,
			Subtitle:    subtitle,
			ArtworkURL:  itemView.ArtworkURL,
			ItemID:      item.ID,
		}
		collector.add(library.ID+"|item:"+item.ID, view, addedAt, "")
	}
}

type videoShowIdentity struct {
	id       string
	revision string
}

func firstNonEmptyText(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
