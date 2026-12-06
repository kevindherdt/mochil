# Shelf navigation — implementation plan

Companion to `docs/ui-shelf-navigation.md` (design of record, approved 6 Dec 2026). That document says *what*;
this one says *in what order, touching which files, verified how*.

Palette work is out of scope. The reader (`/reader/…`) is untouched. Cards are step 4 and land only after the
first three are looked at.

---

## Step 0 — facts the plan depends on (verified 6 Dec 2026)

| Need | Where it already exists |
|---|---|
| Visible `h1` | `Heading` from `web/src/ui/Text.tsx:37` — `{ children, size, level, visuallyHidden }`; drop `visuallyHidden` |
| Header band | `ScreenHeader` portal into `AppShell`'s non-scrolling `<div class=header>` (`AppShell.tsx:48`) |
| Shelf list + counts | `useLibraries()` → `count: number` (`api/libraries.ts`) |
| Filtered totals | `useBooks(lib, { status })` → `total` from `X-Total-Count` |
| Search input | `ui/SearchField` — `{ value, onChange, placeholder, autoFocus }`, `aria-label` = placeholder |
| Sidebar | `shell/Sidebar.tsx` renders `navPlaces()`; `--chrome-sidebar-width: 196px` |
| Phone has no sidebar | `AppShell.tsx:69-80` — header / main / dock, by design |
| Shelf kind helpers | `features/library/kinds.ts` — `libraryIcon`, `isShelvable`, `isNoteShelf` |

`librarySearchSchema` (`app/router.tsx:70`) is `{ lib, view, layout, group, groupName }` — no `status`.

---

## Step 1 — Shelves in the sidebar (desktop) + one switcher (phone)

**Files**

- `shell/Sidebar.tsx` — after the `navPlaces()` list, a `Shelves` group: hairline, `<Text size="11" muted>Shelves</Text>`
  label, then one `<Link>` per library (`useLibraries()`), glyph from `libraryIcon`, name, count right-aligned.
  Active = the existing active-place treatment (raised fill + 2px accent bar), so the column has one "you are here"
  grammar. The group is the only scrollable part of the column.
- `shell/Sidebar.module.css` — `.shelves`, `.shelf`, `.shelfActive`, `.shelfCount`, `.divider`. Tokens only
  (`--space-*`, `--font-size-11`, `--radius-8`, `--color-*`); no raw px except the existing 2px bar.
- `ui/ShelfSwitcher.tsx` (+ `.module.css`) — new, phone only: `Menu` trigger labelled with the active shelf's name and
  glyph, items = every library with `count` in a `section: "Shelves"`.
- `features/library/screens/LibraryScreen.tsx` — delete the `PillRow` of shelves; render `<ShelfSwitcher>` when the
  shell variant is `phone` (via `useShellVariant()`), which is the only place the pill row existed for the phone.
  Keep the `Menu` browse control and the rest of the row.

**Note on hashes:** shelf switching already navigates with `?lib=`, so sidebar rows are plain `<Link to="/library"
search={{ lib: id }}>`; the active state reads `useSearch({ from: "/library" })` `lib`, falling back to the first
library as `LibraryScreen` already does.

**Verify:** at 1440×900 the sidebar shows 6 places + 11 shelves; clicking a shelf changes the grid and the highlighted
row; at 390×844 there is no column and the switcher names the current shelf. `npm run test:e2e` passes after
`e2e/shell.spec.ts` stops asserting the pill.

## Step 2 — The header: one title, one counted tab row, one search

**Files**

- `app/router.tsx` — `librarySearchSchema` gains `status: z.enum(["in_progress", "unread"]).optional()`.
- `features/library/useStatusCounts.ts` — new: three `fetchBooksPage(lib, { status }, undefined, 1)` queries
  (`in_progress`, `unread`, `read`), same query keys as `useBooks` so a tab switch is a cache hit; returns
  `{ all?, inProgress?, unread?, read? }`.
- `ui/TabRow.tsx` (+ `.module.css`) — new: horizontal tabs, `role="tablist"`, one `aria-selected` tab, label + faint
  count span. Rendered as buttons that set search params; `FilterChips` stays for Editor/Import/Gallery.
- `features/library/screens/LibraryScreen.tsx` —
  - `<Heading level={1} size="26">{activeLibrary?.name ?? "Library"}</Heading>` in `ScreenHeader` (`visuallyHidden`
    off at `:358`);
  - `STATUS_CHIPS` → `TabRow` items with counts, reading/writing `?status=`;
  - podcast row keeps its four words but also becomes a `TabRow`;
  - `SearchField` always rendered with `placeholder="Search this shelf"`; the search `IconButton` and its toggle state
    go away;
  - icon cluster reduces to the browse `Menu` (+ Playlists for music shelves). AI moves into that menu.
- `web/e2e/shell.spec.ts` — assert the sidebar shelf row and the tab row instead of the pill strip.

**Verify:** counts in tab labels equal `X-Total-Count` for the same filter; `?status=unread` survives reload; Back
undoes a tab change; search field is present without a click and clears with its own button.

## Step 3 — Settings: subtract the boxes

**Files**

- `features/settings/screens/SettingsScreen.tsx` — `panelLink` becomes a CSS-module class; `Card` per destination →
  hairline row inside its section.
- `features/settings/screens/SettingsScreen.module.css` — new/extends: `.row`, `.row:hover`, `.row:focus-visible`,
  `.icon`.

Nothing moves, nothing is renamed, all twelve destinations and the About footer survive.

**Verify:** twelve destinations still reachable; keyboard focus ring visible on every row; contrast of the muted
description text passes `scripts/check-contrast.mjs`.

## Step 4 — Cards (separate pass, after the above is looked at)

Serif title, quieter author line, one badge. Needs its own before/after and re-recorded `test:visual` baselines.

---

## Gates, in the order they will be run

```sh
cd web && npx tsc --noEmit && npm run build          # type + bundle (size gate: 170 kB gz)
npm run test:e2e                                      # 18 shell checks at /
npm run test:visual                                   # re-record with --update-snapshots first
cd .. && go test -race ./...                          # with internal/web/static/next/ absent
npm run test:frontend                                 # 1,388 legacy tests
./scripts/check-contrast.mjs
```

Then deploy locally only:

```sh
MOCHIL_VERSION=$(cat VERSION) MOCHIL_COMMIT=$(git rev-parse --short HEAD) \
  docker compose -f compose.yaml -f compose.override.yaml -f compose.narration.yaml up -d --build
```

No tag, no release, no `publish-public.sh` — those wait for Kevin's look.

## Rollback

Each step is its own commit. `git revert <step>` restores the previous screen; no data, schema or server change is
involved at any step (all four are `web/src` + docs).
