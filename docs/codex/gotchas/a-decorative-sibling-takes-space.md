---
title: A decorative sibling takes real space
created: 2026-12-06
updated: 2026-12-06
type: gotcha
tags: [gotcha, css, layout, player]
sources: [web/src/ui/MiniPlayerBar.module.css, web/src/ui/MiniPlayerBar.tsx, web/e2e/shell.spec.ts]
confidence: high
---

# A decorative sibling takes real space

**The trap.** The mini player's progress hairline was rendered as a third child of the row **inside** the play/open
button, after the cover and the text block. In a flex row every child negotiates width, so the 100 %-wide line claimed
501 of the button's 664 px, the text column shrink-wrapped to 119 px, and every track name longer than *Cutting* was
ellipsised with two thirds of the bar visibly empty. Reported as "when playing a song it shows like this instead of the
actual song" — it read like the wrong track had been picked, and it was the right track cut off.

**The rule.** A full-bleed decorative line inside a flex row is `position: absolute` against a `position: relative`
parent, never a participating sibling: the bar gets `position: relative`, the line gets `inset: auto 0 0`. Give the text
column `flex: 1` **and** `min-width: 0`; the first alone still lets the label set the column's width, the second alone
still leaves it at fit-content.

**Why a visual review missed it.** A clipped string is present in the DOM and reads as correct to any screenshot pass —
there is text where text belongs. The honest checks are `text.getBoundingClientRect().width` against the container's,
and `label.scrollWidth > label.clientWidth` for the ellipsis. Both were 119 px and true, on a bar with 549 px spare.

**The guard.** `web/e2e/shell.spec.ts` — "the mini player gives its title the width of the bar" — plays a deliberately
long title and asserts the column is more than half the bar and the label is not ellipsised. Verified red against the
pre-fix CSS and green after, because the regression is invisible until a long enough real filename is played, which is
why the same layout shipped through several review passes.
