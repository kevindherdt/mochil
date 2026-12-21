// MusicCard — deliberately different from Book/VideoCard (memory: "Music deliberately different, artwork
// scarcity"): square artwork, no bookmark/progress chrome, and no format strip — on a lossless library the FLAC strip
// was the same word on every card (Kevin, 7 Dec 2026: "the flac badge is not necessary"); the track page names it.
// No tag pill either — same ruling as BookCard (Kevin, 22 Nov 2026): a card's kind is a glyph on the artwork,
// not another line of text under the artist.
import type { ComponentType } from "react";
import { CoverImage } from "./CoverImage";
import { NowPlayingBadge, type NowPlayingCardState } from "./NowPlayingBadge";
import styles from "./MusicCard.module.css";

export interface MusicCardProps {
  title: string;
  artist: string;
  coverUrl: string;
  /** The kind glyph on the artwork (Music2 for an album, ListMusic for a playlist). */
  kindIcon?: ComponentType<{ size?: number }> | undefined;
  /** Present only while this item is the player's current track; draws the interactive badge on the artwork. */
  nowPlaying?: NowPlayingCardState | undefined;
  onClick?: () => void;
}

/** The card stays a real <button> so its default rendering (UA button metrics, baked into the gallery visual
    baselines per engine) does not move. The now-playing badge is a sibling overlay rather than a child, because a
    <button> cannot legally contain another <button>; the wrapper mirrors CoverImage's artwork box so the badge sits
    bottom-right on the cover, clear of the printed title. */
export function MusicCard({ title, artist, coverUrl, kindIcon, nowPlaying, onClick }: MusicCardProps) {
  return (
    <div className={styles.cardWrap}>
      <button type="button" className={styles.card} onClick={onClick}>
        <CoverImage src={coverUrl} alt="" ratio="1x1" radius="8" kindIcon={kindIcon} />
        <div className={styles.textBlock}>
          <p className={styles.title}>{title}</p>
          <p className={styles.artist}>{artist}</p>
        </div>
      </button>
      {nowPlaying && (
        <span className={styles.badgeSlot}>
          <NowPlayingBadge title={title} isPlaying={nowPlaying.isPlaying} onTogglePlay={nowPlaying.onTogglePlay} />
        </span>
      )}
    </div>
  );
}
