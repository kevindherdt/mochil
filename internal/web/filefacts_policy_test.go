package web

import "testing"

// Two jobs write match findings for the same version of the same file: the title search and the ask job, under
// different pool keys. Whichever finishes last used to win outright, so an answer the model could not settle replaced
// a clear match -- and the search then skipped the book as already looked up, so nothing ever recomputed it.
func TestAnUnresolvedMatchDoesNotReplaceASettledOne(t *testing.T) {
	t.Parallel()
	settled := bulkMatch{Clear: true, Version: matchFindingVersion, Picked: "high confidence"}
	unresolved := bulkMatch{Clear: false, Version: matchFindingVersion, Asked: true}
	if got := mergeMatchFinding(unresolved)(settled, true); !got.Clear || got.Picked != "high confidence" {
		t.Fatalf("an unresolved answer replaced a settled match: %+v", got)
	}
	// And an unresolved answer still records itself when nothing settled is filed for those bytes, otherwise a book
	// that was asked about would be asked again on every run.
	if got := mergeMatchFinding(unresolved)(bulkMatch{}, false); got.Clear || !got.Asked {
		t.Fatalf("the first unresolved answer was dropped: %+v", got)
	}
	// A settled answer does replace a settled one: the newer lookup is the better one.
	replacement := bulkMatch{Clear: true, Version: matchFindingVersion, Picked: "picked later"}
	if got := mergeMatchFinding(replacement)(settled, true); got.Picked != "picked later" {
		t.Fatalf("a newer settled match was not taken: %+v", got)
	}
}

// A finding written by a build before the field existed carries no version. Those are the ones a re-run exists to
// replace, so the settled-answer rule must not protect them.
func TestAFindingFromAnOlderBuildIsReplacedEvenByAnUnresolvedAnswer(t *testing.T) {
	t.Parallel()
	stale := bulkMatch{Clear: true} // no Version: written before findings were versioned
	unresolved := bulkMatch{Clear: false, Version: matchFindingVersion}
	if got := mergeMatchFinding(unresolved)(stale, true); got.Clear {
		t.Fatalf("a finding from an older build survived the refresh that exists to replace it: %+v", got)
	}
}
