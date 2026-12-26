// WideCard — the shared 16:9 wide card for Discover's Continue watching and Continue listening rails.
//
// Both rails need the same shape: a landscape frame, title below at 15/600, a second line with an episode/show
// or author on the left and time left on the right, and a progress bar flush with the artwork's bottom edge.
// Sharing one component keeps the two rows identical now and lets the later Discover redesign reuse it instead
// of copying either variant.
import { CoverImage } from "./CoverImage";
import { Inline } from "./Inline";
import { MediaCard } from "./MediaCard";
import { NowPlayingBadge, type NowPlayingCardState } from "./NowPlayingBadge";
import { Text } from "./Text";
import styles from "./WideCard.module.css";

export interface WideCardProps {
  title: string;
  /** Left-hand text on the second line: show / episode line, or the author. */
  detail?: string | undefined;
  /** Right-hand text on the second line: compact time left. */
  timeLeft?: string | undefined;
  /** Artwork URL; audio callers pair this with `wholeArtwork` so the cover is never cropped. */
  artworkUrl: string;
  /** Show the whole cover centered over a backdrop made from the same image (audio artwork). */
  wholeArtwork?: boolean | undefined;
  /** 0–1; omitted when the duration is unknown so no bar claims the item is at the start. */
  progress?: number | undefined;
  /** Present only while this item is the player's current track; draws the interactive badge on the artwork. */
  nowPlaying?: NowPlayingCardState | undefined;
  onClick?: (() => void) | undefined;
}

export function WideCard({
  title,
  detail,
  timeLeft,
  artworkUrl,
  wholeArtwork = false,
  progress,
  nowPlaying,
  onClick,
}: WideCardProps) {
  const detailText = detail ?? "";
  const secondLine =
    detailText !== "" || timeLeft !== undefined ? (
      <Inline justify={detailText === "" ? "flex-end" : "space-between"} align="baseline" gap={8}>
        {detailText !== "" && (
          <Text as="span" size="13" muted className={styles.detail}>
            {detailText}
          </Text>
        )}
        {timeLeft !== undefined && (
          <Text as="span" size="13" muted className={styles.time}>
            {timeLeft}
          </Text>
        )}
      </Inline>
    ) : undefined;

  return (
    <MediaCard
      interactiveDescendants={nowPlaying !== undefined}
      onClick={onClick}
      title={title}
      subtitle={secondLine}
      artwork={
        <CoverImage
          src={artworkUrl}
          alt=""
          ratio="16x9"
          radius="12"
          whole={wholeArtwork}
          fallbackTitle={title}
          progress={progress}
          bottomRight={
            nowPlaying && (
              <NowPlayingBadge
                title={title}
                isPlaying={nowPlaying.isPlaying}
                onTogglePlay={nowPlaying.onTogglePlay}
              />
            )
          }
        />
      }
    />
  );
}
