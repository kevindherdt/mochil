# Performance baseline and proxy diagnostics

For the measured page-by-page optimization backlog, expected gain ranges, and
priorities, see [PERFORMANCE_OPPORTUNITIES.md](PERFORMANCE_OPPORTUNITIES.md).

Measurements from 2026-08-18 use the deployed Seafile library with 5,393 books
and 1,061 series groups.

## Application baseline

On 2026-08-31 the live production container was idle at **46.7 MiB**, **0.00%
CPU**, and 18 processes/threads while serving 10 configured libraries. This is
a point-in-time Docker measurement, not a peak-memory claim.

Android diagnostics previously labeled foreground session duration as
`app_foreground`; a 2.48-second phone sample therefore described time visible,
not startup. New builds record this honestly as `foreground_session` and add
separate activity-start-to-first-Compose-frame metrics for mobile and TV.
Partial-download cleanup was also moved from `Activity.onCreate` to one bounded
process-scoped IO task, removing directory scans and validator-file reads from
the first-frame path. Music discovery, recently played, author, favorite, wiki,
and TV Now Playing measurements are now accepted by the privacy allowlist
instead of being silently discarded.

| Request | Direct BoboBooks | Notes |
| --- | ---: | --- |
| `/api/libraries` | 0.6 ms | Warm catalogue index |
| `/api/reading?limit=12` | 0.7 ms | Dashboard state |
| cached 168 KiB cover | under 1 ms | Persistent resized-cover cache |
| first 80 series | about 21 ms | During background metadata hydration |

The library UI requests series in pages of 80 and creates cover requests only
when artwork approaches the viewport. Versioned CSS and JavaScript assets are
browser-cacheable for one year; unversioned assets are cacheable for one day.

The 50,000-book warm-query benchmark is maintained as
`BenchmarkBooksWarmIndex50000` in `internal/query`. After indexed publication
pagination it takes about 7.8 microseconds and 40 KiB per 120-book page on the
development host (two allocations in the 2026-08-22 run). A page anchored near
book 49,000 takes about 7.8 microseconds as well. The corresponding deep page
over 5,000 cached series groups takes about 140 nanoseconds with no allocations.

Catalogue publication and filtered regrouping now have separate large-library
baselines. `BenchmarkSeriesIndexPublication50000` measures the complete rebuild
after a changed 50,000-book snapshot, including 5,000 series groups; after
caching normalized title keys and path depth it takes about 74 ms and 325,271
allocations on the deployment host (previously about 106 ms and 751,105
allocations). `BenchmarkSeriesFiltered50000` now takes about 24 ms and 25,113
allocations (previously about 48 ms and 328,429 allocations). An
unchanged filesystem scan no longer advances the catalogue generation, while a
changed scan advances it atomically so already-warm book and series indexes are
invalidated exactly when needed.

`BenchmarkPublicationCacheHit` measures the on-disk publication-cache path,
including open, validation, access-time refresh, and close. A warm hit takes
about 12.5 microseconds on the deployment host.

Library entry cost is guarded by `BenchmarkLibrariesSummary100000`. After the
derived index is warm, summarizing a 100,000-book shelf takes about 59 ns with
one 64-byte result allocation. The work is proportional to configured shelves,
not their media counts; audio, video, and document shelves use their own
constant-time `Count` methods on the same endpoint.

The strict persistent-catalogue decoder is measured by
`BenchmarkDecodeJSONCatalogue100k` in `internal/statefile`. A 100,000-item JSON
catalogue decodes in about 109 ms with 43 MB of allocations on the same host
(one iteration on 2026-08-22). Catalogue startup reads are capped at 128 MiB,
reject trailing JSON, and reject snapshots above one million entries.

## Reverse-proxy baseline

An Authelia handler in front of BoboBooks previously added approximately
2.02–2.09 seconds to every response. Removing that handler on 2026-08-18 reduced
public response time to 14–24 ms while direct requests remained under 1 ms.
Measured public results include:

| Request through Caddy | Total |
| --- | ---: |
| `/healthz` | 14.0 ms |
| `/api/libraries` | 14.7 ms |
| `/api/reading?limit=12` | 13.7 ms |
| first 80 series | 23.9 ms |
| cached 168 KiB cover | 16.6 ms |

BoboBooks already provides its own session-based sign-in, so an additional
authentication portal is optional. If Authelia is restored later, benchmark it
separately and investigate its approximately two-second authorization latency.

A minimal route is:

```caddyfile
books.example.com {
    reverse_proxy http://192.168.50.13:8099
}
```

To check for future proxy regressions, compare:

```sh
curl -o /dev/null -sS -w 'TTFB %{time_starttransfer}s\n' \
  http://192.168.50.13:8099/healthz
curl -o /dev/null -sS -w 'TTFB %{time_starttransfer}s\n' \
  https://books.example.com/healthz
```

The public result should be close to the direct result on the local network,
apart from a small TLS and proxy overhead—not two seconds.
## Recent publication paging

Measured on 2026-08-26 with a warm 50,000-book versioned index, a 120-item deep
Recently Added cursor page takes about 13 microseconds and one 40,960-byte result
allocation on the deployment host. The cost follows the page size rather than
re-sorting the catalogue.

## Author publication paging

`BenchmarkAuthorsDeepCursor50000` guards the server-owned Authors view. With a
warm 50,000-book index containing 5,000 authors, an 80-author page anchored near
the end takes about 63 ns with zero allocations on the deployment host. Author
detail requests use exact normalized author matching rather than grouping a
partial client page.
