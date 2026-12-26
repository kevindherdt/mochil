package jellyfinsource

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"mochil/internal/video"
)

const (
	maximumVersionLabelRunes  = 120
	maximumMediaSourceSources = 50
	itemFields                = "Etag,Overview,ProductionYear,RunTimeTicks,ChildCount,RecursiveItemCount," +
		"RecursiveUnplayedItemCount,UserData,MediaSources,ImageTags,BackdropImageTags"
	// itemDetailFields adds the episode metadata the direct Items/{id} lookup
	// maps onto video.Item (SeriesInfo carries SeriesId/SeriesName, plus the
	// episode coordinates), mirroring the Android standalone client. List
	// responses already carry these as base fields on real Jellyfin servers,
	// while a bridge may omit MediaSources from lists.
	itemDetailFields = itemFields + ",SeriesInfo,ParentIndexNumber,IndexNumber"
	ticksPerSecond   = 10_000_000.0
)

// MediaSourceVersion is one selectable playable version of an item, built from
// the Jellyfin MediaSources (AIOStreams bridges return many streams per item).
type MediaSourceVersion struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// CatalogItem is one movie or episode mapped onto the existing video.Item
// shape plus the fields only the videoView carries.
type CatalogItem struct {
	video.Item
	Year        int
	Overview    string
	ArtworkURL  string
	BackdropURL string
	Progress    *video.Progress
	Favorite    bool
	// Versions lists the item's MediaSources when there is more than one; nil
	// for a single-source item so the client keeps its default behaviour.
	Versions []MediaSourceVersion
}

type CatalogPage struct {
	Items []CatalogItem
	Total int
}

// ShowSeason is one season number resolved from the cached recursive query.
type ShowSeason struct {
	Number     int
	Count      int
	ArtworkURL string
}

// CatalogShow maps one Jellyfin Series onto the videoShowView shape.
type CatalogShow struct {
	Name            string
	SourceName      string
	ItemID          string
	Count           int
	WatchedCount    int
	InProgressCount int
	Seasons         []ShowSeason
	ArtworkURL      string
	BackdropURL     string
	Year            int
	Overview        string
	Favorite        bool
}

type ShowPage struct {
	Shows []CatalogShow
	Total int
}

type userDataDTO struct {
	PlaybackPositionTicks int64 `json:"PlaybackPositionTicks"`
	Played                bool  `json:"Played"`
	IsFavorite            bool  `json:"IsFavorite"`
}

type mediaStreamDTO struct {
	Index                  int    `json:"Index"`
	Type                   string `json:"Type"`
	Codec                  string `json:"Codec"`
	Width                  int    `json:"Width"`
	Height                 int    `json:"Height"`
	Channels               int    `json:"Channels"`
	Language               string `json:"Language"`
	Title                  string `json:"Title"`
	DisplayTitle           string `json:"DisplayTitle"`
	IsDefault              bool   `json:"IsDefault"`
	IsForced               bool   `json:"IsForced"`
	IsTextSubtitleStream   *bool  `json:"IsTextSubtitleStream"`
	DeliveryMethod         string `json:"DeliveryMethod"`
	SupportsExternalStream *bool  `json:"SupportsExternalStream"`
}

type mediaSourceDTO struct {
	ID                  string           `json:"Id"`
	Name                string           `json:"Name"`
	Container           string           `json:"Container"`
	ETag                string           `json:"ETag"`
	RunTimeTicks        int64            `json:"RunTimeTicks"`
	SupportsDirectPlay  bool             `json:"SupportsDirectPlay"`
	SupportsTranscoding bool             `json:"SupportsTranscoding"`
	TranscodingURL      string           `json:"TranscodingUrl"`
	MediaStreams        []mediaStreamDTO `json:"MediaStreams"`
}

type itemDTO struct {
	ID                         string            `json:"Id"`
	Name                       string            `json:"Name"`
	Etag                       string            `json:"Etag"`
	Overview                   string            `json:"Overview"`
	ProductionYear             int               `json:"ProductionYear"`
	RunTimeTicks               int64             `json:"RunTimeTicks"`
	RecursiveItemCount         *int              `json:"RecursiveItemCount"`
	ChildCount                 *int              `json:"ChildCount"`
	RecursiveUnplayedItemCount *int              `json:"RecursiveUnplayedItemCount"`
	UserData                   *userDataDTO      `json:"UserData"`
	MediaSources               []mediaSourceDTO  `json:"MediaSources"`
	ImageTags                  map[string]string `json:"ImageTags"`
	BackdropImageTags          []string          `json:"BackdropImageTags"`
	ImageTag                   string            `json:"ImageTag"`
	ParentIndexNumber          *int              `json:"ParentIndexNumber"`
	IndexNumber                *int              `json:"IndexNumber"`
	SeriesID                   string            `json:"SeriesId"`
	SeriesName                 string            `json:"SeriesName"`
	Type                       string            `json:"Type"`
}

type itemsResponse struct {
	Items            []itemDTO `json:"Items"`
	TotalRecordCount int       `json:"TotalRecordCount"`
}

func (c *Client) authorizedJSON(ctx context.Context, base, deviceID, token, method, pathAndQuery string) ([]byte, error) {
	requestContext, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, method, base+pathAndQuery, nil)
	if err != nil {
		return nil, ErrUpstreamUnreachable
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(deviceID, c.version, token))
	return c.doJSON(request)
}

// recordCatalogueFailure updates the connection state and maps an upstream
// error to a plain application error the web layer can answer with 502/503.
func (s *Service) recordCatalogueFailure(account, connectionID string, err error) error {
	switch {
	case errors.Is(err, ErrUpstreamAuth):
		_ = s.store.SetNeedsReauth(account, connectionID, true)
		// Stop using the rejected token immediately: drop any open HLS
		// playback for this connection without attempting another upstream
		// request with it.
		s.discardConnectionPlaybacks(account, connectionID)
		return ErrReauth
	case errors.Is(err, ErrUpstreamRedirect):
		return ErrRedirect
	case errors.Is(err, ErrAddressBlocked):
		return ErrAddressNotAllowed
	case errors.Is(err, ErrUpstreamUnreachable):
		s.store.SetUnreachable(account, connectionID, true)
		return ErrUnreachable
	default:
		return ErrBadResponse
	}
}

func (s *Service) markCatalogueFailure(account, connectionID string, err error) {
	_ = s.recordCatalogueFailure(account, connectionID, err)
}

func playedFiltersValue(played string) string {
	switch strings.ToLower(strings.TrimSpace(played)) {
	case "unplayed":
		return "IsUnplayed"
	case "played":
		return "IsPlayed"
	default:
		return ""
	}
}

func firstCount(item itemDTO) int {
	for _, field := range []*int{item.RecursiveItemCount, item.ChildCount} {
		if field != nil {
			if *field < 0 {
				return 0
			}
			return *field
		}
	}
	return 0
}

func primaryImageTag(item itemDTO) string {
	if item.ImageTags != nil {
		return strings.TrimSpace(item.ImageTags["Primary"])
	}
	return ""
}

func backdropImageTag(item itemDTO) string {
	if len(item.BackdropImageTags) > 0 {
		return strings.TrimSpace(item.BackdropImageTags[0])
	}
	return strings.TrimSpace(item.ImageTag)
}

func mapCatalogItem(item itemDTO, library Library, seriesID string, episode bool) CatalogItem {
	return mapCatalogItemForSource(item, library, seriesID, episode, "")
}

// mapCatalogItemForSource maps one item using the chosen Jellyfin MediaSource
// when sourceID is set; otherwise it keeps the legacy first-source default.
func mapCatalogItemForSource(item itemDTO, library Library, seriesID string, episode bool, sourceID string) CatalogItem {
	id := strings.TrimSpace(item.ID)
	duration := 0.0
	if item.RunTimeTicks > 0 {
		duration = float64(item.RunTimeTicks) / ticksPerSecond
	}
	var container string
	var videoStreams []video.VideoStream
	var audioStreams []video.AudioStream
	var subtitles []video.SubtitleStream
	if len(item.MediaSources) > 0 {
		source := item.MediaSources[0]
		if sourceID != "" {
			for _, candidate := range item.MediaSources {
				if strings.TrimSpace(candidate.ID) == sourceID {
					source = candidate
					break
				}
			}
		}
		container = strings.TrimSpace(source.Container)
		videoStreams, audioStreams, subtitles = mediaStreamsFor(source)
	}
	revision := strings.TrimSpace(item.Etag)
	if revision == "" {
		revision = id
	}
	mapped := video.Item{
		ID:        id,
		LibraryID: library.ID,
		Title:     item.Name,
		Container: container,
		Duration:  duration,
		Revision:  revision,
		Video:     videoStreams,
		Audio:     audioStreams,
		Subtitles: subtitles,
	}
	if episode {
		mapped.Show = seriesID
		if item.ParentIndexNumber != nil {
			mapped.Season = *item.ParentIndexNumber
		}
		if item.IndexNumber != nil {
			mapped.Episode = *item.IndexNumber
		}
		mapped.EpisodeTitle = item.Name
	}
	catalog := CatalogItem{
		Item:        mapped,
		Year:        item.ProductionYear,
		Overview:    item.Overview,
		ArtworkURL:  posterRoute(library.ID, id, primaryImageTag(item)),
		BackdropURL: backdropRoute(library.ID, id, backdropImageTag(item)),
		Favorite:    item.UserData != nil && item.UserData.IsFavorite,
		Versions:    mediaSourceVersions(item.MediaSources),
	}
	if item.UserData != nil {
		position := float64(item.UserData.PlaybackPositionTicks) / ticksPerSecond
		if position < 0 {
			position = 0
		}
		catalog.Progress = &video.Progress{
			LibraryID: library.ID,
			ItemID:    id,
			Position:  position,
			Duration:  duration,
			Finished:  item.UserData.Played,
		}
	}
	return catalog
}

func mapCatalogShow(item itemDTO, library Library, seasons map[string][]seasonEntry) CatalogShow {
	id := strings.TrimSpace(item.ID)
	count := firstCount(item)
	watched := 0
	if item.RecursiveUnplayedItemCount != nil {
		unplayed := *item.RecursiveUnplayedItemCount
		if unplayed >= 0 && unplayed <= count {
			watched = count - unplayed
		} else if unplayed < 0 {
			watched = 0
		}
	}
	resolved := make([]ShowSeason, 0, len(seasons[id]))
	for _, season := range seasons[id] {
		entry := ShowSeason{Number: season.Number, Count: season.Count}
		if season.ID != "" {
			entry.ArtworkURL = posterRoute(library.ID, season.ID, season.Tag)
		}
		resolved = append(resolved, entry)
	}
	return CatalogShow{
		Name:            item.Name,
		SourceName:      id,
		ItemID:          id,
		Count:           count,
		WatchedCount:    watched,
		InProgressCount: 0,
		Seasons:         resolved,
		ArtworkURL:      posterRoute(library.ID, id, primaryImageTag(item)),
		BackdropURL:     backdropRoute(library.ID, id, backdropImageTag(item)),
		Year:            item.ProductionYear,
		Overview:        item.Overview,
		Favorite:        item.UserData != nil && item.UserData.IsFavorite,
	}
}

func (s *Service) Movies(ctx context.Context, account, libraryID, query, played string, limit, offset int) (CatalogPage, error) {
	connection, library, ok := s.resolveLibrary(account, libraryID)
	if !ok || library.Kind != "movies" {
		return CatalogPage{}, ErrNotFound
	}
	if err := s.ensureUsableConnection(account, connection); err != nil {
		return CatalogPage{}, err
	}
	limit, offset = normalizePage(limit, offset)
	pathAndQuery := itemsPath(connection.JellyfinUserID, library.ViewID, "Movie", strings.TrimSpace(query), played, limit, offset)
	if library.Favorites {
		pathAndQuery = favoriteItemsPath(connection.JellyfinUserID, "Movie", strings.TrimSpace(query), played, limit, offset)
	}
	body, err := s.catalogueJSON(ctx, account, connection.ID, connection.ServerURL, connection.DeviceID, connection.AccessToken,
		http.MethodGet, pathAndQuery)
	if err != nil {
		return CatalogPage{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	var decoded itemsResponse
	if json.Unmarshal(body, &decoded) != nil {
		return CatalogPage{}, ErrBadResponse
	}
	items := make([]CatalogItem, 0, len(decoded.Items))
	for _, item := range decoded.Items {
		if strings.TrimSpace(item.ID) == "" {
			continue
		}
		items = append(items, mapCatalogItem(item, library, "", false))
	}
	return CatalogPage{Items: items, Total: decoded.TotalRecordCount}, nil
}

func (s *Service) Shows(ctx context.Context, account, libraryID, query, played string, limit, offset int) (ShowPage, error) {
	connection, library, ok := s.resolveLibrary(account, libraryID)
	if !ok || library.Kind != "tv" {
		return ShowPage{}, ErrNotFound
	}
	if err := s.ensureUsableConnection(account, connection); err != nil {
		return ShowPage{}, err
	}
	limit, offset = normalizePage(limit, offset)
	pathAndQuery := itemsPath(connection.JellyfinUserID, library.ViewID, "Series", strings.TrimSpace(query), played, limit, offset)
	if library.Favorites {
		pathAndQuery = favoriteItemsPath(connection.JellyfinUserID, "Series", strings.TrimSpace(query), played, limit, offset)
	}
	body, err := s.catalogueJSON(ctx, account, connection.ID, connection.ServerURL, connection.DeviceID, connection.AccessToken,
		http.MethodGet, pathAndQuery)
	if err != nil {
		return ShowPage{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	var decoded itemsResponse
	if json.Unmarshal(body, &decoded) != nil {
		return ShowPage{}, ErrBadResponse
	}
	var seasons map[string][]seasonEntry
	if !library.Favorites {
		resolved, seasonErr := s.seasonsForView(ctx, account, connection, library.ViewID)
		if seasonErr != nil {
			if errors.Is(seasonErr, ErrUpstreamAuth) || errors.Is(seasonErr, ErrUpstreamRedirect) || errors.Is(seasonErr, ErrAddressBlocked) {
				return ShowPage{}, s.recordCatalogueFailure(account, connection.ID, seasonErr)
			}
			s.markCatalogueFailure(account, connection.ID, seasonErr)
		} else {
			seasons = resolved
		}
	}
	shows := make([]CatalogShow, 0, len(decoded.Items))
	for _, item := range decoded.Items {
		if strings.TrimSpace(item.ID) == "" {
			continue
		}
		shows = append(shows, mapCatalogShow(item, library, seasons))
	}
	return ShowPage{Shows: shows, Total: decoded.TotalRecordCount}, nil
}

func (s *Service) Episodes(ctx context.Context, account, libraryID, seriesID string, season *int, query string, limit, offset int) (CatalogPage, error) {
	connection, library, ok := s.resolveLibrary(account, libraryID)
	if !ok || library.Kind != "tv" {
		return CatalogPage{}, ErrNotFound
	}
	if err := s.ensureUsableConnection(account, connection); err != nil {
		return CatalogPage{}, err
	}
	seriesID = strings.TrimSpace(seriesID)
	if !validIdentifier(seriesID) {
		return CatalogPage{Items: []CatalogItem{}}, nil
	}
	limit, offset = normalizePage(limit, offset)
	body, err := s.catalogueJSON(ctx, account, connection.ID, connection.ServerURL, connection.DeviceID, connection.AccessToken,
		http.MethodGet, episodesPath(connection.JellyfinUserID, seriesID, season, limit, offset))
	if err != nil {
		return CatalogPage{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	var decoded itemsResponse
	if json.Unmarshal(body, &decoded) != nil {
		return CatalogPage{}, ErrBadResponse
	}
	loweredQuery := strings.ToLower(strings.TrimSpace(query))
	items := make([]CatalogItem, 0, len(decoded.Items))
	for _, item := range decoded.Items {
		if strings.TrimSpace(item.ID) == "" {
			continue
		}
		if loweredQuery != "" && !strings.Contains(strings.ToLower(item.Name), loweredQuery) {
			continue
		}
		items = append(items, mapCatalogItem(item, library, seriesID, true))
	}
	sort.SliceStable(items, func(i, j int) bool {
		left, right := items[i], items[j]
		if left.Season != right.Season {
			return left.Season < right.Season
		}
		return left.Episode < right.Episode
	})
	return CatalogPage{Items: items, Total: decoded.TotalRecordCount}, nil
}

// Item resolves one item directly from GET /Users/{uid}/Items/{id}. List
// responses from some Jellyfin bridges omit MediaSources even when Fields asks
// for them, so detail pages cannot rely on the list payload for streams or the
// default audio index. Wrong-kind or unknown ids answer ErrNotFound.
func (s *Service) Item(ctx context.Context, account, libraryID, itemID string) (CatalogItem, error) {
	return s.ItemForSource(ctx, account, libraryID, itemID, "")
}

// ItemForSource resolves one item with streams from the chosen Jellyfin
// MediaSource version. An empty sourceID keeps the first-source default.
func (s *Service) ItemForSource(ctx context.Context, account, libraryID, itemID, sourceID string) (CatalogItem, error) {
	connection, library, ok := s.resolveLibrary(account, libraryID)
	if !ok {
		return CatalogItem{}, ErrNotFound
	}
	if err := s.ensureUsableConnection(account, connection); err != nil {
		return CatalogItem{}, err
	}
	itemID = strings.TrimSpace(itemID)
	sourceID = strings.TrimSpace(sourceID)
	if !validIdentifier(itemID) || len(sourceID) > 512 {
		return CatalogItem{}, ErrNotFound
	}
	status, body, err := s.catalogueJSONStatus(ctx, account, connection.ID, connection.ServerURL, connection.DeviceID, connection.AccessToken,
		http.MethodGet, itemPath(connection.JellyfinUserID, itemID))
	if err != nil {
		return CatalogItem{}, s.recordCatalogueFailure(account, connection.ID, err)
	}
	if status == http.StatusNotFound {
		return CatalogItem{}, ErrNotFound
	}
	var decoded itemDTO
	if json.Unmarshal(body, &decoded) != nil {
		return CatalogItem{}, ErrBadResponse
	}
	id := strings.TrimSpace(decoded.ID)
	if id == "" || !strings.EqualFold(id, itemID) {
		return CatalogItem{}, ErrNotFound
	}
	if !itemFitsLibrary(library, decoded.Type) {
		return CatalogItem{}, ErrNotFound
	}
	if sourceID != "" {
		found := false
		for _, source := range decoded.MediaSources {
			if strings.TrimSpace(source.ID) == sourceID {
				found = true
				break
			}
		}
		if !found {
			return CatalogItem{}, ErrNotFound
		}
	}
	episode := library.Kind == "tv"
	seriesID := ""
	if episode {
		seriesID = strings.TrimSpace(decoded.SeriesID)
	}
	return mapCatalogItemForSource(decoded, library, seriesID, episode, sourceID), nil
}
