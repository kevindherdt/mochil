# Cleaning up titles that an old import mangled

Kevin, 25 Nov: filenames show a systematic defect — `-EIGHTY-SIX - Side Stories - Volume 01`, `-EIGHTY-SIX - Volume 07`
— where every title carries a leading separator, and `Series - Volume NN` never became a series and a volume number. He
asked whether an AI pass over a readable list could fix this cheaply, and what I would propose instead.

## The short answer

Yes, it is possible, and his instinct about the list is right: a compact one-line-per-book list is how this should be
fed to a model. But **AI should not be the first layer, let alone the only one.** The defect he is looking at is
mechanical — a leading `-`, and a repeated `X - Y - Volume NN` shape — and a rule pass over 5 544 rows costs one
request of ~90 ms, is exactly reproducible, can be previewed, can be undone by rule, and never silently invents a
title. A model asked to rewrite 5 544 titles is slower, costs tokens on every run, and — the part that matters — gives
you a different answer next month with no way to tell which rows changed and why.

The honest architecture is **rules first, AI on the residue**: rules clean what is provably mechanical, and the model
sees only the rows the rules flag as unsure. That is a few hundred rows, not five thousand, and the prompt is small
enough to be reliable.

There is also a second, separate bug behind this: whatever produced those titles is still in the import path. Cleaning
5 000 rows while the pipeline keeps minting new ones is mopping with the tap running.

## What the defect actually is

Two independent things, which is why it looks so uniform:

1. **A leading separator survived into the title.** The name was almost certainly built from a template like
   `{author} - {title}` with an empty author, leaving `-EIGHTY-SIX - Side Stories - Volume 01`. `leanTitle`
   (`internal/ingest/discovery.go:263`) already trims separators from the *left* of a title, but only after stripping a
   known series name or a leading volume marker — a bare leading `-` in the stored title is never trimmed, and nothing
   validates a title on the way into the catalogue.
2. **`Series - Volume NN` was never parsed.** The 86 volumes are one series with a volume number, and the editor shows
   them as a flat list of unrelated titles whose text happens to sort nicely. That is why `-EIGHTY-SIX - Volume 07` is
   a *title* rather than `EIGHTY-SIX #7`, and `-EIGHTY-SIX - Side Stories - Volume 02` is neither a series nor a
   side-story flag.

So a rule pass needs to do three things: strip junk, split the parts back out, and say which rows it is not sure about.

## Design: three layers, each with a different failure mode

### Layer 0 — stop the tap (fix the pipeline)

Find the path that produced `-Author - Title` with an empty author and refuse to write a title that starts with a
separator, is empty after trimming, or is only a volume marker. A title that fails those rules should keep the
filename-derived value but be *flagged*, not silently mangled. This is a small guard plus a test; it changes nothing
about existing books.

### Layer 1 — deterministic rules (the workhorse)

A single normaliser that runs over the selected rows and returns, per row, a proposed title / series / series index and
**the rule that produced them**:

| Rule | Example |
| --- | --- |
| strip leading/trailing separators (`-`, `–`, `—`, `:`, `;`, `,`, `.`) | `-EIGHTY-SIX …` → `EIGHTY-SIX …` |
| collapse repeated internal separators, fix `  ` and stray spaces before punctuation | `Foo  -  Bar` → `Foo - Bar` |
| split `<series> - Volume NN` / `Vol. NN` / `#NN` / `Book NN` into series + index + title | `EIGHTY-SIX - Volume 07` → series `EIGHTY-SIX`, index 7, title empty |
| recognise `Side Stories` / `SS` / `Bonus` as a *sub-series*, not a volume | `EIGHTY-SIX - Side Stories - Volume 02` → series `EIGHTY-SIX — Side Stories`, index 2 |
| title case where the title is all-caps | `EIGHTY-SIX` stays (it is the stylised name) — so this rule is *off* by default |
| drop a trailing format tag (`(epub)`, `(retail)`, `[calibre]`) | |
| strip a duplicated series name at the start of a title | `EIGHTY-SIX EIGHTY-SIX Vol 3` → |

Each rule is a named, tested function, and every proposal carries its rule id. Rows where two rules disagree, or where
the result is empty, are **flagged unsure** rather than guessed. That flag is the input to Layer 2.

`leanTitle` already does part of the series/volume trimming; the plan is to extract this into one place both the import
path and the editor use, so the two cannot drift.

### Layer 2 — the model, on the residue only

Only the sure-less rows go to the model, in one of two shapes:

- **Batch of flagged rows** (the default): 150–250 rows per request, one line each, id + current title, and the answer
  written back as JSON keyed by id. Output is *only* the rows the model wants to change and the fields it is changing.
- **Whole-library second opinion** (opt-in, for the paranoid): the compact list of every title, ~15 tokens a row, in
  batches of 500. That is ~110 k input tokens for 5 544 books, which is cheap but only worth doing once, when the
  library is a mess. Never the default.

Prompt shape, deliberately small — the file is one line per book with tabs, not JSON:

```
id<TAB>title<TAB>series<TAB>idx
```

The model is told: these are book titles from filenames; return only rows that are wrong; keep proper nouns and
stylised capitalisation; never invent a series that is not in the string; if unsure, say nothing. Any row it returns
that names a book not in the batch is discarded, and any field it fills must differ from what is there — the same
"it may only pick from what exists" rule the two existing Hermes tools already follow for matches and ISBNs.

Kevin's own worry — "asking it for every book separately would waste tokens" — is exactly right, and batching is what
fixes it: one request per 200 books rather than 200 requests.

### Both layers feed the pipeline that already exists

Nothing gets written by either layer. Proposals land in the editor's existing staging → review panel → per-book diff →
Apply, and Apply writes the sidecar `metadata.opf` and embeds into the EPUB (`internal/metadata/calibre_apply.go`,
`internal/ingest/embed.go`). Undo is the editor's existing undo. That is the whole reason this is a contained feature
and not a new pipeline.

## What it looks like in the app

A **Clean up titles** chip in the Tools row (`web/src/features/editor/EditorTools.tsx`, next to "Find ISBNs"),
because it is the same kind of thing: a pass that proposes, and a panel to accept.

1. Pick the rows (selection or "all matching").
2. Press it. A panel lists what would change, grouped by rule, with counts: `stripped a leading separator — 4 812`,
   `split series and volume — 731`, `unsure — 96`.
3. Each group has a checkbox; the diff is shown per row exactly as an edit is today.
4. "Ask Hermes about the 96 unsure" is a second button, enabled only when there are unsure rows. It shows the batch it
   will send, so the token cost is visible before spending it.
5. Apply → staged changes → the normal review → write.

Side benefit: the same rule pass gives the editor a **junk detector** for free — a `title_junk` issue badge for rows
that *would* be cleaned, so the library's problems are visible without running anything.

## Safety and reversibility

- **Preview is the default**: nothing is staged until the person presses the rule groups they want.
- **Never touches Calibre-owned fields** — the existing guard (`calibreOwned`) already blocks those cells, and a
  proposal for a blocked field is dropped with a note rather than staged.
- **A ledger per apply**: `{book, field, before, after, source: "rule:strip-separator" | "hermes"}` written next to the
  editor's state, so "undo everything the AI did" is one action and does not depend on the model being asked again.
- **No file renames.** The folders keep their names; this changes metadata only. Renaming files is a separate decision
  with real risk (links, KOReader progress, Calibre imports), and the plan deliberately leaves it out.
- Everything here is per-library and reversible; the AI pass is strictly opt-in per run.

## Sizes and costs, honestly

- 5 544 books: the rule pass is one request — the editor already loads that library in 91 ms since last night's change,
  so the rules are effectively free.
- Unsure rows: unknown until the rules exist, but the defect is systematic, so I would expect **under 10%** — a few
  hundred. At 200 rows per request that is 2–3 requests.
- Whole-library second opinion, if ever wanted: ~110 k input tokens, once. Roughly a coffee.

## Milestones

1. **Diagnose the source** — reproduce the `-EIGHTY-SIX` title from a filename through the import path, add the guard
   (Layer 0) and a test. Without this the cleanup will need doing again next year.
2. **The rule engine**, pure Go, no HTTP: `internal/metadata/tidying.go` with named rules, a `Propose(title, series,
   index) (Proposal, confidence)` signature, and table-driven tests built from *real* rows in the `test` library
   (including the 86 volumes and the side stories).
3. **The endpoint and the panel** — proposals for a selection, grouped by rule with counts; staging only.
4. **The Hermes residue pass** — reuse the existing `match-ask`/`isbn-ask` pattern (batch, strict JSON, may only choose
   from what exists), with the batch shown before it is sent.
5. **The junk badge**, so the problem is visible before anyone runs anything.
6. Measure: rows proposed, rows accepted, rows the model disagreed with, and how long a 5 544-book pass takes.

Milestones 1–3 are the whole feature for his actual complaint; 4 is the part that generalises to libraries whose junk
is not systematic (foreign-language titles, OCR wreckage, author/title swapped). I would ship 1–3 and then decide on 4
with real numbers.

## Decisions (answered by Kevin, 25 Nov)

1. **Rules first, AI on the residue** — agreed.
2. **Authors too** — the same import mangled author fields, so the rule engine covers title, authors, series and
   position from the start rather than in a second pass.
3. **Side stories become a sub-series** — `86--EIGHTY-SIX — Side Stories` under `86--EIGHTY-SIX`. Implemented in the
   cleanup pass, previewed per row; a scan deliberately leaves a side story classified and unnumbered, because that
   guess would land on 5 000 rows at once with nobody watching.
4. **File names untouched for now** — Kevin: "filenames did look correct for me however if doing a rewrite of filenames
   for example perhaps yes". So folder/file renaming is a candidate for a later, separate piece; it stays out of this
   one.

## What the diagnosis found (milestone 1, done)

The mangled titles were not the import template's fault. `internal/catalog/inference.go`'s `bareNumberedFilename`
(`^(\d+)\s*[-_]\s*(.+)$`) read the leading `86` of the series' own name as a volume number and handed back the rest as
the title:

    lightnovels25/86--EIGHTY-SIX/86--EIGHTY-SIX - Volume 01.epub
      → volume 86, title "-EIGHTY-SIX - Volume 01"

The same rule corrupts any title that begins with a number — `1984 - A Novel` became volume **1984** titled "A Novel".
It is fixed in `bareNumberIsAPosition`: a bare leading number only counts when it is short enough to be a position, what
follows does not begin with a separator (a mis-split leaves one), something is left to call a title, and the name does
not itself begin with that number. Tightening it also exposed a second bug — only *parsed* filenames counted towards a
folder's occupancy, so the series folder stopped naming a series — which is fixed by counting every book.

## Decisions I need from Kevin

1. **Rules first, AI on the residue** — my recommendation. The alternative, AI over everything, is simpler to build and
   much worse to trust: different answers each run, and no per-rule undo.
2. **Should the rule pass also fix authors?** The same import probably mangled author fields the same way
   (`-EIGHTY-SIX` may be an author in some rows). Same machinery, wider blast radius — I would do titles and series
   first, look at the diff, then decide.
3. **Side stories**: fold `EIGHTY-SIX — Side Stories` into the main series as a sub-series, or keep it a separate series
   named `EIGHTY-SIX Side Stories`? Both are one line of code; it changes how the shelf groups.
4. **File names stay as they are** — confirm, or say if you want folder renaming as a later, separate piece.
