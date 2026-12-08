---
title: A rail derives its card width from the grid
created: 2026-12-08
updated: 2026-12-08
type: gotcha
tags: [gotcha, layout, android, ui]
sources: [android/app/src/main/java/net/kdhmedia/mochil/ui/PublicationItems.kt, android/app/src/main/java/net/kdhmedia/mochil/ui/DashboardScreen.kt, android/app/src/main/java/net/kdhmedia/mochil/ui/theme/Type.kt, web/src/ui/Rail.module.css]
confidence: high
---

# A rail derives its card width from the grid

**The trap.** Discover's rail set its own card width — 148dp, a number that looked like a card — while the library
grid asked `GridCells.Adaptive(136.dp)` for its columns. Both rendered, both looked plausible in a screenshot, and the
same book was two sizes depending on which shelf drew it; the sliver of the next card, which is the only thing that
says a row scrolls, came out as whatever the screen width left over. The web had already solved this: `Rail.module.css`
computes `(100% - N * gap - peek) / N` from the *grid's* gap so the (N+1)th card starts exactly one peek past the edge
(`web/src/ui/Rail.module.css:18-25`), and the peek is a token, `--space-16` (`web/src/ui/Rail.module.css:39`).

**The rule.** One set of numbers, two consumers. `MOBILE_GRID_CARD`, `MOBILE_GRID_GAP` and `MOBILE_GRID_PADDING` live
in `ui/PublicationItems.kt:123-125` and feed the grid itself (`:143-144`); `gridColumnCount()` (`:131`) is
`GridCells.Adaptive`'s own arithmetic and `railCardWidth()` (`:135-137`) is that column count less one gap per column
and a 16dp `RAIL_PEEK` (`:128`). Any rail that wants the grid's cards calls the function — `DashboardScreen.kt:152-160`
does — instead of picking a width of its own. Two hardcoded numbers cannot disagree; one hardcoded number and one
derived one always eventually do.

**Why the arithmetic is `N` gutters, not `N - 1`.** With `N` cards across `available` less `N` gaps and the peek, the
next card begins at `available - peek`, so the peek is constant at every screen width. Using `N - 1` gaps — the number
the grid itself uses, since a grid's last column has nothing after it — cancels the peek against the extra gap and the
row reads as a finished grid with a card cut in half. `Rail.module.css:24-25` records the same two mistakes being made
once already on the web.

**The other half: type that lines up.** The three card families (book, album, video) now take their text from one
`object MochilType` (`ui/theme/Type.kt:63-75`): the title is 14sp in the reading face with leading 1.25 and −0.01em,
the author 11.5sp at leading 1.5, which are the web card's `.title` and `.author` values. Titles hold two lines and
authors one (`ui/PublicationItems.kt:215-216`), so a shelf's author lines sit on the same baseline across a row —
without `minLines` a one-line title pulls its author up and the row reads as ragged.

**The evidence.** `discover-rail-tide-dark.png` is the golden that shows the peek and the card width together
(`DashboardRailTest`), and it had to be re-recorded with the cards: a rail that keeps a width of its own passes every
assertion except a picture. See [[a-decorative-sibling-takes-space]] for the same class of defect on the web's mini
player — geometry that is plausible in a screenshot and wrong to a ruler — and [[overview]] for where these UI
packages sit in the process.
