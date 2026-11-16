# Independent review request — today's auth and first-run changes

Paste everything below the line into a fresh session on the gaming PC (Ornith). Read-only: it must
not edit the repo. The point is to catch what the author could not see, so the questions are specific
rather than "find bugs".

---

You are reviewing a self-hosted media server (Go backend + Kotlin Android app) at
`/mnt/data/DEV/opds`. Read-only — do not modify any file, do not run git commands that change state.

## What changed today

Five things landed in one day, all in the path a brand-new install walks:

1. `internal/web/setup_http.go` — a **first-run page** that creates the first administrator when a
   server has no credentials and no account file. It is reachable **unauthenticated**.
2. `internal/web/session_auth.go` (plus `login_page.go`, `login_rate_limit.go`, which were split out
   for the module-size budget) — the wrapper that decides whether the setup page, the sign-in page or
   the app is served, and the per-address lock-out.
3. `internal/web/public_base.go` — `publicBase()` derives the server's own address from the request
   (`Host`, `X-Forwarded-Proto`) when `public_url` is not configured. It feeds the TV pairing
   verification link and the `server_url` handed to a paired device.
4. `internal/web/koreader_series.go` — new device route returning the neighbouring volumes of a book's
   series.
5. Android: `catalogue/DownloadQueueRunner.kt`, `catalogue/LibraryDownloads.kt`,
   `catalogue/DownloadQueue.kt` — a sequential download queue in the app.

## What to answer

For each item, decide whether the code is correct, and say where it is not with `file:line`.

**The setup page (highest risk — it is unauthenticated and it mints an administrator)**
- Can the gate be bypassed? Is there any request that reaches the app or an API before an account
  exists? Check the bypass list in `multi.go` (`AllowOpen`, `/healthz`, `/assets/`, device routes) for
  something that leaks library data.
- Two requests arriving at the same moment on a server with no account: can both create an
  administrator, or can one end up with a half-written store?
- Is the CSRF token handling sound (issued, consumed, single use, tied to anything)?
- Does the lock-out actually bind to something an attacker cannot trivially vary (`X-Forwarded-For`?
  a shared proxy?).
- What happens if the account store cannot be written — does the page claim success?

**`publicBase()`**
- Can an attacker control the `verification_uri` or the `server_url` handed to a device by sending a
  `Host` header, and does that give them anything beyond echoing their own value back?
- Is trusting `X-Forwarded-Proto` from any client a problem in a deployment that does not strip it?
- Does anything cache or persist that value (which would keep a poisoned host)?

**`koreader_series.go`**
- Any panic, out-of-range, or nil dereference with hostile `library`/`id` paths, deeply nested series,
  duplicate `SeriesIndex` values, or a series with a single member?
- Is the neighbour selection stable and total for books with fractional indexes (e.g. 2.5)?

**The Android queue (`DownloadQueueRunner` / `LibraryDownloads` / `DownloadQueue`)**
- Can two transfers run at once, or can the queue stall permanently if a `fetch` never returns?
- Are state updates on the main thread, and can `onChanged` be called concurrently?
- Does a cancelled scope leave `running = true` forever?

## Rules for the answer

- Only findings you can point at in the code. No generic advice, no style notes.
- For each finding: `file:line`, what goes wrong in one sentence, how it is reached, severity
  (critical / high / medium / low), and the smallest test that would have caught it.
- If something is fine, say so in one line rather than padding. A short honest answer is worth more
  than a long speculative one.
- End with the single finding you would fix first.
