// MusicCard — deliberately different from Book/VideoCard (memory: "Music deliberately different, artwork
// scarcity"): square artwork, no bookmark/progress chrome, and no format strip — on a lossless library the FLAC strip
// was the same word on every card (Kevin, 7 Dec 2026: "the flac badge is not necessary"); the track page names it.
// The boxed card was retired 24 Dec 2026: artwork (1:1, radius 12, soft shadow) is the card, title below at
// 15/600, artist at 13 muted. The now-playing badge stays a sibling overlay because a <button> cannot contain
// another <button>.
import type { IconName } from "./icons";
import { CoverImage } from "./CoverImage";
import { MediaCard } from "./MediaCard";
import { NowPlayingBadge, type NowPlayingCardState } from "./NowPlayingBadge";

export interface MusicCardProps {
  title: string;
  artist: string;
  coverUrl: string;
  /** The kind glyph on the artwork ("music" for an album, "playlists" for a playlist). Mixed rows pass it. */
  kindIcon?: IconName | undefined;
  /** Present only while this item is the player's current track; draws the interactive badge on the artwork. */
  nowPlaying?: NowPlayingCardState | undefined;
  onClick?: () => void;
}

export function MusicCard({ title, artist, coverUrl, kindIcon, nowPlaying, onClick }: MusicCardProps) {
  return (
    <MediaCard
      onClick={onClick}
      title={title}
      subtitle={artist}
      artwork={
        <CoverImage src={coverUrl} alt="" ratio="1x1" radius="12" fallbackTitle={title} kindIcon={kindIcon} />
      }
      overlay={
        nowPlaying && (
          <NowPlayingBadge title={title} isPlaying={nowPlaying.isPlaying} onTogglePlay={nowPlaying.onTogglePlay} />
        )
      }
    />
  );
}
