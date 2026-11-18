# BoboBooks Bug-Hunt Index

## Notes (older)

Mode B: no concrete runtime bug found across `internal/audio`, `internal/video`, and `internal/web` packages. One small test added for the passive-checkpoint auto-complete threshold at 98% in `internal/audio/progress.go` — `TestPassiveCheckpointAt98PercentAutoCompletes` and `TestPassiveCheckpointJustBelow98PercentStaysFinishedFalse` — both passing, confirmed with `go test -race ./internal/audio/`. The proposal file `bugfix-attempt-2026-11-11.md` is the only artifact; `INDEX.md` is a new file recording the rotation pool.

| date | area | file | status |
|------|------|------|--------|
| 2026-11-11 | internal/audio | `internal/audio/progress.go` (Put auto-complete threshold) | pending (test added, `bugfix-attempt-2026-11-11.md`) |
| 2026-11-11 | internal/video | `internal/video/progress.go`, `internal/video/preferences.go` | pending (no bug found; audit complete) |
| 2026-11-11 | internal/audio | `internal/audio/state_io.go` | pending (no bug found) |
| 2026-11-11 | internal/video | `internal/video/automatch.go`, `internal/video/preferences.go`, `internal/video/probe.go`, `internal/video/subtitle.go` | pending (no bug found) |
| 2026-11-12 | narration, notepolish | bughunt-2026-11-12-narration-wav-notepolish.md | clean |
| 2026-11-12 | opf, podcast | bughunt-2026-11-12-opf-podcast.md | clean |
| 2026-11-12 | podcast | bughunt-2026-11-12-podcast-download.go.md | clean |
| 2026-11-12 | internal/podcast | bughunt-2026-11-12-podcast-outbound.go-rss.go.md | clean |
| 2026-11-12 | internal/podcast | bughunt-2026-11-12-podcast-store.go.md | clean |
| 2026-11-12 | internal/query | bughunt-2026-11-12-query-books.go.md | clean |
| 2026-11-12 | query | bughhunt-2026-11-12-query-books_order-projections.md | clean |
| 2026-11-12 | query, reading | bughunt-2026-11-12-query-service-reading-model.md | clean |
| 2026-11-12 | reading | bughunt-2026-11-12-reading-observe-query.md | clean |
| 2026-11-12 | reading | bughunt-2026-11-12-reading-state_clone.md | clean |
| 2026-11-12 | reading | bughunt-2026-11-12-reading-store-sync.md | clean |
| 2026-11-12 | internal/readpos | bughunt-2026-11-12-readpos-anchor.go.md | clean |
| 2026-11-12 | internal/readpos | bughunt-2026-11-12-readpos-dom.md | clean |
| 2026-11-12 | internal/readpos | bughunt-2026-11-12-readpos-epub.go.md | clean |
| 2026-11-12 | internal/readpos + internal/safely | bughunt-2026-11-12-readpos-xpointer.md | clean |
| 2026-11-12 | settings | bughunt-2026-11-12-settings.md | clean |
| 2026-11-12 | transcode | bughunt-2026-11-12-transcode-cache.md | CONFIRMED + fixed in 8ac8ded (reproduced; regression test added) |
| 2026-11-12 | transcode | bughunt-2026-11-12-transcode-engine.go.md | clean |
| 2026-11-12 | transfer,transcode | bughunt-2026-11-12-transfer.md | clean |
| 2026-11-12 | vaultwriter | bughunt-2026-11-12-vaultwriter-attachment_linked_move.md | clean |
2026-11-12 | internal/vaultwriter, internal/video | bughunt-2026-11-12-vaultwriter-writer.md | clean |
| 2026-11-12 | internal/video | bughunt-2026-11-12-video-artwork.go-episode.go.md | clean |
| 2026-11-12 | internal/video | bughunt-2026-11-12-video-hls.go-hls_cache.go.md | clean |
| 2026-11-12 | internal/video | bughunt-2026-11-12-video-hls_stop.go-item.go.md | clean |
| 2026-11-12 | video | bughunt-2026-11-12-video-metadata.go.md | clean |
| 2026-11-12 | internal/video | bughunt-2026-11-12-video-quality.go-sidecar.go.md | clean |
| 2026-11-12 | internal/video, internal/web | bughunt-2026-11-12-video_store-web_account_delete.md | clean |
| 2026-11-12 | internal/web | bughunt-2026-11-12-web-account_export-account_http.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-account_identity.go | clean |
| 2026-11-12 | internal/web | bughunt-2026-11-12-web-android_audio-android_crash_report.md | clean |
| 2026-11-12 | internal/web | bughunt-2026-11-12-web-android_devices.go.md | clean |
| 2026-11-12 | internal/web | bughunt-2026-11-12-web-android_devices.go.md | clean || 2026-11-12 | web | bughunt-2026-11-12-web-android_diagnostic_store-android_distribution.md | clean |
| 2026-11-12 | internal/web | bughunt-2026-11-12-web-android_hermes-android_home.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-android_pairing.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-annotation_http.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-audio_collection_download.md | clean |
| 2026-11-12 | internal/web | bughunt-2026-11-12-web-audio_cursor-audio_delivery_http.md | clean |
| 2026-11-12 | internal/web | bughunt-2026-11-12-web-audio_group_order.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-audio_order.md | clean |
| 2026-11-12 | internal/web | bughunt-2026-11-12-web-audio_delivery_http.md | CONFIRMED + fixed in 1dc62de (503 reproduced on 30 min + 2 h tracks; regression test added). NOTE: run 17 found it but was cut off by the timeout before marking files; the re-review `web-audio_cursor-audio_delivery_http.md` then said "clean" (a false negative) |
| 2026-11-12 | internal/web | bughunt-2026-11-12-web-audio_playlist_visible_edit.go.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-audio_progress_http.go.md | clean |
| 2026-11-12 | internal/web | bughunt-2026-11-12-web-avatar_http.go.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-avatar_textures.go | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-collections_change.go-collections.go.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-compress-contained.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-cover_cache-diagnostics.md | clean |
| 2026-11-12 | internal/web | bughunt-2026-11-12-web-document_cursor-document_http.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-external_library_http-folder_browser.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-hardcover_links.go.md | clean || 2026-11-12 | web | bughunt-2026-11-12-web-hardcover_links.go.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-hardcover_progress.go-hardcover_rating.go.md | clean |
| 2026-11-12 | internal/web | bughunt-2026-11-12-web-hardcover.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-health_http.go.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-hermes.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-hermes_library.go.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-hermes_plays.go.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-hermes_stream.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-import_matching.go.md | clean |
| 2026-11-12 | web | bughunt-2026-11-12-web-jellyfin_http.md | clean |
| 2026-11-13 | document, webpub | bughunt-2026-11-13-document-kosync.md | CONFIRMED (16 findings: 11 reproduced, 5 by trace) — 13 fixed (7dd1cb4, 36085bb, 2b06289, e4e2e8f), 3 open |
| 2026-11-13 | web | bughunt-2026-11-13-document-kosync.md | CONFIRMED (kosync digest, editor cache/undo) — FIXED (digest prune 3f4ba56, waiting per user e4e2e8f, undo 36085bb) |
| 2026-11-13 | webpub, document | bughunt-2026-11-13-document-kosync.md | CONFIRMED + fixed in 2b06289 (TOC label text loss, fragment-only TOC links, RTF surrogate pairs; web 2026.11.72) |
- code-review-2026-11-13-round2.md — second review pass after today's fixes; 8 fixed in 2926c81, 4 open with fix sketches.
| 2026-11-14 | webpub, document | bughunt-2026-11-14-webpub-overlay-graph.md | CONFIRMED (2 reproduced) + fixed in this run (web 2026.11.91): overlay encoded-# hrefs, .markdown graph pages |
| 2026-11-14 | web (koreader, video) | bughunt-2026-11-14-paging-overflow.md | CONFIRMED (2 reproduced) + fixed in this run (web 2026.11.92): collections page and TMDB match offset+limit overflow panics |
| 2026-11-15 | web (opds, koreader) | bughunt-2026-11-15-continue-definition-drift.md | CONFIRMED (2 reproduced) + fixed in this run (web 2026.11.99): OPDS Continue Reading feed/nav listed unread and parked books; KOReader stats counted them as in progress |
| 2026-11-16 | web (document, vault) | bughunt-2026-11-16-wikilink-prose.md | CONFIRMED (2 reproduced) + fixed in this run (web 2026.11.106): backlinks/graph counted [[links]] inside code; an unmatched [[ swallowed the link after it |
| 2026-11-17 | internal/reading, internal/web | bughunt-2026-11-17-audit.md | clean (no defect) — read `internal/reading/persist.go`, `internal/web/{catalog_view,page_window,wiki_http,modules_http,jellyfin_lockout,library_transfer_journal}.go`; every open marker left in the 2026-11-13 proposal was verified against the commit that fixed it |
| 2026-11-18 | web (static) | bughunt-2026-11-18-jump-back-in-series.md | CONFIRMED (2 reproduced) + fixed in dac1561 (web 2026.11.123): Jump back in mixed ms/second timestamps; a stale earlier Series page could prepend another shelf's rows |
