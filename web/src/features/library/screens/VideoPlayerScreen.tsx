// features/library/screens/VideoPlayerScreen.tsx — the route for /play/{library}/{item}. Deliberately thin: it reads
// the route, loads the item, and hands everything to VideoPlayback. Screens compose; features own layout (law L2).
//
// The shell hides its chrome for this path (app/router.tsx's ShellLayout sets `bare`), which is what makes the player
// own the whole screen instead of sharing it with the dock — the thing "Plex styled" was actually asking for.
import { useNavigate, useParams, useRouter, useSearch } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { IconButton, Inline, Text } from "../../../ui";
import { VideoPlayerMessage } from "../../../ui/VideoPlayerSurface";
import { useVideoDetail } from "../useMediaDetail";
import { VideoPlayback } from "../VideoPlayback";
import { videoPreferenceKey } from "../api/videoPreferences";
import { useVideoAnswerFresh } from "../../../lib/videoPreferenceRefresh";

/** Route track params are stream indexes; anything but a plain non-negative integer is treated as absent. */
function trackIndexParam(value: string | undefined): number | undefined {
  if (value === undefined || !/^\d+$/.test(value)) return undefined;
  const parsed = Number(value);
  return Number.isSafeInteger(parsed) ? parsed : undefined;
}

export function VideoPlayerScreen() {
  const { libraryId, itemId } = useParams({ strict: false }) as { libraryId?: string; itemId?: string };
  // `?restart=1` is the detail page's "From the start" next to "Resume from 12:34". It is read once and then
  // removed from the address: left in place, a reload, a bookmark or a back/forward return silently restarted the
  // film from zero and the next progress write overwrote the real position with that seek.
  const search = useSearch({ strict: false }) as {
    restart?: string;
    source?: string;
    audio?: string;
    subtitle?: string;
  };
  const [restart] = useState(() => search.restart === "1");
  // `?source=<mediaSourceId>` is the Jellyfin version picked on the detail screen; absent keeps the default.
  const sourceId = search.source === undefined || search.source === "" ? undefined : search.source;
  // `?audio=` / `?subtitle=` are the pre-play track picks. Only a non-negative integer gets past here; an index
  // the item does not actually have is rejected by VideoPlayback, which falls back to its own defaults.
  // An explicit `subtitle=off` wins over a stored subtitle default, while old addresses without it keep working.
  const initialAudioIndex = trackIndexParam(search.audio);
  const initialSubtitleIndex = trackIndexParam(search.subtitle);
  const initialSubtitleOff = search.subtitle === "off";
  const router = useRouter();
  const navigate = useNavigate();
  const query = useVideoDetail(libraryId, itemId, sourceId);
  // A stale answer (invalidated by a language pick) must not start the player with old tracks: wait for the fresh
  // answer first. Once this player session is running, an invalidation or source switch never unmounts it, so the
  // video that is playing is not reloaded or seeked; a new source version still waits for its own fresh answer.
  const routeKey = `${libraryId ?? ""}\u0000${itemId ?? ""}\u0000${sourceId ?? ""}`;
  const [activeReadyKey, setActiveReadyKey] = useState<string | undefined>(undefined);
  const [mountedPlayer, setMountedPlayer] = useState(false);
  const answerFresh = useVideoAnswerFresh(query.data);
  const freshForRoute = query.data !== undefined && answerFresh && !query.isPlaceholderData;
  if (freshForRoute) {
    if (activeReadyKey !== routeKey) setActiveReadyKey(routeKey);
    if (!mountedPlayer) setMountedPlayer(true);
  }
  const routeReady = activeReadyKey === routeKey;

  useEffect(() => {
    if (search.restart === undefined) return;
    void navigate({
      to: "/play/$libraryId/$itemId",
      params: { libraryId: libraryId!, itemId: itemId! },
      search: (previous) => ({ ...previous, restart: undefined }),
      replace: true,
    });
  }, [search.restart, navigate, libraryId, itemId]);

  const errorView = (
    <VideoPlayerMessage>
      <Text size="14" tone="error">This video could not be loaded.</Text>
      <Inline gap={8}>
        <IconButton icon="retry" label="Retry" variant="primary" onClick={() => void query.refetch()} />
        <IconButton icon="back" label="Back" variant="filled" onClick={() => router.history.back()} />
      </Inline>
    </VideoPlayerMessage>
  );
  const openingView = (
    <VideoPlayerMessage>
      <Text size="13" muted>Opening…</Text>
    </VideoPlayerMessage>
  );
  if (!mountedPlayer && (query.data === undefined || !routeReady)) {
    return query.data === undefined && query.isError ? errorView : openingView;
  }
  const item = query.data;
  if (item === undefined) {
    return query.isError ? errorView : openingView;
  }

  function updatePlaySearch(patch: { audio?: string | undefined; subtitle?: string | undefined; source?: string }) {
    void navigate({
      to: "/play/$libraryId/$itemId",
      params: { libraryId: libraryId!, itemId: itemId! },
      search: (previous) => ({ ...previous, ...patch }),
      replace: true,
    });
  }

  return (
    <VideoPlayback
      libraryId={libraryId!}
      itemId={itemId!}
      title={item.metadata_override?.title ?? item.title}
      mediaRevision={item.revision}
      streamUrl={item.stream_url}
      hlsUrl={item.hls_url}
      sourceId={sourceId}
      detailPending={query.isPlaceholderData || !routeReady}
      versions={item.versions}
      preferenceKey={videoPreferenceKey(item)}
      positionSeconds={restart ? 0 : (item.progress?.position_seconds ?? 0)}
      serverPositionSeconds={item.progress?.position_seconds ?? 0}
      durationSeconds={item.progress?.duration_seconds ?? item.duration_seconds ?? 0}
      audioTracks={item.audio_streams}
      subtitleTracks={item.subtitle_streams}
      defaultAudioIndex={item.audio_track_index}
      defaultSubtitleIndex={item.subtitle_track_index}
      initialAudioIndex={initialAudioIndex}
      initialSubtitleIndex={initialSubtitleIndex}
      initialSubtitleOff={initialSubtitleOff}
      onAudioTrackChange={(index) => updatePlaySearch({ audio: String(index) })}
      onSubtitleTrackChange={(index) =>
        updatePlaySearch({ subtitle: index === undefined ? "off" : String(index) })
      }
      onVersionChange={(next) =>
        updatePlaySearch({ source: next, audio: undefined, subtitle: undefined })
      }
      onBack={() => router.history.back()}
      onOpenDetail={() =>
        void navigate({ to: "/library/video/$libraryId/$itemId", params: { libraryId: libraryId!, itemId: itemId! } })
      }
    />
  );
}
