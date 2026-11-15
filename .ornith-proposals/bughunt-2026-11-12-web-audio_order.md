# File paths
internal/web/audio_order.go
internal/web/audio_playlist_summary.go

# Functions checked
audio_order.go:
  audioItemLess (all cases: recent, oldest, title, artist, album, series, default/podcast)
  compareAudioLabels
audio_playlist_summary.go:
  audioPlaylistSummary (struct)
  audioPlaylistSummaries (struct)
  (*multiServer).writePlaylistSummaries

# Finding
No bug found.

What I ruled out:
- audioOrder comparator consistency: every branch in audioItemLess returns early or falls
  through to `compareAudioLabels(a.Title, b.Title)` + `a.ID < b.ID` tie-break, so the
  function is antisymmetric and yields a total order in every mode (title/recent/oldest/
  artist/album/series/default). The identity tie-break (unique IDs) prevents both
  less(a,b) and less(b,a) from being true. TestPreparedAudioTitlesPreserveAllSortModes
  compares every mode against the reference `sort` for music/audiobooks/podcast and passes.
- Series-mode zero-index handling (SeriesIndex==0 falling back to Track, and the
  `ai==0`/`bi==0` returns) is antisymmetric and validated by
  TestAudioItemLessOrdersAudioBookSeriesAndVolumesNaturally and
  TestAudioSeriesArticleAndNumericVariantsStillUseVolumeOrder.
- writePlaylistSummaries: `ArtworkURLs` is pre-allocated with make([]string,0,4), so it is
  non-nil even for empty playlists (satisfies the detail-view `ArtworkURLs != nil` contract
  and the empty-account test). ItemCount counts every valid music entry while artwork previews
  are intentionally bounded at 4 with dedup (per the in-code comment and
  TestAudioPlaylistSummariesBoundArtworkAndPreserveCounts). No leak, no unchecked error, no
  nil-deref: library lookup and library.Audio.Item are both guarded by `ok`.

# Proposed diff
None.

# Why it is safe
Both functions are read-only comparison/serialization logic fully covered by existing tests,
`go vet` is clean, and no concrete triggering sequence for a defect exists.
