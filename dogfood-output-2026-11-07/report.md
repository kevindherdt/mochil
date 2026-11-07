# Dogfood QA Report

**Target:** http://127.0.0.1:8099
**Date:** 2026-11-07
**Scope:** Full-site exploratory QA (self-hosted library/reader app "BoboBooks" — Go backend, vanilla JS frontend; libraries: books, light-novels, anime, storyteller, testbooks, movies, tv-series, manga, podcasts, audiobooks, music, wiki)
**Tester:** Hermes Agent (automated exploratory QA)

---

## Executive Summary

| Severity | Count |
|----------|-------|
| 🔴 Critical | 0 |
| 🟠 High | 0 |
| 🟡 Medium | 1 |
| 🔵 Low | 2 |
| **Total** | **3** |

**Overall Assessment:** The app is blocked by a global auth wall — every route (`/`, `/healthz`-adjacent app routes, arbitrary 404 paths, `/api/health`, `/metrics`, `/favicon.ico`, static-looking paths) redirects unauthenticated users to `/login`. No valid credentials were available or guessed (per instructions), so the library/reader/podcast/settings surface described in scope could **not** be exercised. Testing was therefore narrowed to the login screen and whatever is reachable pre-auth. Within that narrow surface the app is solid: strong CSP/security headers, properly escaped input (no reflected XSS), single-use CSRF tokens, working IP-based brute-force throttling, clean responsive mobile layout, and correct tab order. The only confirmed issues are a missing visible keyboard-focus indicator (accessibility), transient alert/error messages rendering below the fold without auto-scroll (UX), and a missing favicon declaration (polish). This is a positive result for the exposed surface, but the bulk of the application (all authenticated areas) remains **untested**.

---

## Issues

### Issue #1: No visible keyboard focus indicator on login form fields

| Field | Value |
|-------|-------|
| **Severity** | Medium |
| **Category** | Accessibility |
| **URL** | http://127.0.0.1:8099/login |

**Description:**
The username/password inputs on the login page have `outline: none`, `outline-width: 0px`, and `box-shadow: none` when focused via keyboard (confirmed via computed style), and the border does not change either. A sighted keyboard-only user tabbing through the form gets no visual indication of which field currently has focus, failing WCAG 2.1 SC 2.4.7 (Focus Visible).

**Steps to Reproduce:**
1. Navigate to `/login`.
2. Press Tab to move focus into the Username field (or call `el.focus()`).
3. Observe the field's border/outline before and after focus.

**Expected Behavior:**
A clearly visible focus ring/outline or other high-contrast indicator should appear on the focused field.

**Actual Behavior:**
No visible change to the field's appearance occurs on focus; `getComputedStyle` confirms `outline: rgb(244,238,230) none 0px`, `boxShadow: none`, border unchanged (`1px solid rgb(58,52,46)` focused and unfocused).

**Screenshot:**
MEDIA:/mnt/data/DEV/opds/dogfood-output-2026-11-07/screenshots/issue-03-no-focus-indicator.png

**Console Errors:** none (visual/CSS issue, not a JS error)

---

### Issue #2: Form alert/status messages render below the fold without auto-scroll

| Field | Value |
|-------|-------|
| **Severity** | Low |
| **Category** | UX |
| **URL** | http://127.0.0.1:8099/login |

**Description:**
After a failed login submit (or a rate-limit trigger), the server renders an inline `<p class="error" role="alert">` message between the password field and the Sign-in button. On the default/short browser viewport used for testing (window ~780×437 content area), this message sits below the visible fold after the page reloads and resets scroll to the top. The user sees the form apparently "do nothing" unless they scroll down, which is likely to read as a silent failure, especially on small windows or short mobile viewports.

**Steps to Reproduce:**
1. Go to `/login`.
2. Enter any username/password and click "Sign in" (e.g. invalid creds, or trigger the "too many attempts" message by submitting several times).
3. Observe the page immediately after the POST completes, without scrolling.

**Expected Behavior:**
The error should be visible without additional scrolling — e.g. scroll the alert into view (`element.scrollIntoView()`), or move it above the fold / near the top of the form.

**Actual Behavior:**
Page reloads scrolled to the very top; the alert text ("That username or password is not correct." / "Too many attempts. Wait a few minutes and try again.") is cut off below the visible area until the user manually scrolls.

**Screenshot (before scrolling, alert not visible):**
MEDIA:/mnt/data/DEV/opds/dogfood-output-2026-11-07/screenshots/issue-02-error-below-fold.png

**Screenshot (after scrolling, alert visible):**
MEDIA:/mnt/data/DEV/opds/dogfood-output-2026-11-07/screenshots/issue-02-alert-below-fold-scrolled.png

**Console Errors:** none

---

### Issue #3: No favicon served / declared

| Field | Value |
|-------|-------|
| **Severity** | Low |
| **Category** | Content / Polish |
| **URL** | http://127.0.0.1:8099/login, http://127.0.0.1:8099/favicon.ico |

**Description:**
The login page `<head>` contains no `<link rel="icon">` tag, and a direct request to `/favicon.ico` returns a `303` redirect to `/login` rather than an icon (confirmed via `curl -I`). Browsers requesting the default favicon path will just bounce through the login redirect repeatedly, and tabs show no app icon / use the browser default.

**Steps to Reproduce:**
1. `curl -i http://127.0.0.1:8099/favicon.ico` → `303 See Other` to `/login`.
2. Inspect `<head>` of `/login` → no `rel="icon"` link present.

**Expected Behavior:**
A favicon link tag and an actual icon asset (served without requiring auth) should be present, consistent with the app's branding (🐴 emoji / "B" logo seen on the login page).

**Actual Behavior:**
No favicon tag; `/favicon.ico` is behind the same auth-redirect as every other route.

**Screenshot:** N/A (header/network-level finding; see login page screenshot in Testing Coverage for branding context — issue-03-no-focus-indicator.png also shows the "B" app icon used in-page)

**Console Errors:** none

---

## Issues Summary Table

| # | Title | Severity | Category | URL |
|---|-------|----------|----------|-----|
| 1 | No visible keyboard focus indicator on login fields | Medium | Accessibility | /login |
| 2 | Alert/status messages render below the fold, no auto-scroll | Low | UX | /login |
| 3 | No favicon served/declared | Low | Content/Polish | /favicon.ico, /login |

## Testing Coverage

### Pages Tested
- `/` (redirects to `/login?next=%2F`)
- `/login` (full form interaction, validation, error states)
- `/this-truly-does-not-exist-404-test`, `/nonexistent-page-xyz` (arbitrary unauth paths)
- `/api/health`, `/healthz`, `/metrics`, `/robots.txt`, `/favicon.ico`, `/manifest.json`, `/static/`, `/api`, `/version`, `/opds`

### Features Tested (pre-auth only)
- Login form: empty submit (HTML5 `required` validation fires correctly), invalid credentials (clear server-rendered error, `role="alert"`), XSS payload in username field (properly escaped, not reflected, no script execution, no console errors), CSRF token behavior (single-use; reused/stale tokens correctly rejected with "sign-in page expired" message), rapid triple-click submit (no duplicate error rendering, no console errors), IP-based brute-force throttling (triggered a "Too many attempts. Wait a few minutes and try again." lockout message after repeated failed attempts across curl + browser), keyboard Tab order (logo → username → password → remember checkbox → submit — logical and complete), "Keep me signed in" checkbox (defaults to checked — worth a product decision but not flagged as a bug), responsive layout at 375×667 mobile viewport (clean reflow, no overlap/clipping), HTTP security headers (CSP, X-Frame-Options: DENY, X-Content-Type-Options: nosniff, Referrer-Policy: no-referrer, Permissions-Policy present on all responses including 303/401s), `/opds` endpoint returns proper `401` with `WWW-Authenticate: Basic realm="BoboBooks OPDS"` rather than redirecting (correct REST/API-style auth, distinct from the browser session flow), no `Server:` header leaking stack info, `/healthz` is the only route reachable without auth (returns `200`, plain-text "ok"-style body).

### Not Tested / Out of Scope
- Everything behind the login wall: home/dashboard, library browsing for all 12 listed libraries (books, light-novels, anime, storyteller, testbooks, movies, tv-series, manga, podcasts, audiobooks, music, wiki), book/publication detail pages, reader/playback UI, podcast screens, collections, search, settings, account/avatar settings, logout flow.
- OPDS feed content/behavior once authenticated (only the pre-auth `401` challenge was observed).
- Server-side behavior for authenticated session handling, "Keep me signed in" persistence over time, and true 404 handling for authenticated users (currently every unauth path redirects to login, so a dedicated 404 page could not be found/tested).

### Blockers
- **Login wall.** No credentials were provided or available, and per instructions none were guessed. This blocked testing of the entire scoped feature set (library browsing, reader, podcasts, collections, settings, account/avatar). All findings above come from the login screen and unauthenticated probing of common routes only.

---

## Notes

- Security posture on the reachable surface is notably good: consistent CSP/security headers across all responses (including error/redirect responses), properly scoped `Permissions-Policy`, single-use CSRF tokens with clear expiry messaging, escaped user input (no XSS), and working brute-force throttling. No Critical or High issues were found.
- To get full coverage of this app in a future pass, provide either a disposable/test account or run this QA pass from inside the environment where a local admin/test user already exists, so the library, reader, podcast, and settings surfaces (the bulk of the app) can actually be exercised.
- Recommended fixes, in priority order: (1) add a visible focus-visible style (e.g. `outline: 2px solid <accent>` or an equivalent box-shadow) to form inputs/buttons — quick CSS fix, real accessibility impact; (2) `scrollIntoView({behavior:'smooth', block:'center'})` the `.error[role=alert]` element on render so failed submissions are visible without scrolling; (3) serve a real `/favicon.ico` (and `<link rel="icon">`) outside the auth wall.
