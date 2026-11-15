# Web UI polish backlog — 2026-11-13

Visual improvements found in the web review, not yet done. Nothing here is a broken behaviour; each is a judgement call.

## Document (wiki/vault) view toolbar — reported by Kevin

Screenshot: the wiki library open on a note, toolbar row above the document.

- The toolbar squeezes three groups into one row: a left cluster of five icon buttons (sidebar, search, filter, download, folder), the breadcrumb `wiki / bobobooks changelog`, and a right cluster (`Publish`, `Edit`, download) that sits flush against the window edge with no right margin.
- Search appears twice within the first screen — once in the masthead, once in the document toolbar — with no visual difference to say which searches the note and which the library.
- The icon buttons have uneven horizontal rhythm (funnel/download/folder are closer together than the first two) and no separator from the breadcrumb, so the row reads as one crowded strip rather than grouped controls.
- Actions sit at the very edge: at this width `Publish` is ~10px from the window edge, so on any window narrower than the screenshot the right cluster is the first thing to crowd the breadcrumb.

Proposed direction: give the document toolbar a right margin matching the page gutter, group the left icons behind one separator, drop the duplicate search (or make the toolbar one scoped "Search this note"), and let the breadcrumb truncate before the actions do.

## Home and empty states

- Card surfaces and the page background are almost the same tone, so cards are separated only by a hairline outline; a slightly raised surface token (or a 1px tinted border) would separate them without adding weight.
- Secondary text is ~11-12px muted; the card metadata and the "Pick up where you left off" line are the smallest text on the screen and read faintly at 1440.
- Home's cards differ in height within a grid row (the read-along badge adds a line), so rows look uneven.
- Episode titles are ellipsized with no way to read the full title (no title attribute, no wrap).
- 404 and empty pages stack logo, heading and button in the top third and leave the rest of the viewport empty; the body copy is the muted grey rather than the readable text colour.

## Already fixed (for reference)

- Audio "Sorting and options" panel opening off the right edge — `51aea78`.
- Play button 21px left of the playback bar centre — `bad97d1`.

## Note/wiki bar does not share the note's reading column — FIXED in e4f2746

Measured on a wiki note at 1500px wide: the note text and title occupy 393-1129 (a centred 46rem column), the pane's first grid column is 977px, and the outline sits in a second 236px column. The `header.vault-notebar` spans the whole pane (272-1485) because `vault-nav.css` sets `.vault-workspace .vault-pane.vault-document>header.vault-notebar{grid-column:1/-1;width:auto}` whenever the outline is present. So the breadcrumb lands ~100px left of the title it names and the actions ~340px past the end of the text, which is what makes the row read as disconnected.

Why it was not fixed: every CSS-only route either fights that deliberate full-width rule or misaligns, because the reading column is centred inside column 1 while the bar spans both columns — a percentage inset resolves against the full pane and overshoots. A clean fix is a DOM change: wrap `.vault-crumbs` and `.vault-page-actions` (and the format row) in one inner element that carries `width:min(46rem,100%);margin-inline:auto`, leaving the bar itself full-width so it still covers the outline column. Shipped as that DOM change in `e4f2746` (web 2026.11.79): `vault-note.js`, `vault-live-editor.js`, `vault-graph.js` and `vault-tags.js` wrap the bar contents in `.vault-notebar-column`, the bar is held to the note's grid track (the override sits in `vault-live.css`, which loads after `vault-nav.css`), and the wrapper keeps 14px of edge air below 46rem. Measured after: crumb 396 vs text 393, actions 1132 vs text 1129 — 3px, the crumb glyph's own padding.
