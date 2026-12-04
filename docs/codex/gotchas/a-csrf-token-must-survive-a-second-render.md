---
title: A CSRF token must survive a second render of its own page
created: 2026-12-04
updated: 2026-12-04
type: gotcha
tags: [gotcha]
sources: [internal/web/login_token_binding.go, internal/web/session_auth.go, internal/web/setup_http.go, scripts/layout-gate.mjs]
confidence: high
---

# A CSRF token must survive a second render of its own page

## The trap

The sign-in form's token is bound to a `SameSite=Strict`, `HttpOnly` cookie holding the same value
(`internal/web/login_token_binding.go`). The first cut minted a token on **every** render and
rewrote the cookie with it. Firefox loads the login document a second time on its own — server-side
logging showed `Sec-Fetch-Dest: image`, `Sec-Fetch-Site: same-origin`, the same `/login` path — so
the second render replaced the cookie while the form on screen kept the first token. Every Firefox
sign-in then failed the binding and came back as "That sign-in page expired". Chromium never makes
that request, so `scripts/layout-gate.mjs:69` (waiting for the URL to leave `/login`) timed out on
the Firefox pass alone while the Chromium and WebKit passes went green.

## The mechanism

`issueBoundLoginToken` (`internal/web/login_token_binding.go`) re-binds the token the browser
already holds when `loginTokenLive` says it is still unspent, and only mints a new one otherwise.
Rendering is therefore idempotent: a prefetch, a reload, a restored tab or a second tab on `/login`
all keep the open form valid. Tokens stay single-use — `consumeLoginToken` deletes on use either
way — and the cookie is still `HttpOnly` + `SameSite=Strict`, so the login-CSRF defence is the same.
The first-run page had the identical hole and calls the same helper (`internal/web/setup_http.go`).

## The check

Any page that mints a token and stores it in a cookie must ask "is the browser's token still
usable?" before minting. Chromium-only verification does not prove this: render a form twice with
one cookie jar and assert the second render hands back the same token, then POST the first form.

## Related

- [[overview]] — the request path the two device namespaces and the browser session share.
