---
title: A measured size fed back into a parent never settles
created: 2026-12-10
updated: 2026-12-10
type: gotcha
tags: [gotcha, layout, compose, android, ui]
sources: [android/app/src/main/java/net/kdhmedia/mochil/ui/TvTopRightCluster.kt, android/app/src/main/java/net/kdhmedia/mochil/ui/TvLibraryScreen.kt, android/app/src/main/java/net/kdhmedia/mochil/ui/TvConnectedApp.kt, android/app/src/test/java/net/kdhmedia/mochil/ui/TvTopRightChromeTest.kt]
confidence: high
---

# A measured size fed back into a parent never settles

**The trap.** The TV corner was three independent absolute placements — the clock on its own overscan offset
(`android/app/src/main/java/net/kdhmedia/mochil/ui/TvStatusCluster.kt:37-51`), the library's search button at the end of its own header, its browse-mode picker beside
it — so on a 4K panel all three claimed the same 160px and the magnifier drew over the clock. The first fix gave the
corner one owner: `TvConnectedApp` composes a single cluster at the top end (`android/app/src/main/java/net/kdhmedia/mochil/ui/TvConnectedApp.kt:117`, `:139`, `:184`)
and a screen *contributes* controls to it. Then the screen's header asked the cluster how wide it had turned out,
`onSizeChanged { state.widthPx = it.width }`, and padded itself by that width. Header width → cluster width → header
inset → relayout, forever. The composition never reached idle.

**How it presents.** Not as a layout error. A Robolectric run of the screen hung with exit 124 and wrote no
test-results XML at all — indistinguishable, from the outside, from a Gradle daemon problem. Bisecting with throwaway
probe tests was what separated "the test host is broken" (it was not: the frame alone and the screen alone both passed)
from "this pair never settles" (the pair failed every time).

**The rule.** A parent may reserve a *constant* for a child's footprint; it may never read the child's measured size
back into its own layout in the same composition. `TvCornerReserve = 176.dp` and `tvTopRightInset() = TvSafeMargin +
TvCornerReserve` (`android/app/src/main/java/net/kdhmedia/mochil/ui/TvTopRightCluster.kt:39`, `:125`, used at `android/app/src/main/java/net/kdhmedia/mochil/ui/TvLibraryScreen.kt:230`) break the cycle, and the
comment on the constant says why it is a reserve and not a measurement so nobody "improves" it back into one.

**Two neighbouring traps in the same component.** `TvTopRightControls` contributes during composition and not from a
`SideEffect` (`:83-92`): the search button's `FocusRequester` has to be attached in the frame the restore-focus effect
runs, or the effect asks a requester that holds no node. And the contribution map is a plain `LinkedHashMap` behind a
`revision` counter rather than `mutableStateListOf` (`:52-72`): a scope that reads the list to decide whether to
re-register would invalidate its own write and keep the frame recomposing.

**The evidence.** `TvTopRightChromeTest` measures the real screen — search inside the cluster, one `TvTopRightClusterTag`
node, a 16dp gap to the clock, the clock clear of the 48dp right margin and 40dp top margin, search at least 40dp — and
`tv-corner-cluster-cinema.png` records the row. That golden supplies a fixed clock through the `clock` parameter of
`TvTopRightCluster`: the shipped clock reads `LocalTime.now()` (`android/app/src/main/java/net/kdhmedia/mochil/ui/TvStatusCluster.kt:53-54`), so a recorded image of
the real one would differ every minute. Keep the wall clock out of goldens and the seam will stay small.

See [[a-decorative-sibling-takes-space]] for the same class of defect one layer down (geometry that looks plausible in a
screenshot and is wrong to a ruler) and [[a-test-waits-for-what-it-reads]] for the sibling failure mode where the test,
not the layout, is the thing that never settles.
