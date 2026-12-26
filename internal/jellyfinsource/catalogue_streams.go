package jellyfinsource

import (
	"strconv"
	"strings"

	"mochil/internal/video"
)

func streamTitle(stream mediaStreamDTO) string {
	if title := strings.TrimSpace(stream.DisplayTitle); title != "" {
		return title
	}
	return strings.TrimSpace(stream.Title)
}

func mediaStreamsFor(source mediaSourceDTO) ([]video.VideoStream, []video.AudioStream, []video.SubtitleStream) {
	var videoStreams []video.VideoStream
	var audioStreams []video.AudioStream
	var subtitles []video.SubtitleStream
	for _, stream := range source.MediaStreams {
		switch strings.ToLower(strings.TrimSpace(stream.Type)) {
		case "video":
			videoStreams = append(videoStreams, video.VideoStream{
				Index:  stream.Index,
				Codec:  strings.TrimSpace(stream.Codec),
				Width:  stream.Width,
				Height: stream.Height,
			})
		case "audio":
			audioStreams = append(audioStreams, video.AudioStream{
				Index:    stream.Index,
				Codec:    strings.TrimSpace(stream.Codec),
				Language: strings.TrimSpace(stream.Language),
				Title:    streamTitle(stream),
				Channels: stream.Channels,
				Default:  stream.IsDefault,
			})
		case "subtitle":
			// Image tracks (PGS/VOBSUB) are omitted exactly like the Android
			// client: they cannot be handed to the player as text. When the
			// server omits IsTextSubtitleStream, decide from the codec with
			// the same rule subtitle extraction uses.
			if stream.IsTextSubtitleStream != nil {
				if !*stream.IsTextSubtitleStream {
					continue
				}
			} else if !isTextSubtitleCodec(stream.Codec) {
				continue
			}
			subtitles = append(subtitles, video.SubtitleStream{
				Index:    stream.Index,
				Codec:    strings.TrimSpace(stream.Codec),
				Language: strings.TrimSpace(stream.Language),
				Title:    streamTitle(stream),
				Default:  stream.IsDefault,
				Forced:   stream.IsForced,
				Text:     true,
			})
		}
	}
	return videoStreams, audioStreams, subtitles
}

// mediaSourceVersions maps an item's MediaSources onto short picker entries.
// It returns nil for a single-source item (the common case) so clients keep
// picking the default source. Empty IDs are skipped and the list is bounded.
func mediaSourceVersions(sources []mediaSourceDTO) []MediaSourceVersion {
	if len(sources) < 2 {
		return nil
	}
	versions := make([]MediaSourceVersion, 0, min(len(sources), maximumMediaSourceSources))
	seen := map[string]bool{}
	for _, source := range sources {
		id := strings.TrimSpace(source.ID)
		if id == "" || len(id) > 512 || seen[id] {
			continue
		}
		seen[id] = true
		versions = append(versions, MediaSourceVersion{
			ID:    id,
			Label: mediaSourceLabel(source, len(versions)+1),
		})
		if len(versions) >= maximumMediaSourceSources {
			break
		}
	}
	if len(versions) < 2 {
		return nil
	}
	return versions
}

func mediaSourceLabel(source mediaSourceDTO, ordinal int) string {
	lines := make([]string, 0, 4)
	for _, line := range strings.Split(source.Name, "\n") {
		collapsed := strings.Join(strings.Fields(line), " ")
		if collapsed != "" {
			lines = append(lines, collapsed)
		}
	}
	label := strings.Join(lines, " · ")
	if label == "" {
		label = strings.TrimSpace(source.Container)
	}
	if label == "" {
		label = "Version " + strconv.Itoa(ordinal)
	}
	runes := []rune(label)
	if len(runes) > maximumVersionLabelRunes {
		label = strings.TrimSpace(string(runes[:maximumVersionLabelRunes-1])) + "…"
	}
	return label
}
