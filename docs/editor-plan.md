# The metadata editor — audit and plan

Status: slice 1 (the table) is live in `/next/editor` on commit `d3ce3799`. This document is the audit of what the
legacy editor really is, what the new one has, and the plan to get to a single editor that is friendly to beginners and
genuinely usable by power users.

## 1. What the legacy editor actually is

`internal/web/static/editor.js` + 14 modules (~75 KB of JS) is a Calibre-style **spreadsheet over the library**, not a
form. The server side (`internal/web/library_editor.go` and friends) is already complete and is the same API the new
screen uses. Feature inventory:

**Columns (26, plus user-defined custom columns).** Editable: title, authors, series, series position, tags, publisher,
published, language, rating (0–5), ISBN, identifiers, title sort, author sort, description. Read-only: format,
collections, Hardcover status, file path, folder, library folder, a status/badges column (issues + "edited" + "will
reset"), progress, word count, page count, found-ISBN, and hardcover-match (with a confidence score and a `?` when the
match is uncertain).

**Grid behaviour.** Rows are virtualized — only the visible rows are drawn, with a spacer for the rest, so a
4 800-book library scrolls smoothly. Two densities: *dense* (one line per book) and *comfortable* (taller rows with a
cover thumbnail). Column widths are resizable by drag (double-click resets) and persisted; columns can be reordered and
hidden, also persisted; sort, search and filter all happen server-side over the whole library.

**Keyboard (the power-user core).** Arrow keys move between editable cells, Enter/F2 edits, Tab/Shift-Tab commits and
moves, Escape cancels, and typing a letter starts editing that cell. Shift-click selects a range from an anchor.

**Editing.** Inline cell edit with autocomplete suggestions for authors (`&`) and tags (`,`) fed by a
`/api/metadata/editor/values` endpoint. Per-field validation (a title cannot be emptied, series position is a decimal,
rating is 0–5). A "will reset" state returns a field to what the book files say.

**Bulk actions on the selection.** Set series, set author, set any field, renumber a series in display order (start +
step), find & replace (with "prefix only" and "match case"), use found ISBNs, use certain Hardcover matches (fills
only empty fields), find Hardcover matches, reset to files, open in reader, Hardcover sync, and collections
management.

**Tools (long-running, with a stop button and a status line).** Find ISBNs (reads each book's file), find Hardcover
matches, and transfer (move/copy books to another library).

**Saving.** A preview dialog listing "was → becomes" per field, then apply, with a one-shot undo token and a toast.

## 2. What `/next/editor` has now

Library pills, server-side search (debounced), filter chips (all/edited/issues), sortable headers, a columns menu for
three optional columns, row selection with a bulk "set one field on N selected", a details pane that edits every field
of the focused book, the Calibre-ownership guard (Calibre's fields are disabled on a Calibre library), year formatting,
and preview-before-write with undo. All verified live against the real library.

That is roughly **a quarter of the legacy feature set** — the fundamentals are right (server-driven search/sort/filter,
the changes map, preview+undo, the Calibre guard), but everything that makes the legacy editor a power tool is missing.

## 3. Gap analysis

Missing, ordered by how much it matters to power users:

1. **Keyboard navigation** — arrows, Enter/F2, Tab, type-to-edit, shift-range. This is the single largest gap; without
   it the grid is mouse-only and editing a long column of wrong series names is tedious.
2. **Virtualization + "load all, scroll"** — the new screen pages at 100 rows with Previous/Next. Paging breaks
   selection and renumber across pages and is the wrong mental model for a spreadsheet. Load the matching rows in
   chunks and virtualize, as the legacy editor does.
3. **The rich column set** — rating, ISBN, description, format, collections, progress, words/pages, Hardcover, path,
   folder, and the badges column are all absent; only six editable fields are shown.
4. **Bulk operations beyond "set field"** — renumber, find & replace, reset-to-files, quick set-series/author.
5. **Column resize, reorder, and persisted layout** (and custom columns).
6. **Value autocomplete and per-field validation.**
7. **The tools**: find ISBNs, find Hardcover matches, transfer.
8. **The AI/metadata actions** Kevin explicitly flagged: ISBN lookup and the AI match/ISBN "asks".
9. **Density** (comfortable mode with covers).
10. **Collections** (filter + add/remove), and a proper entry point in the navigation.

## 4. The UX model: one screen, two speeds

The design question is "friendly to beginners **and** power users". The legacy editor is power-user-only; the new one
must not repeat that, but must not lose the power. The answer is one screen with two speeds, not two screens:

- **The grid is the default** — it *is* the library, and everyone understands a sortable table with a search box.
- **The details pane is the beginner's comfort zone.** Click a book (or navigate to it) and edit its fields in a
  friendly labelled form, with an explicit "Fix with AI" button. No spreadsheet mastery needed.
- **Power features are discoverable on selection**, not permanently visible: a bulk toolbar appears when rows are
  selected, and a single "Bulk edit" dialog holds *all* the batch operations (set field, renumber, find & replace,
  reset) instead of a row of tiny buttons. This keeps the screen clean — consistent with "clean and hidden away" — and
  gives power users one predictable place for everything.
- **Keyboard is a layer, not a requirement.** Arrow/Enter/Tab work exactly as in the legacy editor, but every action is
  also reachable by mouse. The two never diverge: they drive the same cells and the same changes map.

This means the new editor keeps the grid + details pane it already has, and adds: virtualization, keyboard, the full
column set, a consolidated bulk dialog, column management, and the AI/tool layer — rather than a redesign.

## 5. Phased plan

Each phase ships green gates, a deploy, and a live check; no phase is cut over until the previous one is verified.

**Phase A — make the grid a real power tool** (keyboard + virtualization + full columns). ✅ **Done** — load-all +
virtualized scroll (7f8c64ab), keyboard + range select + taller sheet (b5dc8844), full column set and the rating fix
(cc9b077a).
- Load matching rows in chunks and render virtually (port the legacy virtual-rows approach).
- Keyboard: arrow navigation, Enter/F2 to edit, Tab/Shift-Tab, Escape, type-to-edit, Shift-click range.
- Add the remaining columns: rating, ISBN, description, format, collections, progress, words/pages, Hardcover, path,
  folder, and a status/badges column (issue chips + "edited" + "will reset").
- Acceptance: arrow-key through 100 cells without the mouse; a 4 800-book library scrolls smoothly; sorting a column
  and typing a letter edits the right cell.

**Phase B — bulk operations** (one consolidated dialog).
- "Bulk edit…" dialog: set field, set series, set author, renumber (start/step), find & replace (prefix-only,
  match-case), reset to files.
- Acceptance: select a series, renumber it, and see the numbers in the grid before saving; find & replace strips a
  "Series - " prefix across a selection.

**Phase C — column management** (resize, reorder, persist, custom columns). ✅ **Done** except custom columns
(f674f28f): drag-resize with double-click reset, drag-reorder with a 5 px threshold so sort and move do not fight, and
visibility + order + widths persisted per browser. User-defined custom columns are deferred: the server supports them,
but this library has none defined and there is no custom-columns store on the box, so they would be untested code.
- Drag-resize with double-click reset, drag-reorder, persisted widths/order/visibility, render custom columns.
- Acceptance: rearrange columns, reload, and the layout survives; a custom column's values render and sort.

**Phase D — metadata and AI, bulk-first** (Kevin's explicit priority, and the "thousands of books" requirement).
✅ **Shipped** (fa2e7e31, 643272ad): the Tools panel runs the four find jobs (Find ISBNs, Find Hardcover matches, and the
two AI asks), shows progress and the server's own result line, and offers "Use clear matches (N)" / "Use found ISBNs (N)"
which stage only writable fields (verified on a Calibre library: Year and Description staged, Title and Authors never
touched). Jobs are scoped to the selection or the whole library and are resumed if the page is reopened.
- The progress line is now observed live: "Ask Hermes about ISBNs · 27 of 326 · Asking Hermes about “Blackflame”",
  advancing during a run and stopping cleanly ("Stopped after 27 of 326").
- Open: **the helper model was offline — fixed.** Settings → Hermes pointed the one-shot helper at
  `http://192.168.50.249:11434` (`qwen3.5-9b`), a local-model host that no longer exists, and the gateway key was the
  *default* profile's rather than the companion profile's (both 48/64 chars; the wrong one 401s with "Invalid gateway API
  key"). As Kevin asked, the helpers now follow the profile: `helperTarget` prefers a dedicated helper when one is set and
  otherwise calls the Hermes gateway itself with the chat's address, key and model, and `AskConfigured()` gates the
  tools. The dev config was repointed at the companion key and the dead helper fields removed; a live run then answered
  through Lyana and the progress line ("Ask Hermes about ISBNs · 27 of 326 · Asking Hermes about “Blackflame”") was
  finally observed.
- The legacy editor already models this as **two stages**, and the new screen keeps both because per-book work does not
  scale to a 4 800-book library:
  1. **Find** — background jobs on the server, scoped to the selection or the whole library, safe to stop, resumable on
     reopen: `Find ISBNs` (`/isbn`), `Ask Hermes about ISBNs` (`/isbn-ask`), `Find Hardcover matches` (`/matches`),
     `Ask Hermes about Hardcover matches` (`/match-ask`). All four already exist as `POST` (start, with an `ids` array
     for selection scope), `GET` (poll status) and `DELETE` (stop). No new server work.
  2. **Use** — bulk-stage the results into pending edits: "Use found ISBN" and "Use clear matches" (which fills only
     empty fields), then the ordinary review → save → undo path.
- The AI asks (`isbn-ask`, `match-ask`) are the guided, confident-only layer: they run one book at a time over the
  uncertain remainder and never guess — running them again continues where a stop left off.
- A per-book "Fix with AI" action in the details pane stays as the *single-book* convenience, not the primary path.
- Acceptance: run "Find Hardcover matches" on a whole library, watch the progress line, then "Use clear matches" to
  stage metadata across hundreds of books in one review, and nothing is written until that review is confirmed.

**Phase E — collections, transfer, ingest** (the remaining tools).
✅ **Collections and transfer shipped** (87302278): collection pills filter the library (the listing endpoint's own
`collection` id), and "Collections…" adds or removes the selection, creating a collection by name — verified with a real
round trip (4 → 5 → 4 members, data left as found). "Move or copy…" runs the server's check-then-apply: verified on the
filesystem library against Manga ("1 ready · 0 blocked"), cancelled with nothing moved.
- On this box the transfer button only appears for *filesystem* libraries: `importable()` refuses a Calibre source, so
  Books and Light Novels correctly offer no destination.
- **Still open: the ingest triage screen** (the managed-ingest page, `import.js`). It is the largest remaining piece and
  the `editor` module is not enabled in this config; nothing pretends at it.

**Phase F — entry point and polish.**
✅ **Entry point shipped**: Settings → Libraries opens with "Correcting the metadata of many books at once? Open the
metadata editor", verified navigating to `/editor`. Remaining polish is folded into whatever comes next.

## 6. Decisions (confirmed 23 Nov 2026)

1. **Paging → scroll.** I intend to drop Previous/Next and load the matching rows for scroll, matching the legacy
   editor. This changes the data-loading model but is the correct spreadsheet behaviour.
2. **One "Bulk edit" dialog** rather than a row of buttons, for cleanliness.
3. **AI actions live in the details pane** (per book) and in the bulk toolbar (find ISBNs / find matches), not in a
   prominent always-on button.

All three were confirmed, and Kevin added the rule that now leads Phase D: bulk metadata must work across "multiple or
all" books — per-book is unusable at thousands of books. Phase A is complete; Phase B (bulk operations) is next.
