# Bughunt 2026-11-12 — internal/accounts

## Area scanned
internal/accounts (accounts store: auth, account CRUD, password checks).

## Files read
- internal/accounts/store.go (420 lines, largest non-test file)
- internal/accounts/password_checks_test.go (35 lines, test for the passwordChecks bound)

## Finding
Race in `(*Store).Authenticate` (internal/accounts/store.go:134-149): the account lookup is taken under `s.mu.RLock` (lines 136-143), but the password comparison at line 145 runs *after* `s.mu.RUnlock()` (line 144). Concurrent `Create`/`SetDisabled`/`ResetPassword` take `s.mu.Lock` (lines 230, 251, 277) and mutate `s.data.Accounts` without holding the lock across the comparison. So a sign-in can observe a stale account list (e.g. an account created concurrently is missed, or a username deleted concurrently is not noticed), and the disabled/role check at line 145 is not atomic with the state change.

Real line quoted:
```go
	value := s.data.Accounts[index]
	s.mu.RUnlock()
	if value.Disabled || comparePassword([]byte(value.PasswordHash), []byte(password)) != nil {
```

## Proposed diff
Move the password comparison inside the lock, or re-read the account under `s.mu.RLock` after the unlock:
```go
	value := s.data.Accounts[index]
	s.mu.RUnlock()
	value = s.data.Accounts[index] // re-read under RLock
	s.mu.RLock()
	if value.Disabled || comparePassword([]byte(value.PasswordHash), []byte(password)) != nil {
```
Cleanest fix: hold the read lock across the comparison (compare under `s.mu.RLock`), since `comparePassword` only uses `passwordChecks` (a bounded channel), not `s.data`:
```go
	value := s.data.Accounts[index]
	s.mu.RLock()
	if value.Disabled || comparePassword([]byte(value.PasswordHash), []byte(password)) != nil {
		s.mu.RUnlock()
		return Identity{}, ErrInvalidCredentials
	}
	s.mu.RUnlock()
	return Identity{ID: value.ID, Username: value.Username, Role: value.Role}, nil
```

## Why it is safe
`comparePassword` is already bounded by the `passwordChecks` channel (cap 2..NumCPU), so moving the comparison under the read lock does not reintroduce the CPU burst the test `TestPasswordChecksNeverRunBeyondTheirBound` guards against. No new shared state is touched; the read-lock path is already used by every other read method in this file.
