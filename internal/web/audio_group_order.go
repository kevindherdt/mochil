package web

import (
	"sort"
	"strings"
	"sync"

	"mochil/internal/audio"
	"mochil/internal/catalog"
)

// A map's iteration order must not reorder equal-named editions between requests.
func sortAudioGroups(groups []androidAudioGroup) {
	if len(groups) < 2 {
		return
	}
	keys := make([]string, len(groups))
	for i := range groups {
		keys[i] = catalog.SortKey(groups[i].Name)
	}
	sort.Sort(audioGroupSorter{groups, keys})
}

type audioGroupSorter struct {
	groups []androidAudioGroup
	keys   []string
}

func (s audioGroupSorter) Len() int { return len(s.groups) }
func (s audioGroupSorter) Swap(i, j int) {
	s.groups[i], s.groups[j] = s.groups[j], s.groups[i]
	s.keys[i], s.keys[j] = s.keys[j], s.keys[i]
}
func (s audioGroupSorter) Less(i, j int) bool {
	if catalog.NaturalKeyLess(s.keys[i], s.keys[j]) {
		return true
	}
	if catalog.NaturalKeyLess(s.keys[j], s.keys[i]) {
		return false
	}
	return s.groups[i].ID < s.groups[j].ID
}

// audioGroupProjection is one grouped, sorted and search-indexed view of an
// audio library. Groups and their lowercase search texts are built once per
// catalogue state, so each request only filters the projected slice.
type audioGroupProjection struct {
	groups []androidAudioGroup
	search [][]string
}

// filter selects complete groups whose contributor or final display text
// contains query. query is already lowercased and trimmed by the caller.
func (p *audioGroupProjection) filter(query string) []androidAudioGroup {
	if query == "" {
		out := make([]androidAudioGroup, len(p.groups))
		copy(out, p.groups)
		return out
	}
	out := make([]androidAudioGroup, 0)
	for index, group := range p.groups {
		for _, text := range p.search[index] {
			if strings.Contains(text, query) {
				out = append(out, group)
				break
			}
		}
	}
	return out
}

func buildAudioGroupProjection(items []audio.Item, libraryID, groupType string) *audioGroupProjection {
	type builder struct {
		group  androidAudioGroup
		search []string
	}
	groups := make(map[string]*builder)
	for _, item := range items {
		name, subtitle := androidAudioGroupIdentity(item, groupType)
		if name == "" {
			continue
		}
		key := audioGroupItemID(libraryID, groupType, item)
		entry := groups[key]
		if entry == nil {
			entry = &builder{group: androidAudioGroup{ID: key, Name: name, Subtitle: subtitle, ArtworkItemID: item.ID, ArtworkLibraryID: libraryID}}
			groups[key] = entry
		} else if groupType == "albums" && !strings.EqualFold(entry.group.Subtitle, subtitle) {
			entry.group.Subtitle = "Various artists"
		}
		entry.group.Count++
		// Search selects complete groups, never a subset of their tracks. Keep
		// contributor matches as well as the final displayed compilation label.
		entry.search = append(entry.search, strings.ToLower(name+" "+subtitle))
	}
	out := make([]androidAudioGroup, 0, len(groups))
	for _, entry := range groups {
		entry.search = append(entry.search, strings.ToLower(entry.group.Name+" "+entry.group.Subtitle))
		out = append(out, entry.group)
	}
	sortAudioGroups(out)
	search := make([][]string, len(out))
	for index, group := range out {
		search[index] = groups[group.ID].search
	}
	return &audioGroupProjection{groups: out, search: search}
}

// audioGroupItemFields is the subset of an item that determines its group,
// identity and artwork. Matching these fields is equivalent to matching the
// audio store version: any scan that changes the projection changes at least
// one of them.
type audioGroupItemFields struct {
	id          string
	path        string
	album       string
	artist      string
	albumArtist string
	series      string
}

func audioGroupItemFieldsFor(items []audio.Item) []audioGroupItemFields {
	fields := make([]audioGroupItemFields, len(items))
	for index := range items {
		item := &items[index]
		fields[index] = audioGroupItemFields{
			id:          item.ID,
			path:        item.Path,
			album:       item.Album,
			artist:      item.Artist,
			albumArtist: item.AlbumArtist,
			series:      item.Series,
		}
	}
	return fields
}

func (f *audioGroupItemFields) matches(item *audio.Item) bool {
	return f.id == item.ID && f.path == item.Path && f.album == item.Album &&
		f.artist == item.Artist && f.albumArtist == item.AlbumArtist && f.series == item.Series
}

type audioGroupProjectionKey struct {
	libraryID string
	groupType string
}

type audioGroupProjectionEntry struct {
	fields     []audioGroupItemFields
	projection *audioGroupProjection
}

func (e *audioGroupProjectionEntry) matches(items []audio.Item) bool {
	if len(e.fields) != len(items) {
		return false
	}
	for index := range items {
		if !e.fields[index].matches(&items[index]) {
			return false
		}
	}
	return true
}

type audioGroupProjectionCache struct {
	mu      sync.RWMutex
	entries map[audioGroupProjectionKey]*audioGroupProjectionEntry
}

var audioGroupProjections audioGroupProjectionCache

// get returns the cached projection when the supplied items still describe the
// same grouping inputs, rebuilding only after a scan changes them. Published
// entries are immutable, so readers can filter after dropping the lock.
func (c *audioGroupProjectionCache) get(items []audio.Item, libraryID, groupType string) *audioGroupProjection {
	key := audioGroupProjectionKey{libraryID: libraryID, groupType: groupType}
	c.mu.RLock()
	entry := c.entries[key]
	if entry != nil && entry.matches(items) {
		projection := entry.projection
		c.mu.RUnlock()
		return projection
	}
	c.mu.RUnlock()

	fields := audioGroupItemFieldsFor(items)
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry = c.entries[key]; entry == nil || !entry.matches(items) {
		if c.entries == nil {
			c.entries = make(map[audioGroupProjectionKey]*audioGroupProjectionEntry)
		}
		entry = &audioGroupProjectionEntry{fields: fields, projection: buildAudioGroupProjection(items, libraryID, groupType)}
		c.entries[key] = entry
	}
	return entry.projection
}
