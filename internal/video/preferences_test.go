package video

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stringPointer(value string) *string { return &value }

func TestPreferenceStoreRejectsTrailingState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	if err := os.WriteFile(path, []byte(`{} {}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenPreferenceStore(path, LanguagePreferences{}); err == nil {
		t.Fatal("video preferences with trailing JSON were accepted")
	}
}

func TestPreferenceStorePersistsPerAccountAndShow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	store, err := OpenPreferenceStore(path, LanguagePreferences{AudioLanguage: "Japanese", SubtitleLanguage: "English"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Set("alice", "anime", "A Show", LanguagePreferences{AudioLanguage: "Korean", SubtitleLanguage: "off"}); err != nil {
		t.Fatal(err)
	}
	effective, override := store.Effective("alice", "anime", "A Show")
	if effective.AudioLanguage != "ko" || effective.SubtitleLanguage != "off" || override.AudioLanguage != "ko" {
		t.Fatalf("unexpected preferences: %#v %#v", effective, override)
	}
	other, _ := store.Effective("alice", "tv", "A Show")
	if other.AudioLanguage != "ja" || other.SubtitleLanguage != "en" {
		t.Fatalf("library override leaked: %#v", other)
	}
	bob, _ := store.Effective("bob", "anime", "A Show")
	if bob.AudioLanguage != "ja" || bob.SubtitleLanguage != "en" {
		t.Fatalf("account override leaked: %#v", bob)
	}
	reopened, err := OpenPreferenceStore(path, LanguagePreferences{})
	if err != nil {
		t.Fatal(err)
	}
	persisted, _ := reopened.Effective("alice", "anime", "A Show")
	if persisted.AudioLanguage != "ko" || persisted.SubtitleLanguage != "off" {
		t.Fatalf("preferences not persisted: %#v", persisted)
	}
}

func TestPreferenceStoreKeepsLegacySharedChoicesAsFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	legacy := `{"films\u0000Old Film":{"audio_language":"jpn","subtitle_language":"spa"}}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenPreferenceStore(path, LanguagePreferences{AudioLanguage: "English", SubtitleLanguage: "French"})
	if err != nil {
		t.Fatal(err)
	}
	effective, _ := store.Effective("alice", "films", "Old Film")
	if effective.AudioLanguage != "ja" || effective.SubtitleLanguage != "es" {
		t.Fatalf("legacy choice not used: %#v", effective)
	}
	if err := store.SetDefaults("alice", PreferencePatch{AudioLanguage: stringPointer("eng")}); err != nil {
		t.Fatal(err)
	}
	effective, _ = store.Effective("alice", "films", "Old Film")
	if effective.AudioLanguage != "en" {
		t.Fatalf("account default did not beat legacy fallback: %#v", effective)
	}
	// A mutation upgrades the file but leaves the old choices readable for other accounts.
	reopened, err := OpenPreferenceStore(path, LanguagePreferences{})
	if err != nil {
		t.Fatal(err)
	}
	bob, _ := reopened.Effective("bob", "films", "Old Film")
	if bob.AudioLanguage != "ja" || bob.SubtitleLanguage != "es" {
		t.Fatalf("legacy choice lost after account write: %#v", bob)
	}
}

func TestPreferenceStoreFirstPickBecomesDefaultAndLaterPickDoesNotChangeIt(t *testing.T) {
	store, err := OpenPreferenceStore("", LanguagePreferences{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPick("alice", "tv", "Show A", PreferencePatch{AudioLanguage: stringPointer("Japanese")}); err != nil {
		t.Fatal(err)
	}
	if defaults := store.AccountDefaults("alice"); defaults.AudioLanguage != "ja" {
		t.Fatalf("first pick did not become default: %#v", defaults)
	}
	if err := store.SetPick("alice", "tv", "Show B", PreferencePatch{AudioLanguage: stringPointer("fre")}); err != nil {
		t.Fatal(err)
	}
	if defaults := store.AccountDefaults("alice"); defaults.AudioLanguage != "ja" {
		t.Fatalf("later pick changed the default: %#v", defaults)
	}
	showB, _ := store.Effective("alice", "tv", "Show B")
	if showB.AudioLanguage != "fr" {
		t.Fatalf("show B choice = %#v", showB)
	}
	showA, _ := store.Effective("alice", "tv", "Show A")
	if showA.AudioLanguage != "ja" {
		t.Fatalf("show A choice = %#v", showA)
	}
}

func TestPreferenceStoreOffWinsOverSubtitleDefaultForOneShow(t *testing.T) {
	store, err := OpenPreferenceStore("", LanguagePreferences{SubtitleLanguage: "English"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetDefaults("alice", PreferencePatch{SubtitleLanguage: stringPointer("eng")}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetPick("alice", "tv", "Show A", PreferencePatch{SubtitleLanguage: stringPointer("Off")}); err != nil {
		t.Fatal(err)
	}
	showA, _ := store.Effective("alice", "tv", "Show A")
	if showA.SubtitleLanguage != "off" {
		t.Fatalf("show A subtitles = %q, want off", showA.SubtitleLanguage)
	}
	showB, _ := store.Effective("alice", "tv", "Show B")
	if showB.SubtitleLanguage != "en" {
		t.Fatalf("show B subtitles = %q, want eng", showB.SubtitleLanguage)
	}
}

func TestPreferenceStoreAccountPickOnlyMatchesItsShowSubject(t *testing.T) {
	store, err := OpenPreferenceStore("", LanguagePreferences{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetDefaults("alice", PreferencePatch{AudioLanguage: stringPointer("eng")}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetPick("alice", "tv", "Show A", PreferencePatch{AudioLanguage: stringPointer("jpn")}); err != nil {
		t.Fatal(err)
	}
	// An item titled like another show gets the account default, not that show's pick.
	effective, override := store.EffectiveForItem("alice", "tv", Item{ID: "ep-9", Show: "Show B", Title: "Show A"})
	if override.AudioLanguage != "" || effective.AudioLanguage != "en" {
		t.Fatalf("unrelated item inherited account pick: effective=%#v override=%#v", effective, override)
	}
	effective, override = store.EffectiveForItem("alice", "tv", Item{ID: "ep-1", Show: "Show A", Title: "Pilot"})
	if override.AudioLanguage != "ja" || effective.AudioLanguage != "ja" {
		t.Fatalf("matching show did not inherit account pick: effective=%#v override=%#v", effective, override)
	}
	// Pre-account choices keep their broader title/id fallback candidates.
	store.legacy[preferenceKey("tv", "Pilot Title")] = LanguagePreferences{AudioLanguage: "fr"}
	effective, override = store.EffectiveForItem("bob", "tv", Item{ID: "ep-2", Show: "Show C", Title: "Pilot Title"})
	if override.AudioLanguage != "" || effective.AudioLanguage != "fr" {
		t.Fatalf("legacy title fallback = effective=%#v override=%#v", effective, override)
	}
}

func TestPreferenceStoreBoundsRememberedShowsOldestFirst(t *testing.T) {
	store, err := OpenPreferenceStore("", LanguagePreferences{})
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index < maximumRememberedShows+1; index++ {
		show := "Show " + string(rune('A'+index%26)) + string(rune('0'+index/26))
		if err := store.SetPick("alice", "tv", show, PreferencePatch{AudioLanguage: stringPointer("eng")}); err != nil {
			t.Fatal(err)
		}
	}
	remembered := store.Remembered("alice")
	if len(remembered) != maximumRememberedShows {
		t.Fatalf("remembered = %d, want %d", len(remembered), maximumRememberedShows)
	}
	oldest := "Show A0"
	if _, override := store.Effective("alice", "tv", oldest); override.AudioLanguage != "" {
		t.Fatalf("oldest show %q was not removed: %#v", oldest, override)
	}
}

func TestPreferenceStoreDeleteAccountRemovesEntries(t *testing.T) {
	store, err := OpenPreferenceStore("", LanguagePreferences{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPick("alice", "tv", "Show A", PreferencePatch{AudioLanguage: stringPointer("jpn")}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetPick("bob", "tv", "Show A", PreferencePatch{AudioLanguage: stringPointer("fre")}); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteAccount("alice"); err != nil {
		t.Fatal(err)
	}
	if defaults := store.AccountDefaults("alice"); !defaults.isZero() {
		t.Fatalf("deleted account defaults remain: %#v", defaults)
	}
	if remembered := store.Remembered("alice"); len(remembered) != 0 {
		t.Fatalf("deleted account shows remain: %#v", remembered)
	}
	bob, _ := store.Effective("bob", "tv", "Show A")
	if bob.AudioLanguage != "fr" {
		t.Fatalf("other account lost its choice: %#v", bob)
	}
}

func TestPreferenceStoreRollsBackFailedSave(t *testing.T) {
	root := t.TempDir()
	blocked := filepath.Join(root, "blocked")
	if err := os.WriteFile(blocked, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenPreferenceStore("", LanguagePreferences{AudioLanguage: "English"})
	if err != nil {
		t.Fatal(err)
	}
	store.path = filepath.Join(blocked, "preferences.json")
	if err := store.Set("alice", "tv", "A Show", LanguagePreferences{AudioLanguage: "Japanese"}); err == nil {
		t.Fatal("save unexpectedly succeeded")
	}
	effective, override := store.Effective("alice", "tv", "A Show")
	if effective.AudioLanguage != "en" || override.AudioLanguage != "" {
		t.Fatalf("failed save remained visible: effective=%#v override=%#v", effective, override)
	}
	if err := store.SetDefaults("alice", PreferencePatch{AudioLanguage: stringPointer("jpn")}); err == nil {
		t.Fatal("defaults save unexpectedly succeeded")
	}
	if defaults := store.AccountDefaults("alice"); !defaults.isZero() {
		t.Fatalf("failed defaults save remained visible: %#v", defaults)
	}
}

func TestPreferenceStoreFileHasVersionAndPreservesLegacyJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	store, err := OpenPreferenceStore(path, LanguagePreferences{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPick("alice", "tv", "Show A", PreferencePatch{SubtitleLanguage: stringPointer("off")}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if document["version"] != float64(preferenceFileVersion) {
		t.Fatalf("preference file version = %#v", document["version"])
	}
	if _, ok := document["accounts"]; !ok {
		t.Fatalf("preference file has no accounts: %s", data)
	}
}

func TestPreferenceStoreCanonicalizesRecognizedLanguagesForStoredValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	raw := "{\"version\":1,\"accounts\":{\"alice\":{\"defaults\":{\"audio_language\":\"jpn\",\"subtitle_language\":\"eng\"}," +
		"\"shows\":{\"tv\\u0000Show A\":{\"audio_language\":\"jpn\",\"subtitle_language\":\"spa\",\"title\":\"Show A\"}}}}}"
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenPreferenceStore(path, LanguagePreferences{})
	if err != nil {
		t.Fatal(err)
	}
	if defaults := store.AccountDefaults("alice"); defaults.AudioLanguage != "ja" || defaults.SubtitleLanguage != "en" {
		t.Fatalf("stored defaults = %#v, want ja/en", defaults)
	}
	remembered := store.Remembered("alice")
	if len(remembered) != 1 || remembered[0].AudioLanguage != "ja" || remembered[0].SubtitleLanguage != "es" {
		t.Fatalf("stored remembered = %#v", remembered)
	}
	effective, override := store.Effective("alice", "tv", "Show A")
	if effective.AudioLanguage != "ja" || effective.SubtitleLanguage != "es" ||
		override.AudioLanguage != "ja" || override.SubtitleLanguage != "es" {
		t.Fatalf("effective = %#v override = %#v", effective, override)
	}
	if err := store.SetPick("alice", "tv", "Show B", PreferencePatch{AudioLanguage: stringPointer("English")}); err != nil {
		t.Fatal(err)
	}
	if defaults := store.AccountDefaults("alice"); defaults.AudioLanguage != "ja" {
		t.Fatalf("existing default changed: %#v", defaults)
	}
	showB, _ := store.Effective("alice", "tv", "Show B")
	if showB.AudioLanguage != "en" {
		t.Fatalf("picked language = %#v, want en", showB)
	}
}

func TestPreferenceStoreSanitizesAndBoundsRememberedTitle(t *testing.T) {
	store, err := OpenPreferenceStore("", LanguagePreferences{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPick("alice", "tv", "Show A", PreferencePatch{
		SubtitleLanguage: stringPointer("off"),
		Title:            "  Hunter	 x  Hunter  ",
	}); err != nil {
		t.Fatal(err)
	}
	remembered := store.Remembered("alice")
	if len(remembered) != 1 || remembered[0].Title != "Hunter x Hunter" {
		t.Fatalf("remembered title = %#v", remembered)
	}
	// A later pick without a title keeps the stored one.
	if err := store.SetPick("alice", "tv", "Show A", PreferencePatch{AudioLanguage: stringPointer("ja")}); err != nil {
		t.Fatal(err)
	}
	if remembered = store.Remembered("alice"); remembered[0].Title != "Hunter x Hunter" {
		t.Fatalf("title lost on update: %#v", remembered)
	}
	long := strings.Repeat("Hunter ", 40)
	if err := store.SetPick("alice", "tv", "Show B", PreferencePatch{
		SubtitleLanguage: stringPointer("off"),
		Title:            long,
	}); err != nil {
		t.Fatal(err)
	}
	for _, choice := range store.Remembered("alice") {
		if choice.Show != "Show B" {
			continue
		}
		if runes := []rune(choice.Title); len(runes) != maximumRememberedTitleRunes {
			t.Fatalf("bounded title runes = %d, want %d", len(runes), maximumRememberedTitleRunes)
		}
		if strings.Contains(choice.Title, "  ") {
			t.Fatalf("title whitespace not collapsed: %q", choice.Title)
		}
	}
}

func TestStoreSubjectTitleResolvesShowsAndFilmsWithoutExposingIds(t *testing.T) {
	store := NewStore("tv", "", "")
	store.publish([]Item{
		{ID: "ep-1", Show: "Show A", Title: "Pilot"},
		{ID: "movie-1", Title: "Overdrive"},
	})
	if got := store.SubjectTitle("Show A"); got != "Show A" {
		t.Fatalf("show subject title = %q", got)
	}
	if got := store.SubjectTitle("film:movie-1"); got != "Overdrive" {
		t.Fatalf("film subject title = %q", got)
	}
	if got := store.SubjectTitle("movie-1"); got != "Overdrive" {
		t.Fatalf("id subject title = %q", got)
	}
	if got := store.SubjectTitle("missing-1"); got != "" {
		t.Fatalf("missing subject title = %q", got)
	}
}
