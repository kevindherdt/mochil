---
title: Chrome's UA stylesheet sets a checkbox margin
created: 2026-12-06
updated: 2026-12-06
type: gotcha
tags: [css, forms, server-pages]
sources: [internal/web/static/login.css]
---

# Chrome's UA stylesheet sets a checkbox margin

Chrome ships `input[type=checkbox] { margin: 3px 3px 3px 4px }` in its user-agent
stylesheet. A layout that puts a native checkbox in a group of controls sharing a
left edge therefore has that box sit **4px inside** the column: the input, the
password field and the submit button all start at x=548 and the checkbox at 552.

Nothing in the repository's CSS sets that margin, so grepping the stylesheet for
the offset finds nothing and the gap looks like a miscalculated `padding` or `gap`
on the wrapping label. The fix is one `margin:0` on the checkbox rule; the
diagnosis is to compare `getBoundingClientRect().left` of every control in the
column rather than looking at the source, because the offset is not in it.

This also bites a hand-drawn checkbox: the `-webkit-appearance:none` rule that
replaces a native checkbox still inherits the UA margin, and the appearance
override makes the box look deliberate while it is off-grid.

`internal/web/static/login.css` carries the `margin:0` and a comment saying why.
