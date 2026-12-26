package web

import (
	"net/url"
	"path"
	"strings"

	"mochil/internal/added"
	"mochil/internal/audio"
	"mochil/internal/jellyfinsource"
	"mochil/internal/podcast"
)

const podcastRemoteScopePrefix = "podcast-feeds:"

func podcastRemoteScope(libraryID string) string {
	return podcastRemoteScopePrefix + libraryID
}

func podcastEpisodeKey(id string) string {
	return "podcast:" + id
}

// observePodcastEpisodes records RSS episode first-seen dates separately from
// local audio files in the same podcast library. The first observation seeds
// from each episode's publish date, matching how a first filesystem scan seeds
// from file dates, so subscribing to an old feed does not make its archive new.
func (m *multiServer) observePodcastEpisodes() {
	if m.added == nil || m.podcasts == nil {
		return
	}
	feeds := m.podcasts.Feeds()
	for _, library := range m.libraries {
		if !strings.EqualFold(strings.TrimSpace(library.Kind), "podcasts") || jellyfinsource.IsLibraryID(library.ID) {
			continue
		}
		observations := make([]added.Observation, 0)
		for _, feed := range feeds {
			for _, episode := range feed.Episodes {
				modified := episode.Published
				if modified.IsZero() {
					modified = feed.Updated
				}
				observations = append(observations, added.Observation{
					Path:        podcastEpisodeKey(episode.ID),
					Modified:    modified,
					NoMoveMatch: true,
				})
			}
		}
		scope := podcastRemoteScope(library.ID)
		if len(observations) == 0 && !m.added.Known(scope) {
			continue
		}
		_ = m.added.Observe(scope, observations)
	}
}

func (m *multiServer) collectRecentPodcasts(collector *recentAddedCollector, library Library) {
	localTimes := m.added.Times(library.ID)
	remoteTimes := m.added.Times(podcastRemoteScope(library.ID))
	var localItems []audio.Item
	if library.Audio != nil {
		localItems, _ = library.Audio.Snapshot()
	}
	var remoteEpisodes []podcast.Episode
	if m.podcasts != nil {
		remoteEpisodes, _ = m.podcasts.EpisodesSnapshot()
	}
	matchedLocal := matchLocalPodcastEpisodes(localItems, remoteEpisodes)
	matchedLocalIDs := make(map[string]bool, len(matchedLocal))
	for _, item := range matchedLocal {
		matchedLocalIDs[item.ID] = true
	}
	for _, episode := range remoteEpisodes {
		addedAt, ok := remoteTimes[podcastEpisodeKey(episode.ID)]
		if !ok {
			if local, matched := matchedLocal[episode.ID]; matched {
				addedAt, ok = localTimes[local.Path]
			}
		}
		if !ok {
			continue
		}
		show := strings.TrimSpace(episode.FeedTitle)
		if show == "" {
			if feed, exists := m.podcasts.Feed(episode.FeedID); exists {
				show = strings.TrimSpace(feed.Title)
			}
		}
		if show == "" {
			show = "Podcast"
		}
		artwork := ""
		if m.podcasts != nil {
			if feed, exists := m.podcasts.Feed(episode.FeedID); exists && strings.TrimSpace(feed.ArtworkURL) != "" {
				artwork = "/api/podcast-artwork/feed/" + url.PathEscape(feed.ID)
			}
		}
		if artwork == "" && strings.TrimSpace(episode.ArtworkURL) != "" {
			artwork = "/api/podcast-artwork/" + url.PathEscape(episode.ID)
		}
		if artwork == "" && library.Audio != nil {
			if local, matched := matchedLocal[episode.ID]; matched {
				artwork = audioArtworkURL(library.ID, local, audio.ArtworkCard)
			}
		}
		key := library.ID + "|podcast-feed:" + episode.FeedID
		if episode.FeedID == "" {
			key = library.ID + "|podcast-show:" + strings.ToLower(show)
		}
		collector.add(key, recentAddedView{
			LibraryID:   library.ID,
			LibraryName: library.Name,
			Kind:        library.Kind,
			EntryKind:   "podcast",
			Title:       show,
			ArtworkURL:  artwork,
			ItemID:      episode.ID,
		}, addedAt, "new episode")
	}
	for _, item := range localItems {
		if matchedLocalIDs[item.ID] {
			continue
		}
		addedAt, ok := localTimes[item.Path]
		if !ok {
			continue
		}
		show := strings.TrimSpace(item.Album)
		if show == "" {
			show = strings.TrimSpace(item.Artist)
		}
		if show == "" {
			if parent := path.Dir(strings.TrimSpace(item.Path)); parent != "" && parent != "." && parent != "/" {
				show = path.Base(parent)
			}
		}
		if show == "" {
			show = library.Name
		}
		collector.add(library.ID+"|local-podcast:"+strings.ToLower(show), recentAddedView{
			LibraryID:   library.ID,
			LibraryName: library.Name,
			Kind:        library.Kind,
			EntryKind:   "podcast",
			Title:       show,
			ArtworkURL:  audioArtworkURL(library.ID, item, audio.ArtworkCard),
			ItemID:      item.ID,
		}, addedAt, "new episode")
	}
}
