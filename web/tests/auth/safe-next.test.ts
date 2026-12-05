// features/auth/safeNext.test.ts — the post-login redirect must never leave the site.
//
// CodeQL flagged `window.location.assign(next)` in LoginScreen.tsx (js/xss and
// js/client-side-unvalidated-url-redirection) on 5 Dec 2026. It was a real finding: the screen
// navigated to the raw `?next=` query parameter, so `/login?next=https://evil.example` took the user
// off-site right after a successful sign-in.
//
// The cases below are the reason this is a URL-parser comparison rather than a "starts with /" check.
// Several of these reduce to a protocol-relative `//host` *after* normalisation, and a backslash is
// treated as a slash by browsers in this position, so string prefixes alone would let them through.
import { describe, expect, it } from "vitest";
import { safeNext } from "../../src/features/auth/safeNext";

const SITE = "https://mochil.kdhmedia.net";

/** Where the browser would actually end up if it navigated to the value safeNext returned. */
function resolve(returned: string): URL {
  return new URL(returned, SITE);
}

describe("safeNext", () => {
  it("keeps an ordinary same-origin path, with its query and hash", () => {
    expect(safeNext("/library")).toBe("/library");
    expect(safeNext("/library?x=1&y=2")).toBe("/library?x=1&y=2");
    expect(safeNext("/read/book.epub#page=4")).toBe("/read/book.epub#page=4");
  });

  it("falls back to / for a missing or empty value", () => {
    expect(safeNext(null)).toBe("/");
    expect(safeNext(undefined)).toBe("/");
    expect(safeNext("")).toBe("/");
  });

  it.each([
    ["absolute https", "https://evil.example"],
    ["absolute http", "http://evil.example"],
    ["protocol-relative", "//evil.example"],
    ["triple slash", "///evil.example"],
    ["javascript scheme", "javascript:alert(1)"],
    ["data scheme", "data:text/html,<script>alert(1)</script>"],
    ["backslash instead of slash", "\\\\evil.example"],
  ])("refuses %s", (_label, value) => {
    expect(safeNext(value)).toBe("/");
  });

  // These are the ones a prefix check misses: the parser normalises them into "//evil.example".
  it.each([
    ["dot-dot then double slash", "/..//evil.example"],
    ["backslash dot-dot", "/..\\/evil.example"],
    ["tab inside the path", "/\t/evil.example"],
  ])("refuses %s, which normalises to a protocol-relative URL", (_label, value) => {
    const returned = safeNext(value);
    expect(returned).toBe("/");
    expect(resolve(returned).origin).toBe(SITE);
  });

  it("never returns a value that resolves off-site", () => {
    const hostile = [
      "https://evil.example",
      "//evil.example",
      "/..//evil.example",
      "/..\\/evil.example",
      "///evil.example",
      "\\\\/evil.example",
      "javascript:alert(1)",
      "/\t/evil.example",
      "/\n/evil.example",
      "//evil.example/mochil.kdhmedia.net",
      "/%2f%2fevil.example",
    ];
    for (const value of hostile) {
      expect(resolve(safeNext(value)).origin).toBe(SITE);
    }
  });

  it("does not bounce the user back into the login form or logout", () => {
    expect(safeNext("/login")).toBe("/");
    expect(safeNext("/logout")).toBe("/");
    expect(safeNext("/login?next=/library")).toBe("/");
  });
});
