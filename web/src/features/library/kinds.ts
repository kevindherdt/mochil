// features/library/kinds.ts — maps a real library's `kind` string (internal/web's libraryView.Kind, the same
// value library-pills.js's KIND_ICON keyed on) to the glyph a card shows on its artwork. Kept here, not in ui/,
// because which kinds exist is server/domain knowledge, not a presentational concern.
//
// There is deliberately no label/tag here: cards no longer carry a text pill under the author (Kevin, 22 Nov
// 2026 — the kind is an icon on the cover instead), so a kind maps to exactly one thing, its glyph.
import type { IconName } from "../../ui/icons";

export interface KindMeta {
  icon: IconName;
}

const KIND_META: Record<string, KindMeta> = {
  books: { icon: "book" },
  audiobooks: { icon: "audiobook" },
  audio: { icon: "audiobook" },
  video: { icon: "video" },
  movies: { icon: "video" },
  tv: { icon: "video" },
  anime: { icon: "video" },
  manga: { icon: "comics" },
  comics: { icon: "comics" },
  documents: { icon: "document" },
  music: { icon: "music" },
  podcasts: { icon: "podcast" },
};

const DEFAULT_META: KindMeta = { icon: "book" };

export function kindMeta(kind: string): KindMeta {
  return KIND_META[kind.toLowerCase()] ?? DEFAULT_META;
}

/**
 * The switcher's glyph for a *library*, which needs more than `kind`: this server reports `kind: "books"` for
 * Light Novels, Storyteller and Testbooks alike, so a kind-only lookup drew the same open-book icon on every pill —
 * the mock-up's row is readable partly because each shelf has its own glyph. The legacy library-pills.js solved the
 * same problem by falling back to the library id, and this ports that rule (id patterns first, since they are more
 * specific, then kind).
 */
export function libraryIcon(kind: string, id: string): IconName {
  const k = kind.toLowerCase();
  const i = id.toLowerCase();
  if (/audiobook|storyteller|podcast|audio/.test(i)) return k === "podcasts" ? "podcast" : "audiobook";
  if (/movie|series|tv|film|anime/.test(i)) return "video";
  if (/manga|comic/.test(i)) return "comics";
  if (/music|album|song/.test(i)) return "music";
  if (/test|text|scripture|doc|paper/.test(i)) return "document";
  return kindMeta(k).icon;
}

/** The three card families (plan ui-overhaul-plan.md §4.3: "card families, three not nine"):
 *  - **book** — cover, title, author. Also audiobooks, manga and documents: same 2:3 card.
 *  - **video** — movies/TV/anime. Same card as a book: a poster is 2:3 too, so nothing is gained by a second
 *    component, and the mock-up draws Movies/TV exactly like Books.
 *  - **music** — square artwork, no progress chrome (artwork scarcity, per the plan).
 *  Anything else (a notes vault) isn't a shelf this screen browses. */
export type CardFamily = "book" | "video" | "music" | "none";

const BOOK_FAMILY_KINDS = new Set(["books", "audio", "audiobooks", "manga", "comics", "documents"]);
const VIDEO_FAMILY_KINDS = new Set(["video", "movies", "tv", "anime"]);
const MUSIC_FAMILY_KINDS = new Set(["music", "podcasts"]);

export function cardFamily(kind: string): CardFamily {
  const k = kind.toLowerCase();
  if (BOOK_FAMILY_KINDS.has(k)) return "book";
  if (VIDEO_FAMILY_KINDS.has(k)) return "video";
  if (MUSIC_FAMILY_KINDS.has(k)) return "music";
  return "none";
}

export function isBookFamily(kind: string): boolean {
  return cardFamily(kind) === "book";
}

/** Which endpoint a shelf's items come from. This is *not* the same question as which card draws them: audiobooks
 *  are a book card over the audio store (410 files, 0 catalogue rows), while movies are a book card over the video
 *  store. Getting this wrong is what made Music claim to be empty — /api/books knows nothing about audio. */
export type ShelfSource = "catalogue" | "audio" | "videos" | "shows";

export function shelfSource(kind: string): ShelfSource {
  switch (kind.toLowerCase()) {
    case "audiobooks":
    case "audio":
    case "music":
    case "podcasts":
      return "audio";
    case "movies":
      return "videos";
    // A series library is a list of shows, not of 40 loose episodes.
    case "tv":
    case "anime":
    case "video":
      return "shows";
    default:
      return "catalogue";
  }
}

/** The muted type word a video shelf carries beside its name: movies → Movies, tv → Shows, anime → Anime,
 *  video → Videos. Every other kind is not a video shelf and has no type label. An inferred-kind Jellyfin view
 *  (an untyped folder of loose files) is labelled Files instead of guessing Shows/Movies. */
export function videoTypeLabel(kind: string, inferred = false): string | undefined {
  let label: string | undefined;
  switch (kind.toLowerCase()) {
    case "movies":
      label = "Movies";
      break;
    case "tv":
      label = "Shows";
      break;
    case "anime":
      label = "Anime";
      break;
    case "video":
      label = "Videos";
      break;
    default:
      return undefined;
  }
  return inferred ? "Files" : label;
}

/** The type label to show beside a shelf's name, or undefined when the name already says it ("Movies", "TV",
 *  "Series", "Film", "Anime", …). Synonyms count as already saying it: "series"/"tv" for Shows, "film"/"movie"
 *  for Movies, and "file" for an inferred-kind Jellyfin view's Files label. */
export function videoShelfTypeLabel(name: string, kind: string, inferred = false): string | undefined {
  const label = videoTypeLabel(kind, inferred);
  if (label === undefined) return undefined;
  const lower = name.toLowerCase();
  const synonyms: Record<string, string[]> = {
    Movies: ["movie", "film"],
    Shows: ["show", "series", "tv"],
    Anime: ["anime"],
    Videos: ["video"],
    Files: ["file"],
  };
  if ((synonyms[label] ?? []).some((word) => lower.includes(word))) return undefined;
  return label;
}

/** Whether this screen can browse the shelf at all (everything except a notes vault). */
export function isShelvable(kind: string): boolean {
  return cardFamily(kind) !== "none";
}

/** A notes wiki/vault is not a shelf you browse for books. The legacy app's library pill row already excluded
    these (library-pills.js's isNotesShelf) — the new switcher must match, or a vault landed as the first pill
    and as the app's landing view. */
const NOTE_KINDS = new Set(["vault", "notes", "wiki"]);

/** Server-side Jellyfin library ids carry this prefix (internal/jellyfinsource.LibraryIDPrefix). The legacy
 *  `jellyfin:` prefix is reserved for the Android app's on-device source, and these libraries have no TMDB match
 *  pencil or metadata overrides. */
export const JELLYFIN_SERVER_LIBRARY_PREFIX = "jellyfin-srv:";

export function isJellyfinServerLibrary(libraryId: string | undefined): boolean {
  return libraryId !== undefined && libraryId.startsWith(JELLYFIN_SERVER_LIBRARY_PREFIX);
}

export function isNoteShelf(kind: string): boolean {
  return NOTE_KINDS.has(kind.toLowerCase());
}

/** Why a shelf this screen still can't render is empty — the shelf's own kind, not one blanket sentence. Only the
    notes vault is left: books/audiobooks/manga share the book card, video shelves share it too (a poster is 2:3
    like a cover), and music has the square MusicCard. */
export function unbuiltReason(kind: string): string {
  switch (kind.toLowerCase()) {
    case "vault":
    case "notes":
    case "wiki":
      return "the notes vault gets its own screen";
    default:
      return "this shelf type isn't built yet";
  }
}
