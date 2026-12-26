// features/settings/api/videoLanguages.ts — the signed-in account's own video language defaults and remembered
// show/film choices. These live behind /api/video-preferences, which is per account; the server-wide defaults in
// /api/settings stay administrator-only.
import { request } from "../../../lib/http";

/** Languages offered in the pick lists. Values are the codes the server matches, labels are for people. */
export const COMMON_LANGUAGES: { value: string; label: string }[] = [
  { value: "en", label: "English" },
  { value: "nl", label: "Dutch" },
  { value: "ja", label: "Japanese" },
  { value: "fr", label: "French" },
  { value: "de", label: "German" },
  { value: "es", label: "Spanish" },
  { value: "it", label: "Italian" },
  { value: "pt", label: "Portuguese" },
  { value: "ru", label: "Russian" },
  { value: "ko", label: "Korean" },
  { value: "zh", label: "Chinese" },
  { value: "ar", label: "Arabic" },
  { value: "pl", label: "Polish" },
  { value: "sv", label: "Swedish" },
  { value: "no", label: "Norwegian" },
  { value: "da", label: "Danish" },
  { value: "fi", label: "Finnish" },
  { value: "tr", label: "Turkish" },
  { value: "cs", label: "Czech" },
  { value: "el", label: "Greek" },
  { value: "he", label: "Hebrew" },
  { value: "hi", label: "Hindi" },
  { value: "th", label: "Thai" },
  { value: "vi", label: "Vietnamese" },
  { value: "uk", label: "Ukrainian" },
  { value: "id", label: "Indonesian" },
];

// The same aliases the server's language matcher recognises (internal/video/tracks.go), so a stored file code
// such as "jpn" selects "Japanese" instead of appearing as an extra "(current)" entry.
const LANGUAGE_GROUPS =
  "en eng english,nl dut nld dutch nederlands,ja jpn japanese,fr fre fra french francais français,de ger deu german deutsch,es spa spanish espanol español,it ita italian italiano,pt por portuguese portugues português brazilian portuguese,ru rus russian,ko kor korean,zh chi zho chinese mandarin cantonese,ar ara arabic,pl pol polish,sv swe swedish,no nor norwegian nb nob nn nno bokmal bokmål nynorsk norwegian bokmal norwegian bokmål norwegian nynorsk,da dan danish,fi fin finnish,tr tur turkish,cs cze ces czech,el gre ell greek,he heb hebrew iw,hi hin hindi,th tha thai,vi vie vietnamese,uk ukr ukrainian,id ind indonesian".split(",");

const languageAliases = new Map<string, string>();
for (const group of LANGUAGE_GROUPS) {
  const code = group.slice(0, group.indexOf(" "));
  for (const alias of group.split(" ")) languageAliases.set(alias, code);
}

const languageLabels = new Map(COMMON_LANGUAGES.map((option) => [option.value, option.label]));

/** Collapses a stored file code, language name or region tag onto the pick-list code the server matches. */
export function canonicalLanguage(value: string): string {
  const normalized = value.trim().toLowerCase().replace(/\s+/g, " ");
  if (normalized === "") return "";
  if (normalized === "off") return "off";
  const direct = languageAliases.get(normalized);
  if (direct !== undefined) return direct;
  const token = normalized.split(/[-_([,/\t ]/)[0] ?? "";
  const trimmed = token.replace(/^[.:;!?]+|[.:;!?]+$/g, "");
  const aliased = languageAliases.get(trimmed);
  if (aliased !== undefined) return aliased;
  return normalized;
}

/** The selection value for a pick list; audio's empty value stays "File default". */
export function canonicalLanguageChoice(kind: "audio" | "subtitle", value: string): string {
  if (kind === "audio" && value.trim() === "") return "";
  return canonicalLanguage(value);
}

export function languageDisplayName(value: string): string {
  const code = canonicalLanguage(value);
  if (code === "" || code === "off") return code;
  return languageLabels.get(code) ?? value.trim();
}

export interface RememberedLanguageChoice {
  library: string;
  show: string;
  title: string;
  audioLanguage: string;
  subtitleLanguage: string;
}

export interface AccountLanguagePreferences {
  audioLanguage: string;
  subtitleLanguage: string;
  shows: RememberedLanguageChoice[];
}

function readPreferences(raw: unknown): AccountLanguagePreferences {
  const record = typeof raw === "object" && raw !== null ? (raw as Record<string, unknown>) : {};
  const defaults =
    typeof record.defaults === "object" && record.defaults !== null
      ? (record.defaults as Record<string, unknown>)
      : {};
  const rawShows = Array.isArray(record.shows) ? record.shows : [];
  const shows: RememberedLanguageChoice[] = [];
  for (const entry of rawShows) {
    if (typeof entry !== "object" || entry === null) continue;
    const value = entry as Record<string, unknown>;
    if (typeof value.library !== "string" || typeof value.show !== "string") continue;
    shows.push({
      library: value.library,
      show: value.show,
      title: typeof value.title === "string" ? value.title.trim() : "",
      audioLanguage:
        typeof value.audio_language === "string" ? canonicalLanguage(value.audio_language) : "",
      subtitleLanguage:
        typeof value.subtitle_language === "string" ? canonicalLanguage(value.subtitle_language) : "",
    });
  }
  return {
    audioLanguage:
      typeof defaults.audio_language === "string" ? canonicalLanguageChoice("audio", defaults.audio_language) : "",
    subtitleLanguage:
      typeof defaults.subtitle_language === "string"
        ? canonicalLanguageChoice("subtitle", defaults.subtitle_language)
        : "",
    shows,
  };
}

export async function fetchAccountLanguages(): Promise<AccountLanguagePreferences> {
  return readPreferences(await request<unknown>("/api/video-preferences"));
}

export async function saveAccountLanguages(
  audioLanguage: string,
  subtitleLanguage: string,
): Promise<AccountLanguagePreferences> {
  return readPreferences(
    await request<unknown>("/api/video-preferences", {
      method: "PUT",
      body: { audio_language: audioLanguage, subtitle_language: subtitleLanguage },
    }),
  );
}

export async function forgetRememberedShow(library: string, show: string): Promise<void> {
  const params = new URLSearchParams({ library, show });
  await request<void>(`/api/video-preferences?${params.toString()}`, { method: "DELETE" });
}

export async function forgetAllRememberedShows(): Promise<void> {
  await request<void>("/api/video-preferences", { method: "DELETE" });
}

/** Options for a pick list, keeping any stored value the common list does not name visible. */
export function languageOptions(
  kind: "audio" | "subtitle",
  current: string,
): { value: string; label: string }[] {
  const fixed = kind === "audio" ? { value: "", label: "File default" } : { value: "off", label: "Off" };
  const options = [fixed, ...COMMON_LANGUAGES];
  const normalized = canonicalLanguageChoice(kind, current);
  if (normalized !== "" && !options.some((option) => option.value === normalized)) {
    options.push({ value: normalized, label: `${languageDisplayName(current) || current} (current)` });
  }
  return options;
}

/** The title a remembered choice is shown with; never fall back to an internal id. */
export function rememberedChoiceTitle(choice: Pick<RememberedLanguageChoice, "title">): string {
  const title = choice.title.trim();
  return title === "" ? "Unknown show" : title;
}

/** "Hunter x Hunter: Japanese, subtitles off" — readable title and language names. */
export function rememberedChoiceSummary(
  choice: Pick<RememberedLanguageChoice, "title" | "audioLanguage" | "subtitleLanguage">,
): string {
  const title = rememberedChoiceTitle(choice);
  const details: string[] = [];
  if (choice.audioLanguage !== "") {
    details.push(languageDisplayName(choice.audioLanguage) || choice.audioLanguage);
  }
  if (choice.subtitleLanguage !== "") {
    details.push(
      canonicalLanguage(choice.subtitleLanguage) === "off"
        ? "subtitles off"
        : `subtitles ${languageDisplayName(choice.subtitleLanguage) || choice.subtitleLanguage}`,
    );
  }
  return details.length === 0 ? title : `${title}: ${details.join(", ")}`;
}
