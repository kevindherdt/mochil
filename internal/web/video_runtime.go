package web

import "mochil/internal/video"

// VideoServices is the optional video runtime: transcode HLS, subtitle
// extraction and generated artwork. The process builds it only when the video
// module is effective, so an install without video libraries or Jellyfin
// connections pays nothing for it.
type VideoServices struct {
	Subtitles      video.SubtitleExtractor
	SubtitleImages *video.SubtitleImageStore
	HLS            *video.HLSStore
	VideoArtwork   *video.ArtworkStore
	VideoPreviews  *video.PreviewStore
}

// Close releases the background pools owned by this runtime.
func (v *VideoServices) Close() {
	if v == nil {
		return
	}
	if v.VideoArtwork != nil {
		v.VideoArtwork.Close()
	}
	if v.VideoPreviews != nil {
		v.VideoPreviews.Close()
	}
	if v.HLS != nil {
		v.HLS.Close()
	}
}

func (m *multiServer) videoState() *VideoServices {
	if services := m.video.Load(); services != nil {
		return services
	}
	return &VideoServices{}
}

func (m *multiServer) installVideoServices(services *VideoServices) {
	if services == nil {
		return
	}
	m.video.Store(services)
	if m.jellyfinSource != nil {
		m.jellyfinSource.SetVideoResources(services.HLS)
	}
}

// ensureVideoServices constructs the video runtime at most once. A failed
// constructor is treated the same as construction at boot: the affected video
// feature answers unavailable instead of retrying a binary lookup per request.
func (m *multiServer) ensureVideoServices() {
	if m.video.Load() != nil || m.videoFactory == nil {
		return
	}
	m.videoInitMu.Lock()
	defer m.videoInitMu.Unlock()
	if m.video.Load() != nil || m.videoInitTried {
		return
	}
	m.videoInitTried = true
	m.installVideoServices(m.videoFactory())
}

func (m *multiServer) hasJellyfinVideoConnection() bool {
	return m.jellyfinSource != nil && m.jellyfinSource.HasConnections()
}

// videoModuleOn is the effective video switch. An explicit setting wins; a
// local video library or any account's Jellyfin connection needs the module;
// otherwise it stays off so no video resources start.
func (m *multiServer) videoModuleOn() bool {
	if m.cfg.ExplicitModules != nil {
		if explicit, ok := m.cfg.ExplicitModules["video"]; ok {
			if !explicit {
				return false
			}
			m.ensureVideoServices()
			return true
		}
	}
	base := m.cfg.Modules
	if m.cfg.BaseModules != nil {
		base = m.cfg.BaseModules
	}
	if m.cfg.moduleOnMap(base, "video") {
		m.ensureVideoServices()
		return true
	}
	if m.hasJellyfinVideoConnection() {
		m.ensureVideoServices()
		return true
	}
	return false
}
