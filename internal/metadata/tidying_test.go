package metadata

import "testing"

// The rows in these tests are copied out of the real `test` library — the shapes the rules exist for, not invented ones.

func TestATitleLeftWithASeparatorLosesItAndKeepsEverythingElse(t *testing.T) {
	result, changed := Tidy(TidyInput{Title: "-EIGHTY-SIX - Volume 01", Series: "86--EIGHTY-SIX", SeriesIndex: float64Ptr(1)})
	if !changed {
		t.Fatal("a title starting with a dash was left alone")
	}
	// The dash goes — and that is all. This library's series and position are already right, so restructuring the title
	// into "Volume 01" would trade a defect for a title that says less than the one it replaced.
	if result.Title != "EIGHTY-SIX - Volume 01" {
		t.Fatalf("title = %q, want only the dash gone", result.Title)
	}
	if len(result.Rules) != 1 || result.Rules[0] != RuleStripSeparator {
		t.Fatalf("rules = %v, want exactly %s", result.Rules, RuleStripSeparator)
	}
	if result.Unsure {
		t.Fatal("stripping a separator is not a guess")
	}
}

func TestASideStoryBecomesASubSeriesOfItsSeries(t *testing.T) {
	result, changed := Tidy(TidyInput{
		Title:  "-EIGHTY-SIX - Side Stories - Volume 02",
		Series: "86--EIGHTY-SIX",
		Role:   "side_story",
	})
	if !changed {
		t.Fatal("a side story with a leading dash was left alone")
	}
	if result.Series != "86--EIGHTY-SIX — Side Stories" {
		t.Fatalf("series = %q, want the sub-series named under the series", result.Series)
	}
	if result.SeriesIndex == nil || *result.SeriesIndex != 2 {
		t.Fatalf("volume = %v, want 2", result.SeriesIndex)
	}
	if result.Title != "EIGHTY-SIX - Side Stories - Volume 02" {
		t.Fatalf("title = %q, want only the separator gone", result.Title)
	}
}

// When the name after the series carries the book's own title, that title is worth recovering — this is the case where
// restructuring is a real gain rather than a rearrangement.
func TestAPerBookTitleAfterTheVolumeIsRecovered(t *testing.T) {
	result, _ := Tidy(TidyInput{Title: "Baccano! - Volume 04 - 1932 - Drugs & The Dominos", Series: "Baccano!", SeriesIndex: float64Ptr(4)})
	if result.Title != "1932 - Drugs & The Dominos" {
		t.Fatalf("title = %q, want the book's own title", result.Title)
	}
	// And a volume with no name of its own is left alone, because "Volume 10" is not a title.
	quiet, changed := Tidy(TidyInput{Title: "Ascendance of a Bookworm - Volume 10", Series: "Ascendance of a Bookworm", SeriesIndex: float64Ptr(10)})
	if changed || quiet.Title != "Ascendance of a Bookworm - Volume 10" {
		t.Fatalf("changed=%v title=%q, want the title untouched", changed, quiet.Title)
	}
}

// A filename tag is not a title: stripping the series prefix must not leave "Complete" behind as the book's name.
func TestAStatusWordIsNotATitle(t *testing.T) {
	result, changed := Tidy(TidyInput{
		Title:  "As The Villainess, I Reject These Happy-Bad Endings! - Complete",
		Series: "As The Villainess, I Reject These Happy-Bad Endings!",
	})
	if changed || result.Title != "As The Villainess, I Reject These Happy-Bad Endings! - Complete" {
		t.Fatalf("changed=%v title=%q, want the title untouched", changed, result.Title)
	}
}

func TestAVolumeOfANoSuchSeriesNamesTheSeries(t *testing.T) {
	result, _ := Tidy(TidyInput{Title: "Dune - Volume 3"})
	if result.Series != "Dune" || result.SeriesIndex == nil || *result.SeriesIndex != 3 {
		t.Fatalf("series/index = %q/%v, want Dune/3", result.Series, result.SeriesIndex)
	}
}

func TestATitleThatIsJustANumberIsNotAVolume(t *testing.T) {
	for _, title := range []string{"1984 - A Novel", "11/22/63", "2001 - A Space Odyssey"} {
		result, changed := Tidy(TidyInput{Title: title})
		if changed || result.Series != "" || result.SeriesIndex != nil {
			t.Errorf("%q was treated as a volume: %+v", title, result)
		}
	}
}

func TestADistributionTagIsNotPartOfTheTitle(t *testing.T) {
	result, changed := Tidy(TidyInput{Title: "Dune (epub)"})
	if !changed || result.Title != "Dune" {
		t.Fatalf("title = %q changed=%v, want Dune", result.Title, changed)
	}
}

func TestSpacesAndRepeatedNamesAreCollapsed(t *testing.T) {
	result, _ := Tidy(TidyInput{Title: "Dune   -   Messiah"})
	if result.Title != "Dune - Messiah" {
		t.Fatalf("title = %q, want the doubled spaces collapsed", result.Title)
	}

	result, _ = Tidy(TidyInput{Title: "Dune Dune Messiah", Series: "Dune"})
	if result.Title != "Messiah" {
		t.Fatalf("title = %q, want the repeated series name taken off the front", result.Title)
	}
}

func TestAuthorsLoseSeparatorsBlanksAndUnknown(t *testing.T) {
	result, changed := Tidy(TidyInput{Title: "Dune", Authors: []string{"- Asato Asato ", "", "Unknown", "Asato asato"}})
	if !changed {
		t.Fatal("authors were left as they were")
	}
	if len(result.Authors) != 1 || result.Authors[0] != "Asato Asato" {
		t.Fatalf("authors = %v, want one cleaned name", result.Authors)
	}
}

func TestAnAlreadyCleanRowIsLeftAlone(t *testing.T) {
	result, changed := Tidy(TidyInput{
		Title:       "The Last Wish",
		Series:      "The Witcher",
		SeriesIndex: float64Ptr(1),
		Authors:     []string{"Andrzej Sapkowski"},
	})
	if changed {
		t.Fatalf("a clean row was changed: %+v", result)
	}
}

func float64Ptr(value float64) *float64 { return &value }
