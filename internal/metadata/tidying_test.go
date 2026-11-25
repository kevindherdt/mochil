package metadata

import "testing"

// The rows in these tests are copied out of the real `test` library — the shapes the rules exist for, not invented ones.

func TestATitleLeftWithASeparatorLosesItAndKeepsEverythingElse(t *testing.T) {
	result, changed := Tidy(TidyInput{Title: "-EIGHTY-SIX - Volume 01", Series: "86--EIGHTY-SIX", SeriesIndex: float64Ptr(1)})
	if !changed {
		t.Fatal("a title starting with a dash was left alone")
	}
	// The dash goes, and then the series name that the title was repeating goes with it: the series column already says
	// 86--EIGHTY-SIX and the position already says 1, so a title of "Volume 01" is the whole of what is particular to
	// this book. Both rules are named, so either can be reverted on its own.
	if result.Title != "Volume 01" {
		t.Fatalf("title = %q, want the series name and the dash gone", result.Title)
	}
	if result.Rules[0] != RuleStripSeparator || result.Rules[len(result.Rules)-1] != RuleStripSeries {
		t.Fatalf("rules = %v, want %s first and %s last", result.Rules, RuleStripSeparator, RuleStripSeries)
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
	// Once the series and position carry the structure, the title is what is left of it.
	if result.Title != "Volume 02" {
		t.Fatalf("title = %q, want the volume on its own", result.Title)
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
