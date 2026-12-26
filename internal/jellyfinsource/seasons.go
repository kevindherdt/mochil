package jellyfinsource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	seasonFields         = "SeriesId,IndexNumber"
	seasonCacheTTL       = 60 * time.Second
	maximumCachedSeasons = 2500
)

type seasonDTO struct {
	ID                 string            `json:"Id"`
	SeriesID           string            `json:"SeriesId"`
	IndexNumber        *int              `json:"IndexNumber"`
	RecursiveItemCount *int              `json:"RecursiveItemCount"`
	ChildCount         *int              `json:"ChildCount"`
	ImageTags          map[string]string `json:"ImageTags"`
}

type seasonsResponse struct {
	Items []seasonDTO `json:"Items"`
}

type seasonEntry struct {
	Number int
	Count  int
	ID     string
	Tag    string
}

type seasonCacheEntry struct {
	expires time.Time
	seasons map[string][]seasonEntry
}

type seasonFlight struct {
	done    chan struct{}
	seasons map[string][]seasonEntry
	err     error
}

func (s *Service) seasonsForView(ctx context.Context, account string, connection Connection, viewID string) (map[string][]seasonEntry, error) {
	key := connection.ID + "\x00" + viewID
	now := s.now()
	s.seasonMu.Lock()
	if cached, ok := s.seasonCache[key]; ok && now.Before(cached.expires) {
		s.seasonMu.Unlock()
		return cached.seasons, nil
	}
	if flight, ok := s.seasonInflight[key]; ok {
		s.seasonMu.Unlock()
		select {
		case <-flight.done:
			return flight.seasons, flight.err
		case <-ctx.Done():
			return nil, ErrUpstreamUnreachable
		}
	}
	flight := &seasonFlight{done: make(chan struct{})}
	s.seasonInflight[key] = flight
	s.seasonMu.Unlock()

	seasons, err := s.fetchSeasons(ctx, account, connection, viewID)

	s.seasonMu.Lock()
	if err == nil {
		s.seasonCache[key] = seasonCacheEntry{expires: s.now().Add(seasonCacheTTL), seasons: seasons}
	}
	flight.seasons, flight.err = seasons, err
	if s.seasonInflight[key] == flight {
		delete(s.seasonInflight, key)
	}
	close(flight.done)
	s.seasonMu.Unlock()
	return seasons, err
}

func (s *Service) fetchSeasons(ctx context.Context, account string, connection Connection, viewID string) (map[string][]seasonEntry, error) {
	pathQuery := "/Users/" + url.PathEscape(connection.JellyfinUserID) +
		"/Items?ParentId=" + url.QueryEscape(viewID) +
		"&IncludeItemTypes=Season&Recursive=true&Fields=" + seasonFields +
		"&Limit=" + strconv.Itoa(maximumCachedSeasons)
	body, err := s.catalogueJSON(ctx, account, connection.ID, connection.ServerURL, connection.DeviceID, connection.AccessToken,
		http.MethodGet, pathQuery)
	if err != nil {
		return nil, err
	}
	var decoded seasonsResponse
	if json.Unmarshal(body, &decoded) != nil {
		return nil, ErrUpstreamResponse
	}
	seasons := map[string][]seasonEntry{}
	seen := map[string]map[int]bool{}
	total := 0
	for _, item := range decoded.Items {
		if total >= maximumCachedSeasons {
			break
		}
		seriesID := strings.TrimSpace(item.SeriesID)
		if !validIdentifier(seriesID) || item.IndexNumber == nil {
			continue
		}
		if seen[seriesID] == nil {
			seen[seriesID] = map[int]bool{}
		}
		if seen[seriesID][*item.IndexNumber] {
			continue
		}
		seen[seriesID][*item.IndexNumber] = true
		id := strings.TrimSpace(item.ID)
		if !validIdentifier(id) {
			id = ""
		}
		tag := ""
		if item.ImageTags != nil {
			tag = strings.TrimSpace(item.ImageTags["Primary"])
		}
		count := 0
		for _, field := range []*int{item.RecursiveItemCount, item.ChildCount} {
			if field != nil {
				if *field > 0 {
					count = *field
				}
				break
			}
		}
		seasons[seriesID] = append(seasons[seriesID], seasonEntry{
			Number: *item.IndexNumber,
			Count:  count,
			ID:     id,
			Tag:    tag,
		})
		total++
	}
	for seriesID := range seasons {
		sort.SliceStable(seasons[seriesID], func(i, j int) bool {
			return seasons[seriesID][i].Number < seasons[seriesID][j].Number
		})
	}
	return seasons, nil
}
