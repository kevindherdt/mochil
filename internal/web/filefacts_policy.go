package web

import "mochil/internal/isbn"

// The editor's two finding stores are written by jobs that run at the same time, so every write states
// its policy for a value that is already filed for the same version of the same file. The rule in both
// cases is the same: a settled answer is still true of those bytes, so an unresolved answer never
// replaces it. Nothing here consults time -- a fact belongs to a (size, date) pair.

// mergeISBNFinding files incoming over what is already there, except that an unresolved result never
// downgrades a settled one.
func mergeISBNFinding(incoming isbn.Result) func(isbn.Result, bool) isbn.Result {
	return func(stored isbn.Result, haveStored bool) isbn.Result {
		if haveStored && stored.Own != "" && incoming.Own == "" {
			return stored
		}
		return incoming
	}
}

// mergeMatchFinding is the same rule for Hardcover matches: a clear match is not replaced by a job that
// could not decide. A finding written by an older build is the exception: it carries no version, so it is
// the one thing that must be replaced even by an unresolved answer, which is the whole point of
// re-running the lookup after the finding's shape changes.
func mergeMatchFinding(incoming bulkMatch) func(bulkMatch, bool) bulkMatch {
	return func(stored bulkMatch, haveStored bool) bulkMatch {
		if haveStored && stored.Clear && !incoming.Clear && stored.Version >= incoming.Version {
			return stored
		}
		return incoming
	}
}

// rekeyISBNFinding decides what a fact moved onto a rewritten file may do to an answer a concurrent
// job already settled for those bytes: nothing.
func rekeyISBNFinding(moved, existing isbn.Result, haveExisting bool) isbn.Result {
	if haveExisting && existing.Own != "" {
		return existing
	}
	return moved
}

// rekeyMatchFinding is the same rule for moved Hardcover matches.
func rekeyMatchFinding(moved, existing bulkMatch, haveExisting bool) bulkMatch {
	if haveExisting && existing.Clear {
		return existing
	}
	return moved
}
