package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mochil/internal/jellyfinsource"
	"mochil/internal/video"
)

const (
	integrationMovieCount  = 300
	integrationSeriesCount = 50
	integrationSeasonsEach = 2
	integrationEpisodes    = 4
	integrationRuntimeSecs = 5400
)

type integrationUserData struct {
	PlaybackPositionTicks int64 `json:"PlaybackPositionTicks"`
	Played                bool  `json:"Played"`
}

type integrationStream struct {
	Index                int    `json:"Index"`
	Type                 string `json:"Type"`
	Codec                string `json:"Codec,omitempty"`
	Width                int    `json:"Width,omitempty"`
	Height               int    `json:"Height,omitempty"`
	Channels             int    `json:"Channels,omitempty"`
	Language             string `json:"Language,omitempty"`
	Title                string `json:"Title,omitempty"`
	DisplayTitle         string `json:"DisplayTitle,omitempty"`
	IsDefault            bool   `json:"IsDefault,omitempty"`
	IsForced             bool   `json:"IsForced,omitempty"`
	IsTextSubtitleStream *bool  `json:"IsTextSubtitleStream,omitempty"`
}

type integrationMediaSource struct {
	ID           string              `json:"Id"`
	Container    string              `json:"Container"`
	MediaStreams []integrationStream `json:"MediaStreams"`
}

type integrationItem struct {
	ID                         string                   `json:"Id"`
	Name                       string                   `json:"Name"`
	Etag                       string                   `json:"Etag,omitempty"`
	Overview                   string                   `json:"Overview,omitempty"`
	ProductionYear             int                      `json:"ProductionYear,omitempty"`
	RunTimeTicks               int64                    `json:"RunTimeTicks,omitempty"`
	Type                       string                   `json:"Type,omitempty"`
	SeriesID                   string                   `json:"SeriesId,omitempty"`
	SeriesName                 string                   `json:"SeriesName,omitempty"`
	ParentIndexNumber          *int                     `json:"ParentIndexNumber,omitempty"`
	IndexNumber                *int                     `json:"IndexNumber,omitempty"`
	RecursiveItemCount         *int                     `json:"RecursiveItemCount,omitempty"`
	ChildCount                 *int                     `json:"ChildCount,omitempty"`
	RecursiveUnplayedItemCount *int                     `json:"RecursiveUnplayedItemCount,omitempty"`
	UserData                   *integrationUserData     `json:"UserData,omitempty"`
	MediaSources               []integrationMediaSource `json:"MediaSources,omitempty"`
	ImageTags                  map[string]string        `json:"ImageTags,omitempty"`
	BackdropImageTags          []string                 `json:"BackdropImageTags,omitempty"`
}

type integrationRequest struct {
	Kind   string
	Method string
	Path   string
	Query  url.Values
	Header http.Header
	Body   string
}

type integrationJellyfin struct {
	mu             sync.Mutex
	server         *httptest.Server
	userID         string
	userName       string
	username       string
	password       string
	token          string
	views          []map[string]any
	items          map[string]*integrationItem
	movieIDs       []string
	seriesIDs      []string
	seasonIDs      []string
	episodeIDs     []string
	requests       []integrationRequest
	delays         map[string]time.Duration
	statuses       map[string]int
	redirectTo     string
	resumeOverride map[string][]integrationItem
	sessionSeq     int
}

func integrationIntPtr(value int) *int       { return &value }
func integrationTicks(seconds float64) int64 { return int64(seconds * 10_000_000) }

func integrationMediaSources(itemID string) []integrationMediaSource {
	text := true
	image := false
	return []integrationMediaSource{{
		ID:        "ms-" + itemID,
		Container: "mp4",
		MediaStreams: []integrationStream{
			{Index: 0, Type: "Video", Codec: "h264", Width: 1920, Height: 1080},
			{Index: 1, Type: "Audio", Codec: "aac", Channels: 2, Language: "eng", DisplayTitle: "English 2.0", IsDefault: true},
			{Index: 2, Type: "Subtitle", Codec: "srt", Language: "eng", Title: "English", IsDefault: true, IsTextSubtitleStream: &text},
			{Index: 3, Type: "Subtitle", Codec: "pgssub", Language: "eng", IsTextSubtitleStream: &image},
		},
	}}
}

func newIntegrationJellyfin(t *testing.T) *integrationJellyfin {
	t.Helper()
	fake := &integrationJellyfin{
		userID:         "jf-user-big",
		userName:       "Alice",
		username:       "alice",
		password:       "integration-password",
		token:          "integration-secret-token",
		items:          map[string]*integrationItem{},
		delays:         map[string]time.Duration{},
		statuses:       map[string]int{},
		resumeOverride: map[string][]integrationItem{},
		views: []map[string]any{
			{"Id": "view-movies", "Name": "Movies", "CollectionType": "movies", "RecursiveItemCount": integrationMovieCount},
			{"Id": "view-tv", "Name": "TV Shows", "CollectionType": "tvshows", "RecursiveItemCount": integrationSeriesCount},
			{"Id": "view-music", "Name": "Music", "CollectionType": "music"},
			{"Id": "view-boxsets", "Name": "Collections", "CollectionType": "boxsets", "ChildCount": 4},
		},
	}
	for index := 1; index <= integrationMovieCount; index++ {
		id := fmt.Sprintf("movie-%03d", index)
		name := fmt.Sprintf("Movie %03d", index)
		fake.items[id] = &integrationItem{
			ID: id, Name: name, Etag: "etag-" + id, Overview: name + " overview",
			ProductionYear: 2000 + index%25, RunTimeTicks: integrationTicks(integrationRuntimeSecs), Type: "Movie",
			MediaSources:      integrationMediaSources(id),
			ImageTags:         map[string]string{"Primary": "primary-" + id},
			BackdropImageTags: []string{"backdrop-" + id},
			UserData:          &integrationUserData{},
		}
		fake.movieIDs = append(fake.movieIDs, id)
	}
	for seriesIndex := 1; seriesIndex <= integrationSeriesCount; seriesIndex++ {
		seriesID := fmt.Sprintf("series-%02d", seriesIndex)
		seriesName := fmt.Sprintf("Show %02d", seriesIndex)
		episodeCount := integrationSeasonsEach * integrationEpisodes
		unplayed := 3
		fake.items[seriesID] = &integrationItem{
			ID: seriesID, Name: seriesName, Etag: "etag-" + seriesID, Overview: seriesName + " overview",
			ProductionYear: 2010 + seriesIndex%10, Type: "Series",
			RecursiveItemCount: integrationIntPtr(episodeCount), ChildCount: integrationIntPtr(99),
			RecursiveUnplayedItemCount: integrationIntPtr(unplayed),
			ImageTags:                  map[string]string{"Primary": "primary-" + seriesID},
			BackdropImageTags:          []string{"backdrop-" + seriesID},
		}
		fake.seriesIDs = append(fake.seriesIDs, seriesID)
		for season := 1; season <= integrationSeasonsEach; season++ {
			seasonID := fmt.Sprintf("%s-season-%d", seriesID, season)
			fake.items[seasonID] = &integrationItem{
				ID: seasonID, Name: fmt.Sprintf("Season %d", season), Type: "Season", SeriesID: seriesID,
				IndexNumber: integrationIntPtr(season), RecursiveItemCount: integrationIntPtr(integrationEpisodes),
				ImageTags: map[string]string{"Primary": "primary-" + seasonID},
			}
			fake.seasonIDs = append(fake.seasonIDs, seasonID)
			for episode := 1; episode <= integrationEpisodes; episode++ {
				episodeID := fmt.Sprintf("%s-s%de%02d", seriesID, season, episode)
				episodeName := fmt.Sprintf("Episode %d-%d", season, episode)
				fake.items[episodeID] = &integrationItem{
					ID: episodeID, Name: episodeName, Etag: "etag-" + episodeID, Overview: episodeName + " overview",
					ProductionYear: 2010 + seriesIndex%10, RunTimeTicks: integrationTicks(2700), Type: "Episode",
					SeriesID: seriesID, SeriesName: seriesName,
					ParentIndexNumber: integrationIntPtr(season), IndexNumber: integrationIntPtr(episode),
					MediaSources: integrationMediaSources(episodeID), ImageTags: map[string]string{"Primary": "primary-" + episodeID},
					BackdropImageTags: []string{"backdrop-" + episodeID}, UserData: &integrationUserData{},
				}
				fake.episodeIDs = append(fake.episodeIDs, episodeID)
			}
		}
	}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *integrationJellyfin) routeKind(r *http.Request) string {
	path := r.URL.Path
	switch {
	case path == "/Users/AuthenticateByName":
		return "auth"
	case path == "/Users/Me":
		return "me"
	case path == "/Users/"+f.userID+"/Views":
		return "views"
	case path == "/Users/"+f.userID+"/Items":
		switch r.URL.Query().Get("IncludeItemTypes") {
		case "Movie":
			return "movies"
		case "Series":
			return "series"
		case "Season":
			return "seasons"
		default:
			return "items"
		}
	case path == "/Users/"+f.userID+"/Items/Resume":
		return "resume"
	case strings.HasPrefix(path, "/Users/"+f.userID+"/Items/"):
		return "item"
	case strings.HasPrefix(path, "/Shows/") && strings.HasSuffix(path, "/Episodes"):
		return "episodes"
	case strings.HasSuffix(path, "/PlaybackInfo"):
		return "playbackinfo"
	case strings.Contains(path, "/Images/"):
		return "artwork"
	case strings.Contains(path, "/Subtitles/") && strings.HasSuffix(path, "/Stream.vtt"):
		return "subtitle"
	case strings.HasPrefix(path, "/Sessions/Playing"):
		return "progress"
	case strings.HasPrefix(path, "/Users/"+f.userID+"/PlayedItems/"), strings.HasSuffix(path, "/HideFromResume"):
		return "played"
	case strings.HasSuffix(path, "/stream"):
		return "direct"
	case strings.HasSuffix(strings.ToLower(path), ".m3u8"):
		return "playlist"
	case strings.HasSuffix(strings.ToLower(path), ".ts"), strings.HasSuffix(strings.ToLower(path), ".m4s"), strings.HasSuffix(strings.ToLower(path), ".mp4"):
		return "segment"
	case path == "/Videos/ActiveEncodings":
		return "encoding"
	case path == "/Sessions/Logout":
		return "logout"
	default:
		return "other"
	}
}

func (f *integrationJellyfin) serve(w http.ResponseWriter, r *http.Request) {
	var rawBody []byte
	if r.Body != nil && (r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch) {
		rawBody, _ = io.ReadAll(io.LimitReader(r.Body, 1<<20))
	}
	kind := f.routeKind(r)
	record := integrationRequest{
		Kind: kind, Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(),
		Header: r.Header.Clone(), Body: string(rawBody),
	}
	f.mu.Lock()
	f.requests = append(f.requests, record)
	token := f.token
	delay := f.delays[kind]
	status := f.statuses[kind]
	redirectTo := f.redirectTo
	f.mu.Unlock()

	if kind != "auth" {
		if webHeaderValue(r.Header.Get("X-Emby-Authorization"), "Token") != token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
	}
	if delay > 0 {
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
		case <-r.Context().Done():
			timer.Stop()
			return
		}
	}
	if status != 0 {
		if status >= 300 && status < 400 {
			location := redirectTo
			if location == "" {
				location = "https://redirect.invalid/landing"
			}
			w.Header().Set("Location", location)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "upstream-secret-body "+token)
		return
	}

	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/Users/AuthenticateByName":
		var credentials struct {
			Username string `json:"Username"`
			Pw       string `json:"Pw"`
		}
		_ = json.Unmarshal(rawBody, &credentials)
		if credentials.Username != f.username || credentials.Pw != f.password {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"AccessToken": token,
			"User":        map[string]string{"Id": f.userID, "Name": f.userName},
		})
	case r.Method == http.MethodGet && r.URL.Path == "/Users/Me":
		_ = json.NewEncoder(w).Encode(map[string]string{"Id": f.userID, "Name": f.userName})
	case r.Method == http.MethodGet && r.URL.Path == "/Users/"+f.userID+"/Views":
		f.mu.Lock()
		views := append([]map[string]any(nil), f.views...)
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"Items": views})
	case r.Method == http.MethodGet && r.URL.Path == "/Users/"+f.userID+"/Items":
		f.serveItemsList(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/Users/"+f.userID+"/Items/Resume":
		f.serveResume(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/Users/"+f.userID+"/Items/"):
		itemID := strings.TrimPrefix(r.URL.Path, "/Users/"+f.userID+"/Items/")
		status, body := f.itemJSON(itemID)
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		_, _ = w.Write(body)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/Shows/") && strings.HasSuffix(r.URL.Path, "/Episodes"):
		f.serveEpisodes(w, r)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/Items/") && strings.HasSuffix(r.URL.Path, "/PlaybackInfo"):
		itemID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/Items/"), "/PlaybackInfo")
		f.mu.Lock()
		f.sessionSeq++
		playSession := fmt.Sprintf("ps-%d", f.sessionSeq)
		f.mu.Unlock()
		transcoding := "/videos/" + itemID + "/main.m3u8?api_key=upstream-api-key&Token=upstream-token&PlaySessionId=" + playSession + "&MediaSourceId=ms-" + itemID + "&Keep=main"
		_ = json.NewEncoder(w).Encode(map[string]any{
			"PlaySessionId": playSession,
			"MediaSources": []any{
				map[string]any{"Id": "unsupported", "SupportsTranscoding": false, "TranscodingUrl": ""},
				map[string]any{"Id": "ms-" + itemID, "SupportsTranscoding": true, "TranscodingUrl": transcoding},
			},
		})
	case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/Images/"):
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Set-Cookie", "upstream-image-cookie=secret")
		_, _ = w.Write([]byte("image-bytes-" + r.URL.Path))
	case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/Subtitles/") && strings.HasSuffix(r.URL.Path, "/Stream.vtt"):
		f.serveSubtitle(w, r)
	case (r.Method == http.MethodGet || r.Method == http.MethodHead) && (strings.HasSuffix(r.URL.Path, "/stream") || strings.HasSuffix(strings.ToLower(r.URL.Path), ".ts") || strings.HasSuffix(strings.ToLower(r.URL.Path), ".m4s") || strings.HasSuffix(strings.ToLower(r.URL.Path), ".mp4")):
		contentType := "video/mp4"
		if strings.HasSuffix(strings.ToLower(r.URL.Path), ".ts") {
			contentType = "video/mp2t"
		} else if strings.HasSuffix(strings.ToLower(r.URL.Path), ".m4s") {
			contentType = "video/iso.segment"
		}
		serveWebPlaybackBytes(w, r, []byte("0123456789abcdefghij"), contentType)
	case r.Method == http.MethodGet && strings.HasSuffix(strings.ToLower(r.URL.Path), ".m3u8"):
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		var playlist string
		switch {
		case strings.HasSuffix(r.URL.Path, "/variant.m3u8"):
			playlist = "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-MAP:URI=\"init.mp4?api_key=map-key\"\n#EXTINF:2.0,\nseg0.ts?api_key=segment-key&Keep=ts\n#EXT-X-ENDLIST\n"
		case strings.HasSuffix(r.URL.Path, "/audio.m3u8"):
			playlist = "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-MAP:URI=\"audio-init.mp4?api_key=audio-map-key\"\n#EXTINF:2.0,\nseg0.m4s?Token=audio-segment-token&Keep=m4s\n#EXT-X-ENDLIST\n"
		default:
			playlist = "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"audio\",NAME=\"English\",URI=\"audio.m3u8?api_key=audio-key&Keep=audio\"\n#EXT-X-MAP:URI=\"\"\n#EXT-X-STREAM-INF:BANDWIDTH=800000\nvariant.m3u8?Token=variant-token&Keep=variant\n"
		}
		_, _ = io.WriteString(w, playlist)
	case r.Method == http.MethodDelete && r.URL.Path == "/Videos/ActiveEncodings":
		w.WriteHeader(http.StatusNoContent)
	case strings.HasPrefix(r.URL.Path, "/Sessions/Playing"):
		f.recordProgress(rawBody)
		w.WriteHeader(http.StatusNoContent)
	case strings.HasPrefix(r.URL.Path, "/Users/"+f.userID+"/PlayedItems/"):
		itemID := strings.TrimPrefix(r.URL.Path, "/Users/"+f.userID+"/PlayedItems/")
		f.mu.Lock()
		if item := f.items[itemID]; item != nil {
			if item.UserData == nil {
				item.UserData = &integrationUserData{}
			}
			item.UserData.Played = r.Method == http.MethodPost
			if r.Method == http.MethodDelete {
				item.UserData.PlaybackPositionTicks = 0
			}
		}
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/HideFromResume"):
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && r.URL.Path == "/Sessions/Logout":
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *integrationJellyfin) serveItemsList(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	include := query.Get("IncludeItemTypes")
	parent := query.Get("ParentId")
	search := strings.ToLower(strings.TrimSpace(query.Get("searchTerm")))
	f.mu.Lock()
	var source []string
	switch include {
	case "Movie":
		if parent == "view-movies" {
			source = f.movieIDs
		}
	case "Series":
		if parent == "view-tv" {
			source = f.seriesIDs
		}
	case "Season":
		if parent == "view-tv" {
			source = f.seasonIDs
		}
	}
	items := make([]integrationItem, 0, len(source))
	for _, id := range source {
		item := f.items[id]
		if item == nil {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(item.Name), search) {
			continue
		}
		items = append(items, integrationCloneItem(item))
	}
	f.mu.Unlock()
	page, total := integrationPaginate(items, query)
	_ = json.NewEncoder(w).Encode(map[string]any{"Items": page, "TotalRecordCount": total})
}

func (f *integrationJellyfin) serveResume(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	viewID := query.Get("ParentId")
	f.mu.Lock()
	override, hasOverride := f.resumeOverride[viewID]
	var items []integrationItem
	if hasOverride {
		for _, item := range override {
			copied := item
			if item.UserData != nil {
				userData := *item.UserData
				copied.UserData = &userData
			}
			items = append(items, copied)
		}
	} else {
		ids := f.movieIDs
		if viewID == "view-tv" {
			ids = f.episodeIDs
		}
		for _, id := range ids {
			item := f.items[id]
			if item == nil || item.UserData == nil || item.UserData.PlaybackPositionTicks <= 0 {
				continue
			}
			items = append(items, integrationCloneItem(item))
		}
	}
	f.mu.Unlock()
	if limit, err := strconv.Atoi(query.Get("Limit")); err == nil && limit > 0 && !hasOverride && len(items) > limit {
		items = items[:limit]
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"Items": items, "TotalRecordCount": len(items)})
}

func (f *integrationJellyfin) serveEpisodes(w http.ResponseWriter, r *http.Request) {
	seriesID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/Shows/"), "/Episodes")
	query := r.URL.Query()
	seasonText := query.Get("season")
	season := 0
	hasSeason := false
	if seasonText != "" {
		if parsed, err := strconv.Atoi(seasonText); err == nil {
			season, hasSeason = parsed, true
		}
	}
	f.mu.Lock()
	items := make([]integrationItem, 0, integrationSeasonsEach*integrationEpisodes)
	for _, id := range f.episodeIDs {
		item := f.items[id]
		if item == nil || item.SeriesID != seriesID {
			continue
		}
		if hasSeason && (item.ParentIndexNumber == nil || *item.ParentIndexNumber != season) {
			continue
		}
		items = append(items, integrationCloneItem(item))
	}
	f.mu.Unlock()
	page, total := integrationPaginate(items, query)
	_ = json.NewEncoder(w).Encode(map[string]any{"Items": page, "TotalRecordCount": total})
}

func (f *integrationJellyfin) serveSubtitle(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 6 || parts[0] != "Videos" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	itemID := parts[1]
	mediaSourceID := parts[2]
	if itemID == "big-sub" {
		w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
		_, _ = io.WriteString(w, "WEBVTT\n\n"+strings.Repeat("x", (2<<20)+1))
		return
	}
	if mediaSourceID != "ms-"+itemID {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	_, _ = io.WriteString(w, "WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nHello from "+itemID+"\n")
}

func (f *integrationJellyfin) recordProgress(rawBody []byte) {
	var body struct {
		ItemID        string `json:"ItemId"`
		PositionTicks int64  `json:"PositionTicks"`
	}
	if json.Unmarshal(rawBody, &body) != nil || body.ItemID == "" {
		return
	}
	f.mu.Lock()
	if item := f.items[body.ItemID]; item != nil {
		if item.UserData == nil {
			item.UserData = &integrationUserData{}
		}
		item.UserData.PlaybackPositionTicks = body.PositionTicks
	}
	f.mu.Unlock()
}

func (f *integrationJellyfin) itemJSON(itemID string) (int, []byte) {
	if itemID == "big-sub" {
		item := integrationItem{
			ID: "big-sub", Name: "Big subtitle", Etag: "etag-big-sub", RunTimeTicks: integrationTicks(100),
			Type: "Movie", MediaSources: integrationMediaSources("big-sub"),
		}
		body, _ := json.Marshal(item)
		return http.StatusOK, body
	}
	f.mu.Lock()
	item := f.items[itemID]
	if item == nil {
		f.mu.Unlock()
		return http.StatusNotFound, nil
	}
	copied := integrationCloneItem(item)
	f.mu.Unlock()
	body, err := json.Marshal(copied)
	if err != nil {
		return http.StatusInternalServerError, nil
	}
	return http.StatusOK, body
}

func integrationCloneItem(item *integrationItem) integrationItem {
	copied := *item
	if item.UserData != nil {
		userData := *item.UserData
		copied.UserData = &userData
	}
	return copied
}

func integrationPaginate(items []integrationItem, query url.Values) ([]integrationItem, int) {
	total := len(items)
	start, _ := strconv.Atoi(query.Get("StartIndex"))
	if start < 0 {
		start = 0
	}
	if start > total {
		start = total
	}
	limit := 0
	if raw := query.Get("Limit"); raw != "" {
		limit, _ = strconv.Atoi(raw)
	}
	if limit <= 0 {
		limit = total - start
	}
	end := start + limit
	if end > total {
		end = total
	}
	if start >= end {
		return []integrationItem{}, total
	}
	return items[start:end], total
}

func (f *integrationJellyfin) countKind(kind string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, request := range f.requests {
		if request.Kind == kind {
			count++
		}
	}
	return count
}

func (f *integrationJellyfin) lastRequest(kind string) integrationRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	for index := len(f.requests) - 1; index >= 0; index-- {
		if f.requests[index].Kind == kind {
			return f.requests[index]
		}
	}
	return integrationRequest{}
}

func (f *integrationJellyfin) requestsSnapshot() []integrationRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]integrationRequest, len(f.requests))
	copy(out, f.requests)
	return out
}

func (f *integrationJellyfin) setDelay(kind string, delay time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if delay <= 0 {
		delete(f.delays, kind)
	} else {
		f.delays[kind] = delay
	}
}

func (f *integrationJellyfin) setStatus(kind string, status int, redirectTo string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if status == 0 {
		delete(f.statuses, kind)
	} else {
		f.statuses[kind] = status
	}
	f.redirectTo = redirectTo
}

func (f *integrationJellyfin) rotateToken(token string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.token = token
}

func (f *integrationJellyfin) setResumeOverride(viewID string, items []integrationItem) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if items == nil {
		delete(f.resumeOverride, viewID)
		return
	}
	f.resumeOverride[viewID] = items
}

func (f *integrationJellyfin) itemSnapshot(itemID string) integrationItem {
	f.mu.Lock()
	defer f.mu.Unlock()
	if item := f.items[itemID]; item != nil {
		return integrationCloneItem(item)
	}
	return integrationItem{}
}

type integrationEnv struct {
	handler      http.Handler
	logs         *bytes.Buffer
	connectionID string
	moviesLib    string
	tvLib        string
	localItemID  string
	progressFile string
}

func newIntegrationEnv(t *testing.T, fake *integrationJellyfin) integrationEnv {
	t.Helper()
	t.Setenv("MOCHIL_JELLYFIN_ALLOW_LOOPBACK", "1")
	directory := t.TempDir()
	videos := filepath.Join(directory, "videos")
	if err := os.MkdirAll(videos, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Film One.mp4", "Film Two.mp4"} {
		if err := os.WriteFile(filepath.Join(videos, name), []byte("video"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	localStore := video.NewStore("movies", videos, filepath.Join(directory, "video-cache.json"))
	if _, err := localStore.Scan(); err != nil {
		t.Fatalf("scan local library: %v", err)
	}
	items := localStore.Items()
	if len(items) == 0 {
		t.Fatal("scan local library returned no items")
	}
	progressFile := filepath.Join(directory, "video-progress.json")
	logs := &bytes.Buffer{}
	handler, err := NewMulti(MultiConfig{
		AllowOpen:    true,
		ReadingState: filepath.Join(directory, "reading.json"),
		VideoState:   progressFile,
		jellyfinQuickConnect: jellyfinsource.Options{
			PollInterval:          5 * time.Millisecond,
			PendingTTL:            2 * time.Second,
			MaxUnreachablePolls:   2,
			PlaybackIdleTTL:       10 * time.Minute,
			PlaybackSweepInterval: time.Hour,
			PlaylistTimeout:       time.Second,
			SubtitleTimeout:       time.Second,
			ProgressIdleTTL:       10 * time.Minute,
			ProgressSweepInterval: time.Hour,
		},
	}, []Library{{ID: "movies", Name: "Local Movies", Kind: "movies", Video: localStore}}, slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closable, ok := handler.(interface{ Close() }); ok {
			closable.Close()
		}
	})
	created := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections",
		fmt.Sprintf(`{"server_url":%q,"username":%q,"password":%q}`, fake.server.URL, fake.username, fake.password), nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create Jellyfin connection = %d %s", created.Code, created.Body.String())
	}
	var summary struct {
		ID                   string `json:"id"`
		Status               string `json:"status"`
		UnsupportedViewCount int    `json:"unsupported_view_count"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.ID == "" || summary.Status != "connected" || summary.UnsupportedViewCount != 2 {
		t.Fatalf("connection summary = %+v", summary)
	}
	for _, forbidden := range []string{fake.token, fake.password, "access_token", "device_id", "jellyfin_user_id"} {
		if strings.Contains(created.Body.String(), forbidden) {
			t.Fatalf("connection response leaked %q: %s", forbidden, created.Body.String())
		}
	}
	return integrationEnv{
		handler:      handler,
		logs:         logs,
		connectionID: summary.ID,
		moviesLib:    "jellyfin-srv:" + summary.ID + ":view-movies",
		tvLib:        "jellyfin-srv:" + summary.ID + ":view-tv",
		localItemID:  items[0].ID,
		progressFile: progressFile,
	}
}

func integrationResponseJSON(t *testing.T, response *httptest.ResponseRecorder, out any, label string) {
	t.Helper()
	if response.Code != http.StatusOK {
		t.Fatalf("%s = %d %s", label, response.Code, response.Body.String())
	}
	if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
		t.Fatalf("%s body %s: %v", label, response.Body.String(), err)
	}
}

func integrationRequestWithHeaders(handler http.Handler, method, path, body string, headers map[string]string, ctx context.Context) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	request := httptest.NewRequest(method, path, reader).WithContext(ctx)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func integrationAssertNoSecrets(t *testing.T, fake *integrationJellyfin, label string, value string) {
	t.Helper()
	for _, forbidden := range []string{
		fake.token, fake.server.URL, "127.0.0.1", "upstream-token", "upstream-api-key",
		"api_key", "Token=", "integration-password", "device_id", "access_token",
	} {
		if strings.Contains(value, forbidden) {
			t.Fatalf("%s leaked %q: %s", label, forbidden, value)
		}
	}
}

func TestJellyfinSourceLargeLibraryIntegrationFlow(t *testing.T) {
	fake := newIntegrationJellyfin(t)
	env := newIntegrationEnv(t, fake)
	handler := env.handler

	// Views are cached at sign-in; /api/libraries must serve them without
	// touching Jellyfin and append them after Mochil's configured libraries.
	viewsBefore := fake.countKind("views")
	libraries := jellyfinAPIRequest(handler, http.MethodGet, "/api/libraries", "", nil)
	var libraryViews []struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Kind  string `json:"kind"`
		Count int    `json:"count"`
	}
	integrationResponseJSON(t, libraries, &libraryViews, "libraries")
	if len(libraryViews) != 3 ||
		libraryViews[0].ID != "movies" || libraryViews[0].Kind != "movies" ||
		libraryViews[1].ID != env.moviesLib || libraryViews[1].Kind != "movies" || libraryViews[1].Name != "Movies" || libraryViews[1].Count != integrationMovieCount ||
		libraryViews[2].ID != env.tvLib || libraryViews[2].Kind != "tv" || libraryViews[2].Name != "TV Shows" || libraryViews[2].Count != integrationSeriesCount {
		t.Fatalf("libraries = %+v", libraryViews)
	}
	if got := fake.countKind("views"); got != viewsBefore {
		t.Fatalf("fresh /api/libraries refreshed Jellyfin views: %d -> %d", viewsBefore, got)
	}

	// Movies: paging, search, caps and the response shape.
	type integrationVideoView struct {
		ID              string           `json:"id"`
		LibraryID       string           `json:"library_id"`
		Title           string           `json:"title"`
		Show            string           `json:"show"`
		Season          int              `json:"season"`
		Episode         int              `json:"episode"`
		EpisodeTitle    string           `json:"episode_title"`
		Year            int              `json:"year"`
		Overview        string           `json:"overview"`
		Duration        float64          `json:"duration_seconds"`
		LibraryKind     string           `json:"library_kind"`
		LibraryName     string           `json:"library_name"`
		StreamURL       string           `json:"stream_url"`
		HLSURL          string           `json:"hls_url"`
		ArtworkURL      string           `json:"artwork_url"`
		BackdropURL     string           `json:"backdrop_url"`
		Progress        *json.RawMessage `json:"progress"`
		VideoStreams    []map[string]any `json:"video_streams"`
		AudioStreams    []map[string]any `json:"audio_streams"`
		SubtitleStreams []map[string]any `json:"subtitle_streams"`
	}
	moviesBefore := fake.countKind("movies")
	pageResponse := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(env.moviesLib)+"&limit=50&offset=50", "", nil, nil)
	var moviePage []integrationVideoView
	integrationResponseJSON(t, pageResponse, &moviePage, "movies page")
	if pageResponse.Header().Get("X-Total-Count") != strconv.Itoa(integrationMovieCount) {
		t.Fatalf("X-Total-Count = %q", pageResponse.Header().Get("X-Total-Count"))
	}
	if len(moviePage) != 50 || moviePage[0].ID != "movie-051" || moviePage[0].Title != "Movie 051" {
		t.Fatalf("movies page = %d first=%+v", len(moviePage), moviePage[0])
	}
	if got := fake.countKind("movies"); got != moviesBefore+1 {
		t.Fatalf("movies page upstream calls = %d, want %d", got, moviesBefore+1)
	}
	movieRequest := fake.lastRequest("movies")
	for key, want := range map[string]string{
		"ParentId": "view-movies", "Recursive": "true", "IncludeItemTypes": "Movie",
		"SortBy": "SortName", "SortOrder": "Ascending", "Limit": "50", "StartIndex": "50",
		"Fields": "Etag,Overview,ProductionYear,RunTimeTicks,ChildCount,RecursiveItemCount,RecursiveUnplayedItemCount,UserData,MediaSources,ImageTags,BackdropImageTags",
	} {
		if got := movieRequest.Query.Get(key); got != want {
			t.Fatalf("movie query %s = %q, want %q (%v)", key, got, want, movieRequest.Query)
		}
	}
	if webHeaderValue(movieRequest.Header.Get("X-Emby-Authorization"), "Token") != fake.token {
		t.Fatalf("movie upstream auth header = %q", movieRequest.Header.Get("X-Emby-Authorization"))
	}
	movie := moviePage[0]
	if movie.LibraryID != env.moviesLib || movie.LibraryKind != "movies" || movie.LibraryName != "Movies" ||
		movie.Year != 2001 || movie.Overview != "Movie 051 overview" || movie.Duration != integrationRuntimeSecs {
		t.Fatalf("mapped movie = %+v", movie)
	}
	if movie.StreamURL != "/videos/"+env.moviesLib+"/movie-051/stream.mp4" ||
		movie.HLSURL != "/api/video-hls/"+env.moviesLib+"/movie-051/1/index.m3u8" {
		t.Fatalf("movie URLs = %q / %q", movie.StreamURL, movie.HLSURL)
	}
	if len(movie.VideoStreams) != 1 || len(movie.AudioStreams) != 1 || len(movie.SubtitleStreams) != 1 {
		t.Fatalf("movie streams = %+v / %+v / %+v", movie.VideoStreams, movie.AudioStreams, movie.SubtitleStreams)
	}
	if movie.SubtitleStreams[0]["index"] != float64(2) || movie.SubtitleStreams[0]["text"] != true {
		t.Fatalf("movie text subtitle = %+v", movie.SubtitleStreams[0])
	}
	integrationAssertNoSecrets(t, fake, "movies page", pageResponse.Body.String()+fmt.Sprint(pageResponse.Header()))

	// Default page is 120, an oversized limit is capped at 500 and one page
	// is always exactly one upstream request.
	calls := fake.countKind("movies")
	defaultPage := integrationRequestWithHeaders(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(env.moviesLib), "", nil, nil)
	var defaultItems []integrationVideoView
	integrationResponseJSON(t, defaultPage, &defaultItems, "default movies page")
	if len(defaultItems) != 120 || fake.lastRequest("movies").Query.Get("Limit") != "120" || fake.lastRequest("movies").Query.Get("StartIndex") != "0" {
		t.Fatalf("default movies page = %d query=%v", len(defaultItems), fake.lastRequest("movies").Query)
	}
	capped := integrationRequestWithHeaders(handler, http.MethodGet, "/api/videos?library="+url.QueryEscape(env.moviesLib)+"&limit=501&offset=0", "", nil, nil)
	if capped.Code != http.StatusOK || fake.lastRequest("movies").Query.Get("Limit") != "500" {
		t.Fatalf("capped movies page = %d query=%v", capped.Code, fake.lastRequest("movies").Query)
	}
	if got := fake.countKind("movies"); got != calls+2 {
		t.Fatalf("movies default/capped upstream calls = %d, want %d", got, calls+2)
	}

	// Search is server-side with one upstream request.
	searchBefore := fake.countKind("movies")
	search := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(env.moviesLib)+"&q=Movie%20007", "", nil, nil)
	var searchItems []integrationVideoView
	integrationResponseJSON(t, search, &searchItems, "movie search")
	if len(searchItems) != 1 || searchItems[0].ID != "movie-007" || search.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("movie search = %d total=%q %+v", len(searchItems), search.Header().Get("X-Total-Count"), searchItems)
	}
	if fake.lastRequest("movies").Query.Get("searchTerm") != "Movie 007" || fake.countKind("movies") != searchBefore+1 {
		t.Fatalf("movie search request = %v calls=%d", fake.lastRequest("movies").Query, fake.countKind("movies")-searchBefore)
	}

	// iOS WebKit gets HLS only; the direct URL is omitted.
	ios := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(env.moviesLib)+"&limit=1", "", map[string]string{
			"User-Agent": "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Safari/604.1",
		}, nil)
	var iosItems []integrationVideoView
	integrationResponseJSON(t, ios, &iosItems, "iOS movies")
	if len(iosItems) != 1 || iosItems[0].StreamURL != "" || iosItems[0].HLSURL == "" {
		t.Fatalf("iOS movie URLs = %+v", iosItems)
	}

	// An episode-only filter on a movies library never calls Jellyfin.
	edgeBefore := fake.countKind("movies")
	edge := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(env.moviesLib)+"&other=1", "", nil, nil)
	if edge.Code != http.StatusOK || strings.TrimSpace(edge.Body.String()) != "[]" || edge.Header().Get("X-Total-Count") != "0" || fake.countKind("movies") != edgeBefore {
		t.Fatalf("movies edge = %d %q total=%q", edge.Code, edge.Body.String(), edge.Header().Get("X-Total-Count"))
	}

	// Shows: one series page and the shared seasons query; subsequent pages
	// inside the 60 s cache make only the series request.
	type integrationShow struct {
		Name            string `json:"name"`
		SourceName      string `json:"source_name"`
		ItemID          string `json:"item_id"`
		Count           int    `json:"count"`
		WatchedCount    int    `json:"watched_count"`
		InProgressCount int    `json:"in_progress_count"`
		Year            int    `json:"year"`
		Overview        string `json:"overview"`
		ArtworkURL      string `json:"artwork_url"`
		BackdropURL     string `json:"backdrop_url"`
		Seasons         []struct {
			Number     int    `json:"number"`
			Count      int    `json:"count"`
			ArtworkURL string `json:"artwork_url"`
		} `json:"seasons"`
	}
	seriesBefore, seasonsBefore := fake.countKind("series"), fake.countKind("seasons")
	showsResponse := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-shows?library="+url.QueryEscape(env.tvLib)+"&limit=10", "", nil, nil)
	var firstShows []integrationShow
	integrationResponseJSON(t, showsResponse, &firstShows, "shows page")
	if len(firstShows) != 10 || showsResponse.Header().Get("X-Total-Count") != strconv.Itoa(integrationSeriesCount) {
		t.Fatalf("shows page = %d total=%q", len(firstShows), showsResponse.Header().Get("X-Total-Count"))
	}
	if fake.countKind("series") != seriesBefore+1 || fake.countKind("seasons") != seasonsBefore+1 {
		t.Fatalf("first shows upstream calls series=%d seasons=%d", fake.countKind("series")-seriesBefore, fake.countKind("seasons")-seasonsBefore)
	}
	firstShow := firstShows[0]
	if firstShow.Name != "Show 01" || firstShow.SourceName != "series-01" || firstShow.ItemID != "series-01" ||
		firstShow.Count != integrationSeasonsEach*integrationEpisodes || firstShow.WatchedCount != 5 || firstShow.InProgressCount != 0 ||
		len(firstShow.Seasons) != 2 || firstShow.Seasons[0].Number != 1 || firstShow.Seasons[0].Count != integrationEpisodes ||
		!strings.Contains(firstShow.Seasons[0].ArtworkURL, env.tvLib+"/series-01-season-1?") {
		t.Fatalf("mapped show = %+v", firstShow)
	}
	if fake.lastRequest("seasons").Query.Get("Limit") != strconv.Itoa(2500) {
		t.Fatalf("season query limit = %q", fake.lastRequest("seasons").Query.Get("Limit"))
	}
	integrationAssertNoSecrets(t, fake, "shows page", showsResponse.Body.String()+fmt.Sprint(showsResponse.Header()))
	seriesCalls, seasonCalls := fake.countKind("series"), fake.countKind("seasons")
	secondShows := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-shows?library="+url.QueryEscape(env.tvLib)+"&limit=10&offset=10", "", nil, nil)
	var secondShowItems []integrationShow
	integrationResponseJSON(t, secondShows, &secondShowItems, "second shows page")
	if len(secondShowItems) != 10 || secondShowItems[0].SourceName != "series-11" ||
		fake.countKind("series") != seriesCalls+1 || fake.countKind("seasons") != seasonCalls {
		t.Fatalf("second shows page = %d first=%q series=%d seasons=%d", len(secondShowItems), secondShowItems[0].SourceName,
			fake.countKind("series")-seriesCalls, fake.countKind("seasons")-seasonCalls)
	}
	showSearch := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-shows?library="+url.QueryEscape(env.tvLib)+"&q=Show%2007", "", nil, nil)
	var showSearchItems []integrationShow
	integrationResponseJSON(t, showSearch, &showSearchItems, "show search")
	if len(showSearchItems) != 1 || showSearchItems[0].Name != "Show 07" || showSearch.Header().Get("X-Total-Count") != "1" {
		t.Fatalf("show search = %d %q %+v", len(showSearchItems), showSearch.Header().Get("X-Total-Count"), showSearchItems)
	}
	if fake.lastRequest("series").Query.Get("searchTerm") != "Show 07" {
		t.Fatalf("show search query = %v", fake.lastRequest("series").Query)
	}

	// Episodes: show + season paging, all-seasons browsing and page-local q.
	episodesBefore := fake.countKind("episodes")
	episodesResponse := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(env.tvLib)+"&show=series-01&season=1&limit=2", "", nil, nil)
	var episodePage []integrationVideoView
	integrationResponseJSON(t, episodesResponse, &episodePage, "episodes page")
	if len(episodePage) != 2 || episodesResponse.Header().Get("X-Total-Count") != strconv.Itoa(integrationEpisodes) ||
		episodePage[0].ID != "series-01-s1e01" || episodePage[0].Show != "series-01" ||
		episodePage[0].Season != 1 || episodePage[0].Episode != 1 || episodePage[0].EpisodeTitle == "" ||
		episodePage[0].LibraryID != env.tvLib || episodePage[0].LibraryKind != "tv" {
		t.Fatalf("episode page = %d total=%q %+v", len(episodePage), episodesResponse.Header().Get("X-Total-Count"), episodePage)
	}
	if fake.countKind("episodes") != episodesBefore+1 {
		t.Fatalf("episodes page upstream calls = %d", fake.countKind("episodes")-episodesBefore)
	}
	episodeRequest := fake.lastRequest("episodes")
	if episodeRequest.Path != "/Shows/series-01/Episodes" || episodeRequest.Query.Get("season") != "1" ||
		episodeRequest.Query.Get("userId") != fake.userID || episodeRequest.Query.Get("Limit") != "2" ||
		episodeRequest.Query.Get("SortBy") != "ParentIndexNumber,IndexNumber" {
		t.Fatalf("episode request = %+v", episodeRequest)
	}
	allEpisodes := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(env.tvLib)+"&show=series-01&limit=500", "", nil, nil)
	var allEpisodePage []integrationVideoView
	integrationResponseJSON(t, allEpisodes, &allEpisodePage, "all episodes")
	if len(allEpisodePage) != integrationSeasonsEach*integrationEpisodes || allEpisodes.Header().Get("X-Total-Count") != strconv.Itoa(integrationSeasonsEach*integrationEpisodes) {
		t.Fatalf("all episodes = %d total=%q", len(allEpisodePage), allEpisodes.Header().Get("X-Total-Count"))
	}
	filteredEpisodes := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(env.tvLib)+"&show=series-01&season=1&q=Episode%201-4", "", nil, nil)
	var filteredEpisodePage []integrationVideoView
	integrationResponseJSON(t, filteredEpisodes, &filteredEpisodePage, "filtered episodes")
	if len(filteredEpisodePage) != 1 || filteredEpisodePage[0].ID != "series-01-s1e04" {
		t.Fatalf("filtered episodes = %+v", filteredEpisodePage)
	}

	// Artwork proxy: poster, backdrop and HEAD, bounded and without leaks.
	artworkBefore := fake.countKind("artwork")
	poster := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-artwork/"+url.PathEscape(env.moviesLib)+"/movie-001?v=tag&client_artwork=2", "", nil, nil)
	if poster.Code != http.StatusOK || poster.Header().Get("Content-Type") != "image/jpeg" ||
		poster.Header().Get("Cache-Control") != "private, max-age=86400" || poster.Header().Get("Set-Cookie") != "" ||
		!strings.HasPrefix(poster.Body.String(), "image-bytes-") {
		t.Fatalf("poster = %d headers=%v body=%q", poster.Code, poster.Header(), poster.Body.String())
	}
	integrationAssertNoSecrets(t, fake, "poster", poster.Body.String()+fmt.Sprint(poster.Header()))
	posterRequest := fake.lastRequest("artwork")
	if posterRequest.Path != "/Items/movie-001/Images/Primary" || posterRequest.Query.Get("maxHeight") != "440" || posterRequest.Query.Get("quality") != "90" {
		t.Fatalf("poster upstream request = %+v", posterRequest)
	}
	backdrop := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-artwork/"+url.PathEscape(env.moviesLib)+"/movie-001?kind=backdrop&v=b", "", nil, nil)
	if backdrop.Code != http.StatusOK || fake.lastRequest("artwork").Path != "/Items/movie-001/Images/Backdrop/0" ||
		fake.lastRequest("artwork").Query.Get("maxWidth") != "960" {
		t.Fatalf("backdrop = %d upstream=%+v", backdrop.Code, fake.lastRequest("artwork"))
	}
	head := integrationRequestWithHeaders(handler, http.MethodHead,
		"/api/video-artwork/"+url.PathEscape(env.moviesLib)+"/movie-001", "", nil, nil)
	if head.Code != http.StatusOK || head.Body.Len() != 0 || fake.countKind("artwork") != artworkBefore+3 {
		t.Fatalf("artwork HEAD = %d body=%d calls=%d", head.Code, head.Body.Len(), fake.countKind("artwork")-artworkBefore)
	}

	// Direct stream: Range pass-through, HEAD and no upstream headers/token.
	directBefore := fake.countKind("direct")
	direct := integrationRequestWithHeaders(handler, http.MethodGet,
		"/videos/"+url.PathEscape(env.moviesLib)+"/movie-001/stream.mp4", "", map[string]string{
			"Range": "bytes=5-9", "If-Range": "etag-direct",
		}, nil)
	if direct.Code != http.StatusPartialContent || direct.Body.String() != "56789" ||
		direct.Header().Get("Content-Range") != "bytes 5-9/20" || direct.Header().Get("Content-Length") != "5" ||
		direct.Header().Get("Content-Type") != "video/mp4" || direct.Header().Get("Accept-Ranges") != "bytes" ||
		direct.Header().Get("Cache-Control") != "private, max-age=3600" ||
		direct.Header().Get("Set-Cookie") != "" || direct.Header().Get("X-Upstream-Secret") != "" {
		t.Fatalf("direct stream = %d headers=%v body=%q", direct.Code, direct.Header(), direct.Body.String())
	}
	integrationAssertNoSecrets(t, fake, "direct stream", direct.Body.String()+fmt.Sprint(direct.Header()))
	directRequest := fake.lastRequest("direct")
	if directRequest.Query.Get("static") != "true" || directRequest.Header.Get("Range") != "bytes=5-9" ||
		directRequest.Header.Get("If-Range") != "etag-direct" || fake.countKind("direct") != directBefore+1 {
		t.Fatalf("direct request = %+v", directRequest)
	}
	directHead := integrationRequestWithHeaders(handler, http.MethodHead,
		"/videos/"+url.PathEscape(env.moviesLib)+"/movie-001/stream.mp4", "", nil, nil)
	if directHead.Code != http.StatusOK || directHead.Body.Len() != 0 || directHead.Header().Get("Content-Length") == "" {
		t.Fatalf("direct HEAD = %d headers=%v", directHead.Code, directHead.Header())
	}

	// Subtitle: item lookup cached for 5 minutes, WebVTT relay, no leaks.
	lookupBefore := fake.countKind("item")
	subtitle := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-subtitles/"+url.PathEscape(env.moviesLib)+"/movie-001/2.vtt", "", nil, nil)
	if subtitle.Code != http.StatusOK || subtitle.Header().Get("Content-Type") != "text/vtt; charset=utf-8" ||
		subtitle.Header().Get("Cache-Control") != "private, max-age=86400" || !strings.Contains(subtitle.Body.String(), "Hello from movie-001") {
		t.Fatalf("subtitle = %d headers=%v body=%q", subtitle.Code, subtitle.Header(), subtitle.Body.String())
	}
	integrationAssertNoSecrets(t, fake, "subtitle", subtitle.Body.String()+fmt.Sprint(subtitle.Header()))
	secondSubtitle := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-subtitles/"+url.PathEscape(env.moviesLib)+"/movie-001/3.vtt", "", nil, nil)
	if secondSubtitle.Code != http.StatusOK || fake.countKind("item") != lookupBefore+1 {
		t.Fatalf("second subtitle = %d item lookups=%d", secondSubtitle.Code, fake.countKind("item")-lookupBefore)
	}

	// HLS: PlaybackInfo + playlist rewriting through master, variant and
	// segment, then stop cleanup. Every URI is opaque Mochil routing.
	playbackBefore := fake.countKind("playbackinfo")
	master := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-hls/"+url.PathEscape(env.moviesLib)+"/movie-001/1/index.m3u8", "", nil, nil)
	if master.Code != http.StatusOK || master.Header().Get("Content-Type") != "application/vnd.apple.mpegurl" ||
		master.Header().Get("Cache-Control") != "no-store, max-age=0" || fake.countKind("playbackinfo") != playbackBefore+1 {
		t.Fatalf("HLS master = %d headers=%v playbackinfo=%d", master.Code, master.Header(), fake.countKind("playbackinfo")-playbackBefore)
	}
	masterBody := master.Body.String()
	integrationAssertNoSecrets(t, fake, "HLS master", masterBody+fmt.Sprint(master.Header()))
	routes := jellyfinPlaylistRoutePattern.FindAllString(masterBody, -1)
	wantPrefix := "/api/video-hls/" + url.PathEscape(env.moviesLib) + "/movie-001/1/high/p/"
	if len(routes) < 2 {
		t.Fatalf("master routes = %v body=%s", routes, masterBody)
	}
	for _, route := range routes {
		if !strings.HasPrefix(route, wantPrefix) {
			t.Fatalf("master route %q lacks %q", route, wantPrefix)
		}
	}
	var variantRoute, audioRoute string
	for _, route := range routes {
		if !strings.HasSuffix(route, ".m3u8") {
			continue
		}
		if audioRoute == "" {
			audioRoute = route
		} else {
			variantRoute = route
		}
	}
	if variantRoute == "" || audioRoute == "" {
		t.Fatalf("master m3u8 routes = %v", routes)
	}
	variant := integrationRequestWithHeaders(handler, http.MethodGet, variantRoute, "", nil, nil)
	if variant.Code != http.StatusOK {
		t.Fatalf("variant = %d %s", variant.Code, variant.Body.String())
	}
	variantBody := variant.Body.String()
	integrationAssertNoSecrets(t, fake, "HLS variant", variantBody+fmt.Sprint(variant.Header()))
	if strings.Contains(variantBody, "segment-key") || strings.Contains(variantBody, "seg0.ts") {
		t.Fatalf("variant leaked upstream names: %s", variantBody)
	}
	variantRoutes := jellyfinPlaylistRoutePattern.FindAllString(variantBody, -1)
	var segmentRoute string
	for _, route := range variantRoutes {
		if strings.HasSuffix(route, ".ts") {
			// The map's init.mp4 and seg0.ts both get the default .ts
			// extension; the segment is the later URI in the playlist.
			segmentRoute = route
		}
	}
	if segmentRoute == "" {
		t.Fatalf("variant routes = %v", variantRoutes)
	}
	segment := integrationRequestWithHeaders(handler, http.MethodGet, segmentRoute, "", map[string]string{
		"Range": "bytes=4-7", "If-Range": "etag-segment",
	}, nil)
	if segment.Code != http.StatusPartialContent || segment.Body.String() != "4567" ||
		segment.Header().Get("Content-Range") != "bytes 4-7/20" || segment.Header().Get("Content-Type") != "video/mp2t" ||
		segment.Header().Get("Cache-Control") != "private, max-age=3600" ||
		segment.Header().Get("Set-Cookie") != "" || segment.Header().Get("X-Upstream-Secret") != "" {
		t.Fatalf("HLS segment = %d headers=%v body=%q", segment.Code, segment.Header(), segment.Body.String())
	}
	integrationAssertNoSecrets(t, fake, "HLS segment", segment.Body.String()+fmt.Sprint(segment.Header()))
	segmentRequest := fake.lastRequest("segment")
	if segmentRequest.Header.Get("Range") != "bytes=4-7" || segmentRequest.Query.Get("Keep") != "ts" ||
		segmentRequest.Query.Get("api_key") != "" || segmentRequest.Query.Get("Token") != "" {
		t.Fatalf("segment upstream request = %+v", segmentRequest)
	}
	stop := integrationRequestWithHeaders(handler, http.MethodPost,
		"/api/video-hls/"+url.PathEscape(env.moviesLib)+"/movie-001/1/index.m3u8", "", nil, nil)
	if stop.Code != http.StatusNoContent || fake.countKind("encoding") != 1 {
		t.Fatalf("stop playback = %d encodings=%d", stop.Code, fake.countKind("encoding"))
	}
	encodingRequest := fake.lastRequest("encoding")
	if encodingRequest.Method != http.MethodDelete || encodingRequest.Query.Get("DeviceId") == "" || encodingRequest.Query.Get("PlaySessionId") == "" {
		t.Fatalf("ActiveEncodings request = %+v", encodingRequest)
	}

	// Per-connection HLS playback cap: four streams start, the fifth answers
	// the documented 503 sentence, and stopping one frees a slot.
	for index := 1; index <= 4; index++ {
		itemID := fmt.Sprintf("movie-%03d", index)
		start := integrationRequestWithHeaders(handler, http.MethodGet,
			"/api/video-hls/"+url.PathEscape(env.moviesLib)+"/"+itemID+"/1/index.m3u8", "", nil, nil)
		if start.Code != http.StatusOK {
			t.Fatalf("stream %d start = %d %s", index, start.Code, start.Body.String())
		}
	}
	fifth := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-hls/"+url.PathEscape(env.moviesLib)+"/movie-005/1/index.m3u8", "", nil, nil)
	if fifth.Code != http.StatusServiceUnavailable || !strings.Contains(fifth.Body.String(), "Too many Jellyfin streams are open") {
		t.Fatalf("fifth stream = %d %q", fifth.Code, fifth.Body.String())
	}
	if release := integrationRequestWithHeaders(handler, http.MethodPost,
		"/api/video-hls/"+url.PathEscape(env.moviesLib)+"/movie-001/1/index.m3u8", "", nil, nil); release.Code != http.StatusNoContent {
		t.Fatalf("release stream = %d %s", release.Code, release.Body.String())
	}
	afterRelease := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-hls/"+url.PathEscape(env.moviesLib)+"/movie-005/1/index.m3u8", "", nil, nil)
	if afterRelease.Code != http.StatusOK {
		t.Fatalf("stream after release = %d %s", afterRelease.Code, afterRelease.Body.String())
	}
	for index := 1; index <= 5; index++ {
		itemID := fmt.Sprintf("movie-%03d", index)
		_ = integrationRequestWithHeaders(handler, http.MethodPost,
			"/api/video-hls/"+url.PathEscape(env.moviesLib)+"/"+itemID+"/1/index.m3u8", "", nil, nil)
	}

	// Progress: Playing -> Progress -> Stopped + PlayedItems, then PATCH/DELETE
	// and continue=1 merging local rows first and Jellyfin resume rows after.
	progressPut := func(itemID, body string) *httptest.ResponseRecorder {
		return integrationRequestWithHeaders(handler, http.MethodPut,
			"/api/video-progress/"+url.PathEscape(env.moviesLib)+"/"+itemID, body, nil, nil)
	}
	firstWrite := progressPut("movie-001", `{"position_seconds":30,"duration_seconds":5400,"expected_media_revision":"etag-movie-001"}`)
	var progressBody struct {
		PositionSeconds float64 `json:"position_seconds"`
		DurationSeconds float64 `json:"duration_seconds"`
		Finished        bool    `json:"finished"`
		Revision        uint64  `json:"revision"`
	}
	integrationResponseJSON(t, firstWrite, &progressBody, "first progress write")
	if progressBody.PositionSeconds != 30 || progressBody.DurationSeconds != 5400 || progressBody.Finished || progressBody.Revision != 0 {
		t.Fatalf("first progress body = %+v", progressBody)
	}
	if second := progressPut("movie-001", `{"position_seconds":45,"duration_seconds":5400}`); second.Code != http.StatusOK {
		t.Fatalf("second progress write = %d %s", second.Code, second.Body.String())
	}
	finished := progressPut("movie-001", `{"position_seconds":5300,"duration_seconds":5400}`)
	integrationResponseJSON(t, finished, &progressBody, "95% progress write")
	if !progressBody.Finished || progressBody.PositionSeconds != 5300 || progressBody.Revision != 0 {
		t.Fatalf("95%% progress = %+v", progressBody)
	}
	itemAfterProgress := fake.itemSnapshot("movie-001")
	if itemAfterProgress.UserData == nil || !itemAfterProgress.UserData.Played ||
		itemAfterProgress.UserData.PlaybackPositionTicks != int64(5300*10_000_000) {
		t.Fatalf("Jellyfin UserData after progress = %+v", itemAfterProgress.UserData)
	}
	var progressActions []string
	for _, request := range fake.requestsSnapshot() {
		if request.Kind == "progress" || request.Kind == "played" {
			progressActions = append(progressActions, request.Method+" "+request.Path)
		}
	}
	joinedActions := strings.Join(progressActions, "|")
	for _, want := range []string{
		"POST /Sessions/Playing", "POST /Sessions/Playing/Progress", "POST /Sessions/Playing/Stopped",
		"POST /Users/" + fake.userID + "/PlayedItems/movie-001",
	} {
		if !strings.Contains(joinedActions, want) {
			t.Fatalf("missing Jellyfin action %q in %s", want, joinedActions)
		}
	}
	// Passive backwards move is a 409 with nothing written; explicit_seek works.
	beforeConflict := fake.countKind("progress")
	backward := progressPut("movie-001", `{"position_seconds":10,"duration_seconds":5400,"explicit_seek":false}`)
	if backward.Code != http.StatusConflict || !strings.Contains(backward.Body.String(), video.ErrProgressConflict.Error()) || fake.countKind("progress") != beforeConflict {
		t.Fatalf("passive backward = %d %q progress calls=%d", backward.Code, backward.Body.String(), fake.countKind("progress")-beforeConflict)
	}
	if seek := progressPut("movie-001", `{"position_seconds":10,"duration_seconds":5400,"explicit_seek":true}`); seek.Code != http.StatusOK {
		t.Fatalf("explicit seek = %d %s", seek.Code, seek.Body.String())
	}
	if unplayed := integrationRequestWithHeaders(handler, http.MethodPatch,
		"/api/video-progress/"+url.PathEscape(env.moviesLib)+"/movie-001", `{"finished":false}`, nil, nil); unplayed.Code != http.StatusOK {
		t.Fatalf("PATCH finished=false = %d %s", unplayed.Code, unplayed.Body.String())
	}
	if dismissed := integrationRequestWithHeaders(handler, http.MethodPatch,
		"/api/video-progress/"+url.PathEscape(env.moviesLib)+"/movie-001", `{"dismissed":true}`, nil, nil); dismissed.Code != http.StatusOK {
		t.Fatalf("PATCH dismissed=true = %d %s", dismissed.Code, dismissed.Body.String())
	}
	if deleted := integrationRequestWithHeaders(handler, http.MethodDelete,
		"/api/video-progress/"+url.PathEscape(env.moviesLib)+"/movie-001", "", nil, nil); deleted.Code != http.StatusOK {
		t.Fatalf("DELETE progress = %d %s", deleted.Code, deleted.Body.String())
	}
	joinedActions = ""
	for _, request := range fake.requestsSnapshot() {
		if request.Kind == "played" || (request.Method == http.MethodPost && strings.HasSuffix(request.Path, "/HideFromResume")) {
			joinedActions += request.Method + " " + request.Path + "|"
		}
	}
	for _, want := range []string{
		"DELETE /Users/" + fake.userID + "/PlayedItems/movie-001",
		"POST /Users/" + fake.userID + "/Items/movie-001/HideFromResume",
	} {
		if !strings.Contains(joinedActions, want) {
			t.Fatalf("missing PATCH/DELETE action %q in %s", want, joinedActions)
		}
	}

	// Continue merges local Mochil rows first, then Jellyfin resume rows,
	// filters >=95%/zero positions, dedupes and caps at limit.
	localWrite := integrationRequestWithHeaders(handler, http.MethodPut,
		"/api/video-progress/movies/"+url.PathEscape(env.localItemID),
		`{"position_seconds":30,"duration_seconds":100}`, nil, nil)
	if localWrite.Code != http.StatusOK {
		t.Fatalf("local progress write = %d %s", localWrite.Code, localWrite.Body.String())
	}
	resumeMovie := fake.itemSnapshot("movie-050")
	resumeMovie.UserData = &integrationUserData{PlaybackPositionTicks: integrationTicks(120)}
	resumeMovieSeen := resumeMovie
	resumeMovieSeen.UserData = &integrationUserData{PlaybackPositionTicks: integrationTicks(130)}
	resumeNearEnd := fake.itemSnapshot("movie-060")
	resumeNearEnd.UserData = &integrationUserData{PlaybackPositionTicks: integrationTicks(5300)}
	resumeNext := fake.itemSnapshot("movie-051")
	resumeNext.UserData = &integrationUserData{PlaybackPositionTicks: integrationTicks(60)}
	fake.setResumeOverride("view-movies", []integrationItem{resumeMovie, resumeMovieSeen, resumeNearEnd, resumeNext})
	fake.setResumeOverride("view-tv", nil)
	resumeBefore := fake.countKind("resume")
	continueResponse := integrationRequestWithHeaders(handler, http.MethodGet, "/api/video-progress?continue=1&limit=3", "", nil, nil)
	var continueViews []integrationVideoView
	integrationResponseJSON(t, continueResponse, &continueViews, "continue")
	if len(continueViews) != 3 {
		t.Fatalf("continue views = %d %+v", len(continueViews), continueViews)
	}
	if continueViews[0].LibraryID != "movies" || continueViews[0].ID != env.localItemID ||
		continueViews[1].LibraryID != env.moviesLib || continueViews[1].ID != "movie-050" ||
		continueViews[2].LibraryID != env.moviesLib || continueViews[2].ID != "movie-051" {
		t.Fatalf("continue order = %+v", continueViews)
	}
	var resumeRequest integrationRequest
	for _, request := range fake.requestsSnapshot() {
		if request.Kind == "resume" {
			resumeRequest = request
		}
	}
	if resumeRequest.Path != "/Users/"+fake.userID+"/Items/Resume" || resumeRequest.Query.Get("ParentId") != "view-movies" ||
		resumeRequest.Query.Get("MediaTypes") != "Video" || resumeRequest.Query.Get("Limit") != "2" {
		t.Fatalf("resume request = %+v", resumeRequest)
	}
	if fake.countKind("resume") <= resumeBefore {
		t.Fatal("continue did not query Jellyfin resume")
	}
	// Jellyfin ids never enter Mochil's local progress store.
	localProgress, err := video.OpenProgressStore(env.progressFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, saved := range localProgress.List("default") {
		if strings.HasPrefix(saved.LibraryID, jellyfinsource.LibraryIDPrefix) {
			t.Fatalf("Jellyfin progress persisted locally: %+v", saved)
		}
	}

	// Slow upstream: request context timeout becomes the documented plain
	// sentence, and a library refresh recovers the connection state.
	fake.setDelay("movies", 2*time.Second)
	timeoutCtx, cancelTimeout := context.WithTimeout(context.Background(), 500*time.Millisecond)
	slow := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(env.moviesLib), "", nil, timeoutCtx)
	cancelTimeout()
	fake.setDelay("movies", 0)
	if slow.Code != http.StatusServiceUnavailable || !strings.Contains(slow.Body.String(), "Could not reach that Jellyfin server.") {
		t.Fatalf("slow movies = %d %q", slow.Code, slow.Body.String())
	}
	integrationAssertNoSecrets(t, fake, "slow movies", slow.Body.String()+fmt.Sprint(slow.Header()))
	if list := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", nil); !strings.Contains(list.Body.String(), `"status":"unreachable"`) {
		t.Fatalf("status after timeout = %s", list.Body.String())
	}
	refreshed := integrationRequestWithHeaders(handler, http.MethodPost,
		"/api/jellyfin/connections/"+env.connectionID+"/refresh", "", nil, nil)
	if refreshed.Code != http.StatusOK || !strings.Contains(refreshed.Body.String(), `"status":"connected"`) {
		t.Fatalf("refresh after timeout = %d %s", refreshed.Code, refreshed.Body.String())
	}

	// Slow artwork and slow playlist/subtitle hit their documented timeouts
	// with plain 503 sentences.
	fake.setDelay("artwork", 2*time.Second)
	artCtx, cancelArt := context.WithTimeout(context.Background(), 500*time.Millisecond)
	slowArt := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-artwork/"+url.PathEscape(env.moviesLib)+"/movie-002", "", nil, artCtx)
	cancelArt()
	fake.setDelay("artwork", 0)
	if slowArt.Code != http.StatusServiceUnavailable || !strings.Contains(slowArt.Body.String(), "Could not reach that Jellyfin server.") {
		t.Fatalf("slow artwork = %d %q", slowArt.Code, slowArt.Body.String())
	}
	integrationAssertNoSecrets(t, fake, "slow artwork", slowArt.Body.String()+fmt.Sprint(slowArt.Header()))
	fake.setDelay("playlist", 2*time.Second)
	slowPlaylist := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-hls/"+url.PathEscape(env.moviesLib)+"/movie-010/1/index.m3u8", "", nil, nil)
	fake.setDelay("playlist", 0)
	if slowPlaylist.Code != http.StatusServiceUnavailable || !strings.Contains(slowPlaylist.Body.String(), "Could not reach that Jellyfin server.") {
		t.Fatalf("slow playlist = %d %q", slowPlaylist.Code, slowPlaylist.Body.String())
	}
	integrationAssertNoSecrets(t, fake, "slow playlist", slowPlaylist.Body.String()+fmt.Sprint(slowPlaylist.Header()))
	fake.setDelay("subtitle", 2*time.Second)
	slowSubtitle := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-subtitles/"+url.PathEscape(env.moviesLib)+"/movie-010/2.vtt", "", nil, nil)
	fake.setDelay("subtitle", 0)
	if slowSubtitle.Code != http.StatusServiceUnavailable || !strings.Contains(slowSubtitle.Body.String(), "Could not reach that Jellyfin server.") {
		t.Fatalf("slow subtitle = %d %q", slowSubtitle.Code, slowSubtitle.Body.String())
	}

	// Redirects are never followed and answer the documented sentence.
	var evilHits atomic.Int32
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		evilHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer evil.Close()
	fake.setStatus("movies", http.StatusFound, evil.URL+"/landing")
	redirected := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(env.moviesLib), "", nil, nil)
	fake.setStatus("movies", 0, "")
	if redirected.Code != http.StatusBadGateway || !strings.Contains(redirected.Body.String(), "Jellyfin returned a redirect; enter its final URL.") ||
		evilHits.Load() != 0 {
		t.Fatalf("redirect movies = %d %q evilHits=%d", redirected.Code, redirected.Body.String(), evilHits.Load())
	}
	integrationAssertNoSecrets(t, fake, "redirect movies", redirected.Body.String())

	// Upstream 5xx/404-style failures answer plain 502 sentences without body detail.
	fake.setStatus("movies", http.StatusInternalServerError, "")
	upstream500 := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(env.moviesLib), "", nil, nil)
	fake.setStatus("movies", 0, "")
	if upstream500.Code != http.StatusBadGateway || !strings.Contains(upstream500.Body.String(), "Jellyfin returned an unexpected response.") ||
		strings.Contains(upstream500.Body.String(), "upstream-secret-body") {
		t.Fatalf("upstream 500 = %d %q", upstream500.Code, upstream500.Body.String())
	}

	// Oversized subtitles (2 MiB cap) answer 502 without upstream detail.
	oversize := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-subtitles/"+url.PathEscape(env.moviesLib)+"/big-sub/2.vtt", "", nil, nil)
	if oversize.Code != http.StatusBadGateway || !strings.Contains(oversize.Body.String(), "Jellyfin returned an unexpected response.") ||
		strings.Contains(oversize.Body.String(), "upstream") {
		t.Fatalf("oversize subtitle = %d %q", oversize.Code, oversize.Body.String())
	}

	// Login expiry: reject the stored token, verify reauth status, fail fast
	// without further upstream calls, then recover by signing in again.
	fake.rotateToken("integration-token-2")
	hitsBeforeExpiry := len(fake.requestsSnapshot())
	expired := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(env.moviesLib), "", nil, nil)
	if expired.Code != http.StatusBadGateway || !strings.Contains(expired.Body.String(), `"code":"jellyfin_reauth"`) ||
		expired.Code == http.StatusUnauthorized || strings.Contains(expired.Body.String(), "integration-secret-token") {
		t.Fatalf("expired movies = %d %q", expired.Code, expired.Body.String())
	}
	if len(fake.requestsSnapshot()) != hitsBeforeExpiry+1 {
		t.Fatalf("expired movies upstream calls = %d", len(fake.requestsSnapshot())-hitsBeforeExpiry)
	}
	listAfterAuth := jellyfinAPIRequest(handler, http.MethodGet, "/api/jellyfin/connections", "", nil)
	if !strings.Contains(listAfterAuth.Body.String(), `"status":"reauth"`) {
		t.Fatalf("status after token expiry = %s", listAfterAuth.Body.String())
	}
	afterExpiry := len(fake.requestsSnapshot())
	flaggedMovies := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(env.moviesLib), "", nil, nil)
	flaggedArtwork := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/video-artwork/"+url.PathEscape(env.moviesLib)+"/movie-002", "", nil, nil)
	if flaggedMovies.Code != http.StatusBadGateway || !strings.Contains(flaggedMovies.Body.String(), `"code":"jellyfin_reauth"`) ||
		flaggedArtwork.Code != http.StatusBadGateway || !strings.Contains(flaggedArtwork.Body.String(), `"code":"jellyfin_reauth"`) ||
		len(fake.requestsSnapshot()) != afterExpiry {
		t.Fatalf("flagged connection still called Jellyfin: movies=%d %q artwork=%d %q calls=%d",
			flaggedMovies.Code, flaggedMovies.Body.String(), flaggedArtwork.Code, flaggedArtwork.Body.String(), len(fake.requestsSnapshot())-afterExpiry)
	}
	refreshExpired := integrationRequestWithHeaders(handler, http.MethodPost,
		"/api/jellyfin/connections/"+env.connectionID+"/refresh", "", nil, nil)
	if refreshExpired.Code != http.StatusBadGateway || !strings.Contains(refreshExpired.Body.String(), `"code":"jellyfin_reauth"`) {
		t.Fatalf("refresh expired token = %d %q", refreshExpired.Code, refreshExpired.Body.String())
	}
	reauthed := jellyfinAPIRequest(handler, http.MethodPost, "/api/jellyfin/connections",
		fmt.Sprintf(`{"server_url":%q,"username":%q,"password":%q}`, fake.server.URL, fake.username, fake.password), nil)
	if reauthed.Code != http.StatusCreated || !strings.Contains(reauthed.Body.String(), `"id":"`+env.connectionID+`"`) ||
		!strings.Contains(reauthed.Body.String(), `"status":"connected"`) {
		t.Fatalf("re-auth = %d %s", reauthed.Code, reauthed.Body.String())
	}
	recovered := integrationRequestWithHeaders(handler, http.MethodGet,
		"/api/videos?library="+url.QueryEscape(env.moviesLib)+"&limit=1", "", nil, nil)
	if recovered.Code != http.StatusOK || len(fake.requestsSnapshot()) == afterExpiry {
		t.Fatalf("movies after re-auth = %d %s", recovered.Code, recovered.Body.String())
	}

	// Every upstream request used the header shape, never a query credential
	// or Authorization header, and no response or log leaked a secret.
	for _, request := range fake.requestsSnapshot() {
		if request.Header.Get("Authorization") != "" {
			t.Fatalf("upstream request %s %s used Authorization header", request.Method, request.Path)
		}
		if request.Query.Get("api_key") != "" || request.Query.Get("Token") != "" {
			t.Fatalf("upstream request %s %s carried query credential: %v", request.Method, request.Path, request.Query)
		}
	}
	for _, forbidden := range []string{"integration-secret-token", "integration-token-2", fake.password} {
		if strings.Contains(env.logs.String(), forbidden) {
			t.Fatalf("logs leaked %q: %s", forbidden, env.logs.String())
		}
	}
	if stored, raw := readStoredJellyfin(t, filepath.Dir(env.progressFile)); len(stored.Accounts["default"]) != 1 ||
		!strings.Contains(string(raw), "integration-token-2") {
		t.Fatalf("store after re-auth = %#v", stored)
	}
}
