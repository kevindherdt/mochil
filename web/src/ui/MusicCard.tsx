// MusicCard — deliberately different from Book/VideoCard (memory: "Music deliberately different, artwork
// scarcity"): square artwork, no bookmark/progress chrome, an optional FLAC/format strip replaces the old
// inline FLAC pill (plan B2: "Drop the FLAC chip; album/track cards get a FLAC strip on the artwork").
import { CoverImage } from "./CoverImage";
import { Pill } from "./Pill";
import styles from "./MusicCard.module.css";

export interface MusicCardProps {
  title: string;
  artist: string;
  coverUrl: string;
  formatLabel?: string;
  /** e.g. "Album", "Playlist" — omit for a plain track. */
  tag?: string;
  onClick?: () => void;
}

export function MusicCard({ title, artist, coverUrl, formatLabel, tag, onClick }: MusicCardProps) {
  return (
    <button type="button" className={styles.card} onClick={onClick}>
      <CoverImage src={coverUrl} alt="" ratio="1x1" formatLabel={formatLabel} />
      <div className={styles.textBlock}>
        <p className={styles.title}>{title}</p>
        <p className={styles.artist}>{artist}</p>
        {tag && <Pill>{tag}</Pill>}
      </div>
    </button>
  );
}
