---
title: A test waits for what it reads, not for something nearby
created: 2026-12-08
updated: 2026-12-08
type: gotcha
tags: [gotcha, testing, lesson]
sources: [web/tests/theme/account-and-order.test.tsx, web/src/features/theme/ThemeContext.tsx, android/app/src/test/java/net/kdhmedia/mochil/catalogue/LibraryStatusFilterTest.kt]
confidence: high
---

# A test waits for what it reads, not for something nearby

**The trap.** Two tests went red on a GitHub runner in the same evening, each having passed locally and each having
passed on the previous run. Both waited for one condition and then read a *different* one:

- `web/tests/theme/account-and-order.test.tsx:47-52` waited until the provider's state said `latte/light`, then
  asserted `document.documentElement.dataset.palette` on the next line. The palette reaches React state during render,
  but the attribute is written in an effect after the commit (`web/src/features/theme/ThemeContext.tsx:124-127`), so the
  attribute could still hold the previous pick — `expected 'mocha' to be 'latte'`.
- `LibraryStatusFilterTest.kt:85-90` waited for any recorded request containing the search word, then took
  `queries.single { "limit=60" in it }`. The shelf probes every tab with `limit=1` first (`:92-95`), so the page was not
  recorded yet and `single` threw `NoSuchElementException` — 1 failure out of 1 652.

**The rule.** The condition a test waits on and the value it then reads must be the same thing. Wait for the page
request, then read the page request; wait for the attribute, then read the attribute. A wait on a looser condition is
not a partial wait, it is a coin flip under load: the runner's timing, not the code, decides.

**How to tell a flake from a regression.** The failing case's own duration is the cheapest signal. A `waitFor` that
timed out costs its full timeout (~1 s) before failing; the CI failure took 31 ms, which proves the wait passed and the
bare assertion after it did not — no product bug, an unsynchronised read. On the Kotlin side the exception type says the
same: `NoSuchElementException` out of `single`/`first` is "the thing I waited for is not the thing I am measuring".

**Fix the wait, not the assertion.** Wrapping both assertions in the same `waitFor`, or waiting for the tighter
condition and reading the last match, keeps what is being checked exactly as strict as it was. Loosening the assertion
(`assertTrue(list.isNotEmpty())`) hides the race and the intent with it.

**Cost.** A red run after a release reads like a broken release. This pair turned a shipped `v0.2.13` into "the edge
workflow failed", and the APK was never implicated — see [[a-check-nobody-runs-is-not-a-check]] for the other half of
that lesson: a green local gate says nothing about the runner, so the fix is verified there, not here. Both test-only
changes went to `main` without a new tag; a test fix is not a release. [[a-rail-derives-its-width-from-the-grid]] is the
same shape in a different medium — a number that looked right next to the measured one.
