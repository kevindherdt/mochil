# Bug Hunt Proposal

## Files read
- internal/health/service.go (83 lines) — clean.
- internal/ingest/discovery.go (303 lines) — contains the finding.

## Functions checked
discovery.go: discoveryListing, Discover, DiscoverNamed, kindForExtension,
suggestedTarget, leanTitle, dropContainerAuthor.
health/service.go: New, Report, cloneJobs, clone.

## Finding
BUG (pagination drops files) in `DiscoverNamed` (internal/ingest/discovery.go),
lines 140-172.

The cursor is the returned page's last `SourcePath` (a slash-joined relative
path), and the next page resumes with the lexicographic test `file.relative <= after`
(line 141). That is only correct if the walk order equals lexicographic order of the
relative paths. It does not: `filepath.WalkDir` is a pre-order DFS that sorts entries
*within* each directory, so a top-level directory's descendants are emitted *before*
a same-name sibling file. The cursor comparison is lexicographic, so the two disagree.

Exact trigger:
1. Source tree has a top-level directory D and a sibling media file at the same root
   whose name is D + a byte < '/' (0x2a: space 0x20, '!' 0x21, '"' 0x22, '#' 0x23,
   '$' 0x24, '%' 0x25, '&' 0x26, '\'' 0x27, '(' 0x28, ')' 0x29), with a recognized
   extension, and <= maxFileBytes.
   Concrete: dir "A/x.mp3" and root file "A!.mp3".
2. A client calls Discover with limit < number of matching items (e.g. limit=1).
3. WalkDir emits "A/x.mp3" first, so page 1's cursor = "A/x.mp3".
4. Page 2 skips every `relative <= "A/x.mp3"` lexicographically, which includes
   "A!.mp3" ('!' < '/'). It is never returned on any page.

Cursor is lexicographically monotonic across pages (each page only returns items
`>` its cursor), so the drop is permanent, not a transient miss: the file is
silently absent from discovery results.

Empirically reproduced (probe in .ornith-proposals/, not part of the repo):
  WalkDir relative order:  ["A/x.mp3", "A!.mp3"]
  Lexicographic order:     ["A!.mp3", "A/x.mp3"]
  Pagination limit=1: page1=[A/x.mp3], page2=[]  -> "A!.mp3" dropped.

Existing tests do not catch it: the pagination tests use flat libraries or names
whose walk order already equals lexicographic order (see
TestDiscoveryIsBoundedStableAndProposesStructuredTargets — "Brandon ...",
"Daft ...", "The Expanse ...", "ignore.txt" — none have a prefix+char<'/' sibling).

## What I ruled out
- Concurrency / race: `containers` is a per-call local map over a frozen cached
  snapshot; no shared mutation. No race.
- Resource leak / nil-deref / off-by-one: none. `items` cap is limit+1 and the
  `len(limit) > limit` truncation is correct; `.Evidence[:0:0]` in
  dropContainerAuthor is fine; `title[:len(series)]` is guarded.
- The `.epub`/`ReadEmbedded` and `TargetFor` error swallows are intentional.

## Proposed diff
Make the cached listing lexicographically ordered once, so iteration order matches
the cursor comparison that already exists. Add "sort" to the import and, in
discoveryListing, sort cache.files after the walk and before caching it:

+ import "sort"
 func (e *Executor) discoveryListing(ctx context.Context) (*discoveryCache, error) {
 	...
 	if err != nil {
 		return nil, err
 	}
+	sort.Slice(cache.files, func(i, j int) bool {
+		return cache.files[i].relative < cache.files[j].relative
+	})
 	e.discoveryCache = cache
 	return cache, nil
 }

Update the stale comment on discoveryCache.files (line 39) and the
discoveryListing doc (line 43) to say the listing is sorted lexicographically by
relative path, which is what DiscoverNamed's cursor comparisons require.

## Why the fix is safe
- Pagination correctness no longer depends on WalkDir's traversal order; the cursor
  rule (`relative <= after`) is lexicographic, so sorting the snapshot to lexicographic
  makes it correct for every legal filename, including the edge case above.
- The common case is unchanged: a flat library's files are already emitted lexicographically
  by WalkDir, so sorting is a no-op there; existing pagination tests still pass.
- Ordering is deterministic and predictable; callers (managed_ingest_http.go,
  library_import.go) consume pages independently of order.
- Cost: one O(n log n) sort per cache refresh (refreshed only after the 5s TTL), negligible
  relative to the directory walk it follows.
