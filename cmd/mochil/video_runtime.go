package main

import (
	"path/filepath"
	"time"

	"mochil/internal/jellyfinsource"
	"mochil/internal/video"
	"mochil/internal/web"
)

// newVideoServices constructs the optional video runtime. It is called by the
// web handler only when the video module is effective, so a books-only install
// without Jellyfin connections never runs ffmpeg probes or creates video cache
// directories.
func newVideoServices(runtime runtimeConfig) *web.VideoServices {
	subtitles, _ := video.NewFFmpegSubtitleExtractor(env("MOCHIL_FFMPEG", "ffmpeg"), 45*time.Second)
	// Image-based (PGS) subtitle tracks, extracted once into cached cue images; see internal/video/subtitle_images.go.
	subtitleImages, _ := video.NewSubtitleImageStore(filepath.Join(runtime.cacheDirectory, "video-subtitles"), env("MOCHIL_FFMPEG", "ffmpeg"), env("MOCHIL_FFPROBE", "ffprobe"))
	hls, _ := video.NewHLSStore(filepath.Join(runtime.cacheDirectory, "video-hls"), env("MOCHIL_FFMPEG", "ffmpeg"), int64(envInt("MOCHIL_HLS_CACHE_MB", 4096))<<20, 2, envInt("MOCHIL_HLS_MAX_HEIGHT", 1080), env("MOCHIL_VAAPI_DEVICE", "/dev/dri/renderD128"))
	videoArtwork, _ := video.NewArtworkStore(filepath.Join(runtime.cacheDirectory, "video-artwork"), env("MOCHIL_FFMPEG", "ffmpeg"), int64(envInt("MOCHIL_VIDEO_ARTWORK_CACHE_MB", 1024))<<20, 2)
	videoPreviews, _ := video.NewPreviewStore(filepath.Join(runtime.cacheDirectory, "video-previews"), env("MOCHIL_FFMPEG", "ffmpeg"), int64(envInt("MOCHIL_VIDEO_PREVIEW_CACHE_MB", 512))<<20, 2)
	return &web.VideoServices{
		Subtitles:      subtitles,
		SubtitleImages: subtitleImages,
		HLS:            hls,
		VideoArtwork:   videoArtwork,
		VideoPreviews:  videoPreviews,
	}
}

// jellyfinConnectionsPresent reports whether any account already has a stored
// Jellyfin connection, so the boot module state matches the running server.
func jellyfinConnectionsPresent(cacheDirectory string) bool {
	if cacheDirectory == "" {
		return false
	}
	store, err := jellyfinsource.Open(filepath.Join(cacheDirectory, "jellyfin-connections.json"))
	if err != nil {
		return false
	}
	return store.HasConnections()
}
