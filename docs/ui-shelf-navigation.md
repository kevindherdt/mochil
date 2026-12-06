# Shelf navigation and the library header — design

Status: design of record, approved 6 Dec 2026 (Kevin: "Yes shelves in sidebar, for yhe page title u can do what u
recommend, the palettes can stay for now"). This document supersedes the two "no page title, no item count" lines in
`docs/ui-overhaul-plan.md` (`:98`, `:121-123`); that file has been amended to point here.

Scope: the Library screen's chrome (shelves, title, status filter, search) and the Settings hub's tiles. Palette work
is explicitly out of scope — Ember stays.

---

## 1. The problem, measured

`/library` at 1440×900 renders, above the first cover row, **14 controls in two stacked rows**:

- a `PillRow` of 11 shelves (Books, Light Novels, Audiobooks, Manga, Anime, Music, Movies, TV Series, Podcasts,
  documents, test), each with a glyph;
- a `FilterChips` row of 3 status values (`All · In Progress · Unread`);
- three unlabelled icon buttons at the right edge (search, browse/layout menu, AI).

Covers start at y≈100. Two separate problems, one cause:

1. **Eleven of the fourteen are navigation, not filtering.** A shelf is a place. Rendering places as filter pills means
   the content area has to restate the nav that already exists in the sidebar, and it grows by one pill per library —
   the row is already at its limit with 11 and this server has more libraries than the mock-up assumed.
2. **The second row repeats "All".** `All` appears in both rows, so the header reads as two toolbars stacked, and the
   reader has to decide which "All" means all of what.

The heading is the third casualty. `LibraryScreen.tsx:358` renders `<Heading level={1} visuallyHidden>` — a real `h1`,
deliberately invisible per the 21 Nov ruling. Combined with no visible title, the top of the page opens on a control
strip with no statement of where you are, and switching shelves changes only which pill is lit.

## 2. Decisions

### 2.1 Shelves move to the sidebar

Every library becomes a row in the desktop sidebar, under the five places, with the library's own count on the right.

- Nav places (Library · Discover · Editor · AI · Notes · Settings) stay above, unchanged.
- A hairline, then a **Shelves** group: one row per library, glyph + name + count.
- The active shelf uses the same treatment as an active place (muted → text, raised fill, 2px accent bar), so there is
  one "you are here" grammar in the column rather than two.
- Sourced from the existing `useLibraries()` (`api/libraries.ts` already types `count: number`), so no endpoint work.
- Rows are ordered as `/api/libraries` returns them. Lowercase `documents`/`test` are real libraries on this server and
  render as-is; normalising names is a Settings concern, not this screen's.

Cost: the sidebar is 196px and gets a variable-height group. With 11 shelves plus 6 places that is 17 rows ≈ 17 × 32px
plus two headings — it fits at 900px tall and scrolls internally below ~700px. The group scrolls, the places do not.
Accepted, because the alternative is a phone-style overflow menu on a 1440px screen.

**Rejected alternative:** a `Menu` on desktop too. Cheaper to build, but it hides the library set behind a click on the
one screen where the library set *is* the subject.

### 2.2 The phone keeps a switcher, not a sidebar

`AppShell.tsx:69-80` gives the phone shell header + main + dock and no column, by design. So the Library screen renders,
only when the shell variant is `phone`, a single control where the pill row was:

- a `Button`/`Menu` trigger labelled with the active shelf's name, glyph on the left (`useLibraries` → `libraryIcon`);
- its menu lists all shelves with counts, reusing `Menu`'s `section` support;
- it sits at the start of the header row, left of search, so the header reads "where am I · find · arrange".

This is one extra click to change shelf on a phone than a pill row was. That is the price of the change and it is worth
it: the pill row cost ~44px of vertical space on every visit and pushed covers down, for a control used occasionally.

### 2.3 The header: one title, one tab row, one search

Desktop and phone share the same header composition:

```
Books                              [ In progress ]  ← tabs (books shelves only)
                                   [ SearchField ]
```

Concretely, inside `<ScreenHeader>`:

1. `<Heading level={1} size="26">{activeLibrary?.name ?? "Library"}</Heading>` — visible on both variants. The
   `visuallyHidden` prop comes off; the element and its text do not change, so the a11y tree and the page title are
   untouched.
2. One status row, replacing both `FilterChips` usages for book shelves. Labels keep the server's own words —
   `All · In Progress · Unread` — with the count appended inside the label (`All 326`). `Heading`/`Text` stay
   `size="12"`, muted, count at reduced opacity via a nested `<span>`, so the count never competes with the word.
3. `SearchField` always present (not behind an icon), placeholder `Search this shelf`, with the existing clear button.
   Today search is a toggle that steals the row; a permanent field is one element doing the job of one icon plus one
   modal-ish state, and it makes `q` obviously available.
4. The icon cluster reduces to **one** control: the browse/layout `Menu` (All books / Series / Authors / Collections /
   Covers / List). Search is the field, AI moves into the shelf's own menu (it is not a per-shelf action), Playlists
   stays only for `kind === "music"` because that shelf is where playlists are made.

Why counts belong in the tab labels rather than a subtitle line: `Books · 326 books · 12 in progress` states the same
number twice in two type sizes, and the second statement is the one nobody reads. In the label the count is attached to
the value it counts, and it gives `All` a reason to exist.

**Counts come from the API, not decoration.** `useBooks` already returns `total` from `X-Total-Count`; the tab row issues
`fetchBooksPage(lib, { status }, undefined, 1)` for `in_progress` / `unread` / `read` and reads `total` off each. Four
requests, all cheap (`limit=1`), cached 30s by the same query keys the grid uses — so switching to a tab is instant
because its count request already warmed the cache entry. No aggregate endpoint, none exists.

`read` is not a tab: the 21 Nov ruling dropped `Finished` from the row (`ui-overhaul-plan.md`), and a shelf whose
overwhelming majority is unread gains nothing from a tab that is nearly always the count of "everything I have read".
The count is still fetched (it is one of the four) so `All − In Progress − Unread` stays coherent.

### 2.4 Filter state becomes addressable

`librarySearchSchema` (`app/router.tsx:70`) gains `status: z.enum(["in_progress","unread"]).optional()`. Today the filter
lives in component state, so Back does not undo a filter, a filtered shelf cannot be linked or bookmarked, and the
"Clear search" empty-state action cannot clear it. Four lines, and it makes the header's promise honest.

`view`, `layout`, `group`, `groupName` are untouched.

### 2.5 Settings: subtract the boxes

`SettingsScreen.tsx` already groups twelve destinations into named sections (`Look and feel`, `Books`, `Features`,
`This server`, plus an About footer) with `Heading level={2} size="13"`. What is left is surface, not structure:

- `Card` per destination → hairline row inside its section. A section is a list of destinations, and twelve bordered
  tiles say "twelve unrelated things". One border per section (or none, with the group heading doing the work) reads as
  a menu.
- Inline `style={{}}` in `panelLink` moves to a CSS module — the repo's own rule (law L3, no raw values in features) and
  it is the only way hover/focus states can differ from the tile's.
- Icons stay: they are the fastest scan cue in a list of twelve.

Nothing is added, nothing is renamed, no destination moves between sections.

## 3. What this is not

- **Not a palette change.** Ember (`design/tokens.json`, theme family `mochil`) is unchanged; the teal comps are
  evidence, not a proposal.
- **Not a `BookCard` typography pass.** Cards are the fourth change and need their own pass plus re-recorded visual
  baselines; this document does not touch them.
- **Not a reader change.** `/reader/…` stays the legacy page.

## 4. Consequences

| Area | Change |
|---|---|
| `ui/PillRow` | stops being the library switcher; still used by ShowDetail, Appearance, Accounts, Libraries, Playback, Sync, Lyana |
| `ui/FilterChips` | still used by Editor, Import and the Gallery page; the library stops using it |
| `web/e2e/shell.spec.ts:87` | asserts `getByText("Books")` is the pinned pill — must assert the sidebar row instead |
| `test:visual` baselines | 42 gallery baselines include a `PillRow` sample; the library screens' baselines need re-recording |
| `librarySearchSchema` | `+ status` |
| Sidebar width | unchanged at `--chrome-sidebar-width: 196px` |

## 5. Verification

1. `npm run test:visual` after re-recording, `npm run test:e2e` (18 shell checks, targets `/`).
2. `go test -race ./...` with `internal/web/static/next/` moved aside (the CI contract).
3. `npm run test:frontend` — the 1,388-test legacy suite, which nothing else runs.
4. Live: `:8099`, 1440×900 and 390×844, both themes. Shelf switch keeps the scroll position reset; tab counts match the
   sidebar count for `All`; deep-linking `?status=unread` restores the tab after reload; Back undoes a tab change.
5. Contrast on the new muted count spans against `--color-surface`, via `scripts/check-contrast.mjs`.
