# BoboBooks Bug-Hunt — 2026-11-12 — internal/catalog

## Files read
- `/mnt/data/DEV/opds/internal/catalog/publication_groups.go` (113 lines)
- `/mnt/data/DEV/opds/internal/catalog/publication_role.go` (47 lines)
- Vet: `go vet ./internal/catalog/` — clean.
- Test: `go test ./internal/catalog/` — `ok opdshelf/internal/catalog (cached)`; re-run with `-race` not needed (pure functions, no concurrency).
- Related tests read: `publication_identifier_test.go`, `publication_role_test.go` (confirm the conservative behavior under audit).
- Callers read: `inference.go` (line 39 sets `book.PublicationRole = ClassifyPublication(...)` guarded by `== ""`), `preferred_formats.go` `Books()` (uses partition keys for dedup).

## Functions checked
- `publicationPartitions(books)` — edition-aware grouping key builder.
- `discriminator(value, book, kind)`.
- `normalizePublicationIdentifier(value)` — ISBN-shaped normalization.
- `publicationGroupKey(book)` — grouping key.
- `normalizeIdentity(value)`.
- `ClassifyPublication(title, path)` — conservative role classification.

## Finding
No bug found.

## What I ruled out (with triggering sequences)
- **`normalizePublicationIdentifier` off-by-one on ISBN-10 'x'.** The loop checks `len(compact) == 10 && i == 9 && compact[i] == 'x'`. Index 9 is the 10th (final) position of an ISBN-10 — correct. Tests confirm: `"isbn-10: 123-456-789-X" -> "123456789x"` and `"12345678X9" -> "12345678x9"` pass. The final digit of a compact ISBN-10 is accepted; any non-digit before position 9 (or uppercase 'X' lowercased first) returns the un-normalized value. Not a bug.
- **`ClassifyPublication` false positives** (e.g. "The Companionable Hero" should NOT be companion). `contains` requires the phrase surrounded by spaces, so "companion" inside "companionable" does not match; the test asserts `PublicationCompanion` is NOT returned for it. Correct.
- **Nil-deref on `book.SeriesIndex`.** Guarded by `book.SeriesIndex != nil` in both `publicationGroupKey` (line 101) and the caller `inference.go` (line 58). No path derefs without the check.
- **Resource leak / race.** All functions are pure (no goroutines, no I/O, no allocations of unreleased resources). The package-level `strings.Replacer` values are read-only.
- **Unchecked error.** None — no I/O or error-returning calls in the audited functions.
- **`strings.NewReplacer` with unbalanced pairs** (line 17-19, 56). NewReplacer ignores an unmatched trailing term; the pairs here (`_`,`-`,`/`,`\\`,`!` -> ` `) are all even, so no silent drop. Intentional and harmless.
- **Empty/ambiguous identifiers.** The len gate (10 or 13) and digit check make the function conservative by design: non-ISBN identifiers keep their punctuation (verified by `TestPreferredFormatsPreservesProviderIdentifierPunctuation`). Intended, not a bug.

## Proposed diff
None.

## Why it is safe
Behavior matches the existing passing tests and callers. `go vet` clean, `go test` green. Conservative normalization/classification is intentional; no triggering sequence yields a race, leak, unchecked error, nil-deref, or off-by-one.
