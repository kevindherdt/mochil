package web

import (
	"net/http"

	"opdshelf/internal/health"
	"opdshelf/internal/jobs"
)

func (m *multiServer) healthSnapshot() health.Snapshot {
	shelves := make([]health.Shelf, 0, len(m.libraries))
	for _, library := range m.libraries {
		count, ready := 0, false
		switch {
		case library.Store != nil:
			count, ready = len(library.Store.Books()), true
		case library.Video != nil:
			count, ready = len(library.Video.Items()), true
		case library.Audio != nil:
			count, ready = len(library.Audio.Items()), true
		case library.Documents != nil:
			count, ready = len(library.Documents.Items()), true
		}
		shelves = append(shelves, health.Shelf{ID: library.ID, Kind: library.Kind, Items: count, Ready: ready})
	}
	queues := map[string]health.JobQueue{}
	if m.backgroundJobs != nil {
		queues["background"] = summarizeJobs(m.backgroundJobs.Snapshot())
	}
	if m.podcastDownloads != nil {
		queues["podcast-downloads"] = summarizeJobs(m.podcastDownloads.Jobs())
	}
	if m.hls != nil {
		queues["video-transcoding"] = summarizeJobs(m.hls.Jobs())
	}
	if m.audioHLS != nil {
		queues["audio-transcoding"] = summarizeJobs(m.audioHLS.Jobs())
	}
	if m.audioAnalysis != nil {
		queues["audio-analysis"] = summarizeJobs(m.audioAnalysis.Jobs())
	}
	if m.runtimeJobs != nil {
		queues["library-scans"] = summarizeJobs(m.runtimeJobs.Snapshot())
	}
	return health.Snapshot{Shelves: shelves, Services: map[string]bool{"settings": m.settingsService.Available(), "wiki": m.wiki != nil, "kosync": m.kosync != nil || m.kosyncRemote != nil, "transcoding": m.hls != nil || m.audioHLS != nil, "podcasts": m.podcasts != nil, "background_jobs": m.backgroundJobs != nil}, Jobs: queues}
}

func summarizeJobs(states []jobs.State) health.JobQueue {
	var queue health.JobQueue
	for _, state := range states {
		switch state.Status {
		case "queued":
			queue.Queued++
		case "running":
			queue.Running++
		case "ready":
			queue.Ready++
		case "failed":
			queue.Failed++
		case "canceled":
			queue.Canceled++
		}
	}
	return queue
}

func (m *multiServer) apiHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, m.health.Report())
}
