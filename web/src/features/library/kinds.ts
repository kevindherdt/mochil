// features/library/kinds.ts — maps a real library's `kind` string (internal/web's libraryView.Kind, the same
// value library-pills.js's KIND_ICON keyed on) to the glyph a card shows on its artwork. Kept here, not in ui/,
// because which kinds exist is server/domain knowledge, not a presentational concern.
//
// There is deliberately no label/tag here: cards no longer carry a text pill under the author (Kevin, 22 Nov
// 2026 — the kind is an icon on the cover instead), so a kind maps to exactly one thing, its glyph.
import type { ComponentType } from "react";
import { BookOpen, Headphones, Clapperboard, BookImage, FileText, Music2, Mic } from "lucide-react";

export interface KindMeta {
  icon: ComponentType<{ size?: number }>;
}

const KIND_META: Record<string, KindMeta> = {
  books: { icon: BookOpen },
  audio: { icon: Headphones },
  audiobooks: { icon: Headphones },
  video: { icon: Clapperboard },
  movies: { icon: Clapperboard },
  tv: { icon: Clapperboard },
  anime: { icon: Clapperboard },
  manga: { icon: BookImage },
  comics: { icon: BookImage },
  documents: { icon: FileText },
  music: { icon: Music2 },
  podcasts: { icon: Mic },
};

const DEFAULT_META: KindMeta = { icon: BookOpen };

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
export function libraryIcon(kind: string, id: string): ComponentType<{ size?: number }> {
  const k = kind.toLowerCase();
  const i = id.toLowerCase();
  if (/audiobook|storyteller|podcast|audio/.test(i)) return k === "podcasts" ? Mic : Headphones;
  if (/movie|series|tv|film|anime/.test(i)) return Clapperboard;
  if (/manga|comic/.test(i)) return BookImage;
  if (/music|album|song/.test(i)) return Music2;
  if (/test|text|scripture|doc|paper/.test(i)) return FileText;
  return kindMeta(k).icon;
}

/** The "book family" (plan ui-overhaul-plan.md §4.3's "card families, three not nine") — kinds this screen
    knows how to render with BookCard. Video and music libraries get their own screens later (they use
    VideoCard/MusicCard, which need different real data shapes this slice doesn't fetch). */
const BOOK_FAMILY_KINDS = new Set(["books", "audio", "audiobooks", "manga", "comics", "documents"]);

export function isBookFamily(kind: string): boolean {
  return BOOK_FAMILY_KINDS.has(kind.toLowerCase());
}

/** A notes wiki/vault is not a shelf you browse for books. The legacy app's library pill row already excluded
    these (library-pills.js's isNotesShelf) — the new switcher must match, or a vault landed as the first pill
    and as the app's landing view. */
const NOTE_KINDS = new Set(["vault", "notes", "wiki"]);

export function isNoteShelf(kind: string): boolean {
  return NOTE_KINDS.has(kind.toLowerCase());
}

/** Why a shelf this screen can't render yet is empty — the shelf's own kind, not one blanket sentence.
    ("video and music shelves get their own card type next" was wrong for this server's notes vault, which is
    what a visitor actually landed on before the default moved to a renderable shelf.) */
export function unbuiltReason(kind: string): string {
  switch (kind.toLowerCase()) {
    case "video":
    case "movies":
    case "tv":
    case "anime":
      return "video shelves get their own card next";
    case "music":
    case "podcasts":
      return "music shelves get their own card next";
    case "vault":
      return "the notes vault gets its own screen";
    default:
      return "this shelf type isn't built yet";
  }
}
