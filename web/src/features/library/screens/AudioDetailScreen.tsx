// features/library/screens/AudioDetailScreen.tsx — the mock-up's "big player" ("2 music player big"), for music
// tracks, podcast episodes and audiobook files: all three answer /api/audio and share a shape
// (title/artist-or-album/container/stream_url). Playback is the global player (features/player/PlayerContext),
// not a local <audio> element: the same track keeps playing if the reader navigates away, and the mini player
// (the shell's docked bar) reflects this exact screen's state — and is hidden while this exact screen is open
// (features/player/MiniPlayer.tsx), rather than showing two transports for the same track at once.
//
// 24 Dec 2026 redesign: the shared DetailHeader carries the blurred-poster backdrop, square artwork, display
// title, facts, description and one row of icon actions — one large round primary play/resume (with its progress
// ring) plus the server's download link where it exists. The transport below keeps only the timeline and ±15s
// seeks so there is exactly one primary action on the page.
import { useParams, useRouter } from "@tanstack/react-router";
import type { ReactElement } from "react";
import {
  Async,
  DetailBody,
  DetailHeader,
  DetailHeaderSkeleton,
  Heading,
  IconButton,
  Inline,
  PlaybackControls,
  Page,
  Skeleton,
  Stack,
  Text,
  TextList,
} from "../../../ui";
import { formatTimeLeft } from "../../../ui/formatTime";
import { useAudioDetail } from "../useMediaDetail";
import { useLibraries } from "../useLibraries";
import { AddToPlaylistMenu } from "../PlaylistsView";
import { usePlayer } from "../../player/PlayerContext";
import { useSwipeDownToDismiss } from "../../player/useSwipeDownToDismiss";
import { clock } from "../videoResume";

/** h:mm:ss when there are hours, m:ss otherwise — the same shape the transport uses. */
function formatClock(seconds: number): string {
  const total = Math.max(0, Math.floor(seconds));
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const rest = total % 60;
  const pad = (value: number) => String(value).padStart(2, "0");
  return hours > 0 ? `${hours}:${pad(minutes)}:${pad(rest)}` : `${minutes}:${pad(rest)}`;
}

export function AudioDetailScreen() {
  const { libraryId, itemId } = useParams({ strict: false }) as { libraryId?: string; itemId?: string };
  const router = useRouter();
  const query = useAudioDetail(libraryId, itemId);
  const libraries = useLibraries();
  // The detail JSON has no library_kind, and the shelf's own kind is the only thing that says whether this track can
  // go into a playlist at all — audiobook and podcast items are rejected by the server (validMusicEntry).
  const libraryKind = libraries.data?.find((library) => library.id === libraryId)?.kind ?? "";
  const player = usePlayer();
  const isThisTrack = player.track?.id === itemId && player.track?.libraryId === libraryId;
  const swipe = useSwipeDownToDismiss(() => router.history.back());

  return (
    <div onPointerDown={swipe.onPointerDown} onPointerMove={swipe.onPointerMove} onPointerUp={swipe.onPointerUp} style={swipe.style}>
      <Page wide flush>
        <Async
          query={query}
          skeleton={
            <>
              <DetailHeaderSkeleton posterRatio="1x1" />
              <DetailBody>
                <Stack gap={16}>
                  <Skeleton width="100%" height="var(--chrome-touch-min)" />
                  <Skeleton width="60%" height="var(--font-size-14)" />
                </Stack>
              </DetailBody>
            </>
          }
        >
          {(item) => {
            const title = item.title;
            const subtitle = item.artist ?? item.album_artist ?? item.album ?? "";
            const formatLabel = item.container?.toUpperCase();
            const chapters = (item.chapters ?? []).map((chapter) => ({
              title: chapter.title,
              start: chapter.start_seconds,
              end: chapter.end_seconds,
            }));
            const position = item.progress?.position_seconds ?? 0;
            const duration = item.progress?.duration_seconds ?? item.duration_seconds ?? 0;
            const savedFraction = duration > 0 ? Math.min(1, Math.max(0, position / duration)) : 0;
            const finished = item.progress?.finished === true || savedFraction >= 0.98;
            const canResume =
              position > 5 && !finished && (duration <= 0 || position < duration - 10);
            const timeLeft =
              canResume && duration > 0 ? formatTimeLeft(position, duration) : undefined;
            const fractionNow =
              isThisTrack && player.duration > 0
                ? Math.min(1, Math.max(0, player.position / player.duration))
                : savedFraction;
            const playingThis = isThisTrack && player.isPlaying;
            const primaryLabel = playingThis
              ? "Pause"
              : !isThisTrack && canResume
                ? `Resume at ${clock(position)}`
                : "Play";
            const primaryProgress =
              playingThis || (isThisTrack && player.duration > 0)
                ? fractionNow
                : canResume
                  ? savedFraction
                  : undefined;
            const startPlaying = () => {
              if (isThisTrack) {
                player.togglePlay();
                return;
              }
              if (item.stream_url === undefined) return;
              player.play({
                id: item.id,
                libraryId: libraryId!,
                title,
                subtitle,
                coverUrl: item.artwork_url ?? "",
                formatLabel,
                streamUrl: item.stream_url,
                ...(canResume ? { startAt: position } : {}),
              });
            };
            const primaryIcon =
              playingThis
                ? "pause"
                : isThisTrack
                  ? "play"
                  : libraryKind === "music" || libraryKind === ""
                    ? "play"
                    : "audiobook";
            const facts = [
              subtitle !== "" ? <span key="subtitle">{subtitle}</span> : null,
              item.album !== undefined && item.album !== "" && item.album !== subtitle ? (
                <span key="album">{item.album}</span>
              ) : null,
              formatLabel !== undefined ? <span key="format">{formatLabel}</span> : null,
              timeLeft !== undefined ? <span key="left">{timeLeft}</span> : null,
            ].filter((fact): fact is ReactElement => fact !== null);
            // The queue, on the right at desktop width and below the transport on a phone. It only exists when the
            // shelf that started playback handed its list in — a single file played on its own has nothing after it,
            // and an empty "Up next" panel would be a control with nothing behind it.
            const upNext = (() => {
              const current = player.track;
              const at =
                current === undefined
                  ? -1
                  : player.queue.findIndex(
                      (candidate) => candidate.id === current.id && candidate.libraryId === current.libraryId,
                    );
              return at === -1 ? [] : player.queue.slice(at + 1);
            })();
            const actions = (
              <>
                <IconButton
                  icon={primaryIcon}
                  variant="primary"
                  size="primary"
                  large
                  label={primaryLabel}
                  progress={primaryProgress}
                  disabled={item.stream_url === undefined}
                  onClick={startPlaying}
                />
                {item.download_url !== undefined && item.download_url !== "" && (
                  <IconButton icon="download" href={item.download_url} label="Download" tooltip="Download audio" />
                )}
              </>
            );
            return (
              <>
                <DetailHeader
                  title={title}
                  facts={facts}
                  description={item.description}
                  backdropUrl={item.backdrop_url}
                  posterUrl={item.artwork_url ?? ""}
                  posterAlt={title}
                  posterRatio="1x1"
                  onBack={() => router.history.back()}
                  actions={actions}
                />
                <DetailBody>
                  <Stack gap={24}>
                    {item.stream_url !== undefined && (
                      <PlaybackControls
                        isPlaying={playingThis}
                        position={isThisTrack ? player.position : 0}
                        duration={isThisTrack ? player.duration : 0}
                        onTogglePlay={startPlaying}
                        onSkip={player.skip}
                        onSeek={isThisTrack ? player.seekTo : undefined}
                        showPrimary={false}
                      />
                    )}
                    {/* Saving a track to a playlist belongs here rather than on every card in the grid: this is the
                        screen where a track is actually heard, and the album grid has no menu affordance to hang it on.
                        Music only — the server's playlist entries reject audiobook and podcast items with 400. */}
                    {libraryKind === "music" && libraryId !== undefined && (
                      <AddToPlaylistMenu entry={{ libraryId, itemId: item.id }} />
                    )}

                    {upNext.length > 0 && (
                      <Stack gap={8}>
                        <Heading>Up next</Heading>
                        <TextList
                          label="Up next"
                          items={upNext.map((queued, offset) => ({
                            id: `${queued.libraryId}/${queued.id}`,
                            leading: String(offset + 1),
                            title: queued.title,
                            subtitle: queued.subtitle,
                            onClick: () => {
                              const index = player.queue.findIndex(
                                (candidate) => candidate.id === queued.id && candidate.libraryId === queued.libraryId,
                              );
                              if (index !== -1) player.playQueue(player.queue, index);
                            },
                          }))}
                        />
                      </Stack>
                    )}

                    {chapters.length > 0 && (
                      <Stack gap={8}>
                        <Inline justify="space-between" align="center">
                          <Heading>Chapters</Heading>
                          <Text size="11" muted>
                            {chapters.length}
                          </Text>
                        </Inline>
                        <TextList
                          label="Chapters"
                          items={chapters.map((chapter, index) => {
                            // The chapter playing right now gets the accent bar, so "where am I" is answerable from
                            // this list without looking at the transport.
                            const active = isThisTrack && player.position >= chapter.start && player.position < chapter.end;
                            return {
                              id: `${chapter.start}-${index}`,
                              leading: formatClock(chapter.start),
                              title: chapter.title,
                              active,
                              onClick: () => {
                                if (!isThisTrack) {
                                  if (item.stream_url === undefined) return;
                                  player.play({
                                    id: item.id,
                                    libraryId: libraryId!,
                                    title,
                                    subtitle,
                                    coverUrl: item.artwork_url ?? "",
                                    formatLabel,
                                    streamUrl: item.stream_url,
                                  });
                                }
                                // The element needs a tick to pick up a freshly-set src before a seek lands.
                                window.setTimeout(() => player.seekTo(chapter.start), isThisTrack ? 0 : 250);
                              },
                            };
                          })}
                        />
                      </Stack>
                    )}
                  </Stack>
                </DetailBody>
              </>
            );
          }}
        </Async>
      </Page>
    </div>
  );
}
