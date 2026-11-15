# Bug Hunt — 2026-11-12 — internal/web

## Files read
- internal/web/account_identity.go (full, 49 lines)
- internal/web/administrator.go (full, 86 lines)

## Functions checked
- multiServer.authenticateAccount
- multiServer.resolveAccountIdentity
- multiServer.readingAccount
- administratorOnly
- multiServer.authorizeAdministrator
- multiServer.authorizeAdministratorFor
- multiServer.mayEditVaults
- multiServer.isAdministrator

## Findings
No bug found.

What I verified:
- authenticateAccount: the recovery/env-credential path is correctly gated behind
  `m.accounts.RecoveryEnabled()` (line 18); when accounts is set the persisted
  Authenticate result wins first (line 12), and the synthetic administrator identity
  always carries RoleAdministrator (line 31). No path returns a non-admin identity for
  env credentials. Callers (jellyfin_http.go:109, multi.go:326 via sessions.wrap) treat
  the bool return as the gate, consistent with the design.
- resolveAccountIdentity / readingAccount: nil accounts handled explicitly, no deref,
  sensible fallbacks ("default").
- administratorOnly: pure function; HasPrefix checks are anchored with trailing slashes
  where subpaths must match (vaults, narration/voices, accounts, metadata/*, etc.). GET/
  HEAD are the only non-admin-allowed methods on the shared-write paths, matching the
  comments. No admin-only path is reachable by an unchecked method.
- authorizeAdministratorFor / isAdministrator: both short-circuit to allow when
  m.accounts == nil (single-owner) and otherwise require identity.Administrator().
  mayEditVaults delegates to isAdministrator as documented.

Ruled out: race (no shared mutable state in these functions), resource leak, unchecked
error, nil-deref, off-by-one, lock released too early. go vet ./internal/web/ clean;
go test for AdministratorOnly/Account/Jellyfin/AdminGate/Administrator passed (2.083s).

## Proposed diff
None.

## Why it is safe
Behavior is intentional and covered by tests; no triggering sequence produces an
incorrect result.
