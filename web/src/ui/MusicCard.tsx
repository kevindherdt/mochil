// MusicCard — deliberately different from Book/VideoCard (memory: "Music deliberately different, artwork
// scarcity"): square artwork, no bookmark/progress chrome, and no format strip — on a lossless library the FLAC strip
// was the same word on every card (Kevin, 7 Dec 2026: "the flac badge is not necessary"); the track page names it.
// No tag pill either — same ruling as BookCard (Kevin, 22 Nov 2026): a card's kind is a glyph on the artwork,
// not another line of text under the artist.
import type { ComponentType } from "react";
import { CoverImage } from "./CoverImage";
import styles from "./MusicCard.module.css";

export interface MusicCardProps {
  title: string;
  artist: string;
  coverUrl: string;
  /** The kind glyph on the artwork (Music2 for an album, ListMusic for a playlist). */
  kindIcon?: ComponentType<{ size?: number }> | undefined;
  onClick?: () => void;
}

export function MusicCard({ title, artist, coverUrl, kindIcon, onClick }: MusicCardProps) {
  return (
    <button type="button" className={styles.card} onClick={onClick}>
      <CoverImage src={coverUrl} alt="" ratio="1x1" radius="8" kindIcon={kindIcon} />
      <div className={styles.textBlock}>
        <p className={styles.title}>{title}</p>
        <p className={styles.artist}>{artist}</p>
      </div>
    </button>
  );
}
