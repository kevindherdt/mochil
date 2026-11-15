# Bug-hunt: internal/ingest (embedded.go + embed.go)

## Files read
- /mnt/data/DEV/opds/internal/ingest/embedded.go (235 lines, read top to bottom)
- /mnt/data/DEV/opds/internal/ingest/embed.go (304 lines, read top to bottom)

## Functions checked
embedded.go: ReadEmbedded, ParseOPF, parseIndex, rootfile, readZipEntry, usable, Combine, overlapping.
embed.go: EmbedMetadata, embedEPUB, writeEPUBWithPackage, verifyEmbedded, trimmed, embedInPackage, sortedKeys, hasAttribute, dropRefinements.

## Verification
- `go vet ./internal/ingest/` → clean (no output).
- `go test -count=1 ./internal/ingest/` → ok (fresh, not cached).
- The one area worth a second look: `embedInPackage` destructures `metadataElement.FindStringSubmatchIndex` via
  `document[match[2]:match[3]] … document[match[10]:match[11]]`. The regex has 5 capturing groups, so
  FindStringSubmatchIndex returns 12 elements (whole + 5 pairs); indices 2..11 map cleanly to groups 1..5's
  start/end. Empirically confirmed with a scratch program: a real metadata string yields 12 indices and every
  slice produced the correct token. No out-of-bounds panic.
- Temp-file handling in embedEPUB: created in the target dir, chmod'd back to the original perm, Sync'd, closed,
  verifyEmbedded() run, then os.Rename; on any failure the temp is explicitly closed and removed via defer (no
  leak; leftover-temp test passes).
- Combine's `out := fromPath` is a shallow copy; out.Identifiers aliases fromPath's map. Noted but not a bug:
  the sole caller (discovery.go:164) creates a fresh `proposal := InferPath(...)` per file and consumes the
  returned Proposal immediately into a DiscoveryItem without reusing the old value, and the map is only ever
  extended with absent keys (idempotent). No observable side effect.

## Finding
No bug found.

## Proposed diff
None.

## Why it is safe
All error paths propagate; locks are held for the whole embed operation; file bounds (mimetype-first, 4 MB OPF cap)
are guarded before indexing; regex indices verified empirically; tests and vet pass. Reported clean rather than
reporting the (non-)issue with the Combine map aliasing, which has no real triggering sequence.
