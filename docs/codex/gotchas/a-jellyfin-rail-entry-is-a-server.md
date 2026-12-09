---
title: A Jellyfin rail entry is a server, not a catalog
created: 2026-12-09
updated: 2026-12-09
type: gotcha
tags: [gotcha, android, jellyfin]
sources: [android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinLibraryDirectory.kt, android/app/src/main/java/net/kdhmedia/mochil/jellyfin/JellyfinCatalogSections.kt, android/app/src/main/java/net/kdhmedia/mochil/ui/TvNavRail.kt, android/app/src/main/java/net/kdhmedia/mochil/video/VideoViewModel.kt]
confidence: high
---

# A Jellyfin rail entry is a server, not a catalog

## The trap

AIOStreams exposes **one Jellyfin library per catalog**: `listViews()` slices `exposedCatalogs(engine)` and each
catalog becomes a view. Mochil used to mirror that 1:1 into the rail, so a config with ten catalogs put ten entries
in it ("Popular", "Latest Movies", "Netflix", …) and drowned the real libraries. The aggravation is not the count; it
is that every per-view id looks like a library id to the rest of the app, so a "fix" that only hides entries leaves
shelf queries and the item query pointed at an id that is not a catalog.

## The mechanism

There are now two id shapes and they mean different things:

- `jellyfin:<connection>` is the **rail entry and the browse screen**. `jellyfinIsConnectionLibrary` recognises it
  (`JellyfinLibraryDirectory.kt:40`) and `jellyfinLibraries` builds exactly one summary per connection, named after the
  connection, with the number of drawable catalogs as its count (`JellyfinLibraryDirectory.kt:111`).
- `jellyfin:<connection>:<view>` is a **catalog**, and it is the only id the item query accepts. `JellyfinApi` splits
  on the last colon, so a connection id yields nothing and the call fails closed rather than asking the server for a
  `ParentId` that does not exist.

The grouping is the server's own `CollectionType` — `movies`, `tvshows`, or absent for a mixed catalog
(`JellyfinLibraryDirectory.kt:79`). Do not invent a classifier from view names: "Latest Movies" and "Netflix" are both
movies, and the server already said so. Sections are drawn in the order Movies, Series, then the mixed views under
their own names, each group in the server's order; an empty group is not drawn
(`JellyfinCatalogSections.kt:13`).

`boxsets` is the one `CollectionType` that maps to no section, and the reason is worth keeping: a collection
catalog's entries are `BoxSet` folders (AIOStreams computes the item type in its own `dto.ts`, `contentItemType()`), and
the server's `/Items` drops every entry whose type is not in the requested set, so the grid's hard-coded
`IncludeItemTypes=Movie` answers with an empty page and a zero total. Browsing a collection therefore needs a screen
that lists a `BoxSet`'s members (`ParentId=<boxset id>`), which the app does not have; drawing the heading anyway is
the "reads as a broken server" the section filtering exists to avoid. Such a catalog is counted by
`jellyfinDroppedLibraries` so the settings row can say the server has libraries the app cannot show yet.

Views are cached per connection (`JellyfinLibraryDirectory.kt:139`), so the screen opens from the directory with no
request, and a stored entry from the per-view shape is dropped on read instead of migrated — a view id in the rail
opens a grid nobody asked for.

## The places that must agree

- **The rail and its screens** — `JellyfinCatalogRows` draws the rows, and opening one hands back the catalog so the
  existing grid runs (`JellyfinCatalogRows.kt:95`, TV at `:162`).
- **Home** — `rememberTvVideoRows` expands a server entry back into one row per catalog (`TvNavRail.kt:149`). Without
  that, collapsing the rail would silently delete a plain Jellyfin server's Home rows, which is the regression the
  card's acceptance named.
- **The view model** — `VideoViewModel.open` short-circuits a connection id and records an empty non-loading state
  (`VideoViewModel.kt:62`), so entering the screen never asks for items. A caller that forgets this gets a request
  with a bogus `ParentId`, which the server answers with an empty page rather than an error — the failure looks like an
  empty library.

## What the server does not say

`/Users/{id}/Views` carries `Name`, `Id` and `CollectionType` only. `aiostreams.layout` (`rows|tabs|grid`) is not in
that response, so the client cannot honour it for a collection screen without another call shape; the collection grid
stays on the app's own grid/list toggle. Verify a claim like "the server exposes X" against the payload, not against
AIOStreams' source, before building a screen around it.

## The check

`JellyfinCatalogSectionsTest` (mapping, server order, empty group), `JellyfinLibraryDirectoryTest` (one summary per
server, legacy entry dropped), `JellyfinCatalogRowsTest` (rows drawn, click hands back the catalog) and
`VideoLibrariesTest` (the rail projection keeps the entry). Related: [[overview]],
[[a-poll-failure-is-not-a-pairing-failure]].
