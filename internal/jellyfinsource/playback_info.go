package jellyfinsource

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

type playbackInfoRequest struct {
	UserID              string                `json:"UserId"`
	MaxStreamingBitrate int64                 `json:"MaxStreamingBitrate,omitempty"`
	MediaSourceID       string                `json:"MediaSourceId,omitempty"`
	AudioStreamIndex    int                   `json:"AudioStreamIndex"`
	EnableDirectPlay    bool                  `json:"EnableDirectPlay"`
	EnableDirectStream  bool                  `json:"EnableDirectStream"`
	EnableTranscoding   bool                  `json:"EnableTranscoding"`
	DeviceProfile       playbackDeviceProfile `json:"DeviceProfile"`
}

type playbackDeviceProfile struct {
	MaxStreamingBitrate int64                        `json:"MaxStreamingBitrate,omitempty"`
	DirectPlayProfiles  []any                        `json:"DirectPlayProfiles"`
	TranscodingProfiles []playbackTranscodingProfile `json:"TranscodingProfiles"`
	CodecProfiles       []any                        `json:"CodecProfiles"`
	SubtitleProfiles    []any                        `json:"SubtitleProfiles"`
	ContainerProfiles   []any                        `json:"ContainerProfiles"`
}

type playbackTranscodingProfile struct {
	Container           string `json:"Container"`
	Type                string `json:"Type"`
	VideoCodec          string `json:"VideoCodec"`
	AudioCodec          string `json:"AudioCodec"`
	Protocol            string `json:"Protocol"`
	Context             string `json:"Context"`
	MaxAudioChannels    string `json:"MaxAudioChannels,omitempty"`
	MinSegments         int    `json:"MinSegments,omitempty"`
	BreakOnNonKeyFrames bool   `json:"BreakOnNonKeyFrames"`
}

type playbackInfoResponse struct {
	PlaySessionID string           `json:"PlaySessionId"`
	MediaSources  []mediaSourceDTO `json:"MediaSources"`
}

type playbackInfoResult struct {
	PlaySessionID  string
	MediaSourceID  string
	TranscodingURL string
	Source         mediaSourceDTO
}

// playbackMaxBitrate converts the Android client's kbps caps (High 8,000,
// Medium 4,000, Low 1,500; Maximum has no ceiling) to Jellyfin's bits-per-second
// MaxStreamingBitrate field.
func playbackMaxBitrate(quality string) int64 {
	switch quality {
	case "high":
		return 8_000_000
	case "medium":
		return 4_000_000
	case "low":
		return 1_500_000
	default:
		return 0
	}
}

// fetchPlaybackInfo asks Jellyfin for its playback sources. A source that
// supports transcoding and carries a non-blank TranscodingUrl is preferred and
// returned as before. When the server offers none (a direct-play-only bridge),
// the chosen direct source is returned with an empty TranscodingURL so the
// caller can fall back to Mochil's own HLS transcode of Jellyfin's direct
// stream.
func (s *Service) fetchPlaybackInfo(ctx context.Context, connection Connection, itemID string, audioIndex int, quality, sourceID string) (playbackInfoResult, error) {
	bitrate := playbackMaxBitrate(quality)
	sourceID = strings.TrimSpace(sourceID)
	payload, err := json.Marshal(playbackInfoRequest{
		UserID:              connection.JellyfinUserID,
		MaxStreamingBitrate: bitrate,
		MediaSourceID:       sourceID,
		AudioStreamIndex:    audioIndex,
		EnableDirectPlay:    false,
		EnableDirectStream:  false,
		EnableTranscoding:   true,
		DeviceProfile: playbackDeviceProfile{
			MaxStreamingBitrate: bitrate,
			DirectPlayProfiles:  []any{},
			TranscodingProfiles: []playbackTranscodingProfile{{
				Container:        "ts",
				Type:             "Video",
				VideoCodec:       "h264",
				AudioCodec:       "aac",
				Protocol:         "hls",
				Context:          "Streaming",
				MaxAudioChannels: "2",
				MinSegments:      1,
			}},
			CodecProfiles:     []any{},
			SubtitleProfiles:  []any{},
			ContainerProfiles: []any{},
		},
	})
	if err != nil {
		return playbackInfoResult{}, ErrUpstreamResponse
	}
	requestContext, cancel := context.WithTimeout(ctx, s.playlistRequestTimeout())
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodPost,
		connection.ServerURL+"/Items/"+url.PathEscape(itemID)+"/PlaybackInfo", bytes.NewReader(payload))
	if err != nil {
		return playbackInfoResult{}, ErrUpstreamUnreachable
	}
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Emby-Authorization", AuthorizationHeader(connection.DeviceID, s.client.version, connection.AccessToken))
	body, err := s.client.doJSON(request)
	if err != nil {
		return playbackInfoResult{}, err
	}
	var decoded playbackInfoResponse
	if json.Unmarshal(body, &decoded) != nil {
		return playbackInfoResult{}, ErrUpstreamResponse
	}
	baseParsed, parseErr := url.Parse(connection.ServerURL)
	if parseErr != nil {
		return playbackInfoResult{}, ErrUpstreamResponse
	}
	playSession := strings.TrimSpace(decoded.PlaySessionID)
	if len(playSession) > 200 {
		playSession = playSession[:200]
	}
	if sourceID != "" {
		for _, source := range decoded.MediaSources {
			if strings.TrimSpace(source.ID) != sourceID {
				continue
			}
			if source.SupportsTranscoding && strings.TrimSpace(source.TranscodingURL) != "" {
				return resolvePlaybackTranscoding(connection, baseParsed, source, playSession)
			}
			// The requested version is direct-only (or has no transcode
			// target): return that exact source for Mochil's own fallback
			// transcode. Never substitute another MediaSource.
			return playbackInfoResult{
				PlaySessionID: playSession,
				MediaSourceID: sourceID,
				Source:        source,
			}, nil
		}
		return playbackInfoResult{}, ErrNotFound
	}
	for _, source := range decoded.MediaSources {
		if !source.SupportsTranscoding || strings.TrimSpace(source.TranscodingURL) == "" {
			continue
		}
		return resolvePlaybackTranscoding(connection, baseParsed, source, playSession)
	}
	var selected *mediaSourceDTO
	for index := range decoded.MediaSources {
		if decoded.MediaSources[index].SupportsDirectPlay {
			selected = &decoded.MediaSources[index]
			break
		}
	}
	if selected == nil && len(decoded.MediaSources) > 0 {
		selected = &decoded.MediaSources[0]
	}
	if selected == nil {
		return playbackInfoResult{}, ErrUpstreamResponse
	}
	sourceID = strings.TrimSpace(selected.ID)
	if len(sourceID) > 512 {
		sourceID = sourceID[:512]
	}
	return playbackInfoResult{
		PlaySessionID: playSession,
		MediaSourceID: sourceID,
		Source:        *selected,
	}, nil
}

func resolvePlaybackTranscoding(connection Connection, baseParsed *url.URL, source mediaSourceDTO, playSession string) (playbackInfoResult, error) {
	resolved, resolveErr := resolveJellyfinURL(connection.ServerURL, strings.TrimSpace(source.TranscodingURL))
	if resolveErr != nil {
		return playbackInfoResult{}, ErrUpstreamResponse
	}
	if !sameOrigin(resolved, baseParsed) {
		return playbackInfoResult{}, ErrUpstreamResponse
	}
	sanitized, sanitizeErr := sanitizeJellyfinURL(resolved)
	if sanitizeErr != nil {
		return playbackInfoResult{}, ErrUpstreamResponse
	}
	sourceID := strings.TrimSpace(source.ID)
	if len(sourceID) > 512 {
		sourceID = sourceID[:512]
	}
	return playbackInfoResult{
		PlaySessionID:  playSession,
		MediaSourceID:  sourceID,
		TranscodingURL: sanitized.String(),
		Source:         source,
	}, nil
}
