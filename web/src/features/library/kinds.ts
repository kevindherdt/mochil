// features/library/kinds.ts — maps a real library's `kind` string (internal/web's libraryView.Kind, the same
// value library-pills.js's KIND_ICON keyed on) to an icon and a human tag label. Kept here, not in ui/, because
// which kinds exist and what they're called is server/domain knowledge, not a presentational concern.
import type { ComponentType } from "react";
import { BookOpen, Headphones, Clapperboard, BookImage, FileText, Music2 } from "lucide-react";

export interface KindMeta {
  icon: ComponentType<{ size?: number }>;
  /** The one pill a BookCard shows below the author (plan: "cover -> title -> author -> one pill"). */
  tag: string;
}

const KIND_META: Record<string, KindMeta> = {
  books: { icon: BookOpen, tag: "Book" },
  audio: { icon: Headphones, tag: "Audiobook" },
  audiobooks: { icon: Headphones, tag: "Audiobook" },
  video: { icon: Clapperboard, tag: "Video" },
  manga: { icon: BookImage, tag: "Manga" },
  comics: { icon: BookImage, tag: "Comic" },
  documents: { icon: FileText, tag: "Document" },
  music: { icon: Music2, tag: "Album" },
};

const DEFAULT_META: KindMeta = { icon: BookOpen, tag: "Book" };

export function kindMeta(kind: string): KindMeta {
  return KIND_META[kind.toLowerCase()] ?? DEFAULT_META;
}

/** The "book family" (plan ui-overhaul-plan.md §4.3's "card families, three not nine") — kinds this screen
    knows how to render with BookCard. Video and music libraries get their own screens later (they use
    VideoCard/MusicCard, which need different real data shapes this slice doesn't fetch). */
const BOOK_FAMILY_KINDS = new Set(["books", "audio", "audiobooks", "manga", "comics", "documents"]);

export function isBookFamily(kind: string): boolean {
  return BOOK_FAMILY_KINDS.has(kind.toLowerCase());
}
