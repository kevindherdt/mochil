// features/auth/safeNext.ts — where to send the browser after signing in.
//
// The value is attacker-controlled twice over: it is read from `?next=` in the address bar, and the
// same string is handed back by the server on the login form. Before this lived in one place, the
// screen navigated to the raw query parameter, so `/login?next=https://evil.example` sent the user to
// another site immediately after a successful sign-in — the classic post-login phish, which reads as
// "Mochil signed me out and asked me to sign in again" coming from somewhere that looks like Mochil.
//
// The server already does this (`safeNext` in internal/web/session_auth.go) and its redirect is
// correct, but the client did not use the server's answer: `submitLogin` discards the 303 target and
// the screen navigates to its own copy of `next`. So the client needs its own guard.

/** Origin used only to give the URL parser something absolute to resolve against. Never requested. */
const PLACEHOLDER_ORIGIN = "http://mochil.invalid";

/**
 * Returns a same-origin path from `value`, or "/" when the value is missing or points anywhere else.
 *
 * Resolving with the URL parser rather than pattern-matching the string is the point. Hand-rolled
 * checks on a leading "//" miss the forms the parser normalises first — `/..//evil.example` and
 * `/..\/evil.example` both reduce to `//evil.example`, and a backslash is treated as a slash by
 * browsers in this position. Comparing the parsed origin to the placeholder catches all of them and
 * keeps catching new ones, because the parser is what the browser will obey later.
 */
export function safeNext(value: string | null | undefined): string {
  if (!value || !value.startsWith("/") || value.startsWith("//")) return "/";

  let url: URL;
  try {
    url = new URL(value, PLACEHOLDER_ORIGIN);
  } catch {
    return "/";
  }

  if (url.protocol !== "http:" || url.host !== "mochil.invalid") return "/";

  const target = url.pathname + url.search + url.hash;
  // A path can still *begin* with "//" after normalisation even though the origin did not change;
  // browsers treat that as a protocol-relative reference in some contexts, so it is not worth keeping.
  if (target.startsWith("//")) return "/";
  // Sending someone back to the login form they just left, or through logout, loops or confuses.
  if (url.pathname === "/login" || url.pathname === "/logout") return "/";

  return target;
}
