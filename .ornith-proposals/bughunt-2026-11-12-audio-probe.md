# BoboBooks Bug-Hunt — internal/audio/probe.go + quality.go

## Files read
- /mnt/data/DEV/opds/internal/audio/probe.go (221 lines, all pages)
- /mnt/data/DEV/opds/internal/audio/quality.go (192 lines, all pages)

## Functions checked
probe.go: NewFFProber, Probe, parseProbeOutput, parseBoundedInt, parseAudioYear, parseAudioBitrate, parseSeriesIndex, firstTag, parseReplayGain, parseR128Gain, parseReplayPeak.
quality.go: InspectQuality, qualityAlbumFolder, albumHasEmbeddedArtwork, (*QualityReport).add, inspectDuplicateTracks, likelyFileCopies, normalizedCopyStem, inconsistentAlbumFields, albumIdentity, albumDisplayName, unknownAudioValue, normalizedAudioValue.
vet + go test ./internal/audio/ — both clean (tests cached/pass).

## Finding
No bug found.

## What I ruled out (with triggering sequences / caller checks)
- Probe exec timeout (probe.go:47-58): context.WithTimeout + CommandContext; on deadline Run kills ffmpeg and returns ctx.Err() (DeadlineExceeded); on success defer cancel() fires. No leak — ffmpeg dies on SIGTERM/SIGINT, Wait() returns. No goroutine leak.
- output.Len() > 1<<20 (probe.go:59): output is a fully-buffered bytes.Buffer (no truncation); check only rejects oversized payloads, returns error. Fine.
- parseSeriesIndex strip loop (probe.go:168-170): leading loop strips via value=value[1:], len strictly decreases (terminates); '<'/ '>' vs '0'/'9' and '.' handled; '.' short-circuits the strip. Tests cover "3.5","Book 12","Volume 2.0 extra","0","NaN","1000001". No panic, no infinite loop.
- parseBoundedInt/bitrate/year overflow: Atoi/ParseInt with error path returns 0 on overflow/out-of-range. "99999999999999999999" → error → 0. Bounded per tests.
- quality.go albums map iteration (go.129): order nondeterministic but report.Issues is sorted deterministically at end (code, then lowercased Title). Deterministic output regardless of map order.
- tracks[0] index access (quality.go:49-53): albums[key] only populated via append, so every group has >=1 item; tracks[0] safe.
- artwork sidecar dedup (quality.go:50-55): artworkFolders keyed by qualityAlbumFolder == group key (all items in a group share the folder), so per-folder dedup == per-album dedup. AlbumHasEmbeddedArtwork(tracks) is checked for the whole group before any sidecar callback (test confirms 0 calls when embedded artwork present); callback closed in caller music_quality_http.go.
- inspectDuplicateTracks path slice (quality.go:110-114): pathCount=min(len,8); duplicates[:pathCount] bounded; no OBR.
- Probe error path: on non-timeout failure returns trimmed stderr (probe.go:57); ctx.Err() nil there so no false timeout. Caller probeContained (store.go:307) wraps in recover to swallow panics.
- parseSeriesIndex edge "0" and "1000001" return false via number<=0 and number>1_000_000 bounds respectively — matches tests.

No concrete triggering sequence for any race, leak, nil-deref, unchecked error, or off-by-one.
