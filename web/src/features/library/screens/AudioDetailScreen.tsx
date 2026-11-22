// features/library/screens/AudioDetailScreen.tsx — the mock-up's "big player" ("2 music player big"), for music
// tracks, podcast episodes and audiobook files: all three answer /api/audio and share a shape
// (title/artist-or-album/container/stream_url). Playback is the global player (features/player/PlayerContext),
// not a local <audio> element: the same track keeps playing if the reader navigates away, and the mini player
// (the shell's docked bar) reflects this exact screen's state rather than a second, disconnected one.
//
// Left out of the mock-up on purpose, and said so rather than faked: AI voice narration / Whispersync (a
// different subsystem — book narration, not generic audio playback), the favourite heart, and a queue/next-track
// (nothing here hands the player a playlist to advance through yet). Drag-to-seek is also not built — the
// progress line is display-only; -15/+15 are real seeks.
import { useNavigate, useParams } from "@tanstack/react-router";
import { ArrowLeft, Music2 } from "lucide-react";
import { Async, CoverImage, Heading, IconButton, Inline, PlaybackControls, Page, Stack, Text } from "../../../ui";
import { useAudioDetail } from "../useMediaDetail";
import { usePlayer } from "../../player/PlayerContext";

export function AudioDetailScreen() {
  const { libraryId, itemId } = useParams({ strict: false }) as { libraryId?: string; itemId?: string };
  const navigate = useNavigate();
  const query = useAudioDetail(libraryId, itemId);
  const player = usePlayer();
  const isThisTrack = player.track?.id === itemId;

  return (
    <Page>
      <Stack gap={16}>
        <IconButton icon={ArrowLeft} label="Back" onClick={() => void navigate({ to: "/library" })} />
        <Async query={query}>
          {(item) => {
            const title = item.title;
            const subtitle = item.artist ?? item.album_artist ?? item.album ?? "";
            return (
              <Stack gap={16}>
                <Inline gap={16} align="start">
                  <div style={{ width: 160, flexShrink: 0, margin: "0 auto" }}>
                    <CoverImage src={item.artwork_url ?? ""} alt={title} ratio="1x1" kindIcon={Music2} radius="8" />
                  </div>
                </Inline>
                <Stack gap={4} align="center">
                  <Heading size="22">{title}</Heading>
                  <Text muted>{subtitle}</Text>
                  <Text size="13" muted>
                    {[item.album, item.container?.toUpperCase()].filter(Boolean).join(" · ")}
                  </Text>
                </Stack>
                {item.stream_url !== undefined && (
                  <PlaybackControls
                    isPlaying={isThisTrack && player.isPlaying}
                    position={isThisTrack ? player.position : 0}
                    duration={isThisTrack ? player.duration : 0}
                    onTogglePlay={() =>
                      isThisTrack
                        ? player.togglePlay()
                        : player.play({
                            id: item.id,
                            libraryId: libraryId!,
                            title,
                            subtitle,
                            coverUrl: item.artwork_url ?? "",
                            formatLabel: item.container?.toUpperCase(),
                            streamUrl: item.stream_url!,
                          })
                    }
                    onSkip={player.skip}
                  />
                )}
                {item.description !== undefined && item.description !== "" && <Text size="14">{item.description}</Text>}
              </Stack>
            );
          }}
        </Async>
      </Stack>
    </Page>
  );
}

/** Once this track is the one actually loaded into the player, its real position/duration drive the controls;
    until then, the circle is a plain "Play" button that hands the track to the player (`onTogglePlay` above). */
