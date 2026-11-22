// features/library/screens/VideoDetailScreen.tsx — a film's detail page. `stream_url` only exists when the file
// is `DirectPlay` (`internal/web/video_catalogue_http.go`'s `streamVideo` 404s on anything that needs the
// transcoder); everything else answers `hls_url` instead, which a bare `<video>` can't read without hls.js. That
// decoder, plus a real player chrome (seek bar, resume-on-leave, subtitle tracks), is `PlayerSlot`'s job and is
// tracked separately (docs/rewrite-progress.md's Blocked section) — this screen plays what it honestly can and
// says so, rather than wiring something that silently fails on half the library.
import { useParams, useRouter } from "@tanstack/react-router";
import { ArrowLeft, Clapperboard } from "lucide-react";
import {
  Async,
  CoverImage,
  Heading,
  IconButton,
  Inline,
  Page,
  Stack,
  Text,
} from "../../../ui";
import { resolutionLabel } from "../api/media";
import { useVideoDetail } from "../useMediaDetail";
import { VideoPlayer } from "../VideoPlayer";

export function VideoDetailScreen() {
  const { libraryId, itemId } = useParams({ strict: false }) as {
    libraryId?: string;
    itemId?: string;
  };
  const router = useRouter();
  const query = useVideoDetail(libraryId, itemId);

  return (
    <Page>
      <Stack gap={16}>
        <IconButton
          icon={ArrowLeft}
          label="Back"
          onClick={() => router.history.back()}
        />
        <Async query={query}>
          {(item) => {
            const title = item.metadata_override?.title ?? item.title;
            const overview = item.metadata_override?.overview ?? item.overview;
            const year = item.metadata_override?.year ?? item.year;
            return (
              <Stack gap={16}>
                <Inline gap={16} align="start">
                  <div style={{ width: 120, flexShrink: 0 }}>
                    <CoverImage
                      src={
                        item.metadata_override?.artwork_url ??
                        item.artwork_url ??
                        ""
                      }
                      alt={title}
                      kindIcon={Clapperboard}
                      radius="8"
                    />
                  </div>
                  <Stack gap={4}>
                    <Heading size="22">{title}</Heading>
                    <Text size="13" muted>
                      {[year?.toString(), resolutionLabel(item)]
                        .filter(Boolean)
                        .join(" · ")}
                    </Text>
                  </Stack>
                </Inline>
                {item.stream_url !== undefined || item.hls_url !== undefined ? (
                  <VideoPlayer
                    libraryId={libraryId!}
                    itemId={item.id}
                    mediaRevision={item.revision}
                    streamUrl={item.stream_url}
                    hlsUrl={item.hls_url}
                    positionSeconds={item.progress?.position_seconds ?? 0}
                    durationSeconds={item.progress?.duration_seconds ?? item.duration_seconds ?? 0}
                  />
                ) : (
                  <Text size="13" muted>
                    This file has no playable source — the server could not find a stream for it. Use the classic app
                    for now.
                  </Text>
                )}
                {overview !== undefined && overview !== "" && (
                  <Text size="14">{overview}</Text>
                )}
              </Stack>
            );
          }}
        </Async>
      </Stack>
    </Page>
  );
}
