// features/library/screens/VideoDetailScreen.tsx — a film or episode's detail page. `stream_url` only exists when the
// file is `DirectPlay` (`internal/web/video_catalogue_http.go`'s `streamVideo` 404s on anything that needs the
// transcoder); everything else answers `hls_url` instead. The player is a separate full-screen route at `/play/…`.
//
// 24 Dec 2026 redesign: the shared DetailHeader carries the backdrop, poster, title, facts, description and the
// one row of icon actions (one large round primary play/resume with a progress ring, restart only when there is
// something to resume, the Jellyfin star, watched, and a More menu holding the TMDB match). Version / Audio /
// Subtitles sit together on one wrapping line as Label Value menus.
import { useParams, useRouter, useNavigate } from "@tanstack/react-router";
import { useState, type ReactElement } from "react";
import {
  Async,
  DetailBody,
  DetailHeader,
  DetailHeaderSkeleton,
  IconButton,
  Menu,
  Page,
  Text,
  type AsyncQueryLike,
} from "../../../ui";
import { VideoMatchSheet } from "../VideoMatchSheet";
import { FavoriteButton } from "../FavoriteButton";
import { MarkWatchedButton } from "../WatchedButton";
import { clearItemOverride, saveItemOverride } from "../api/videoMatch";
import { resolutionLabel, videoFinished } from "../api/media";
import { isJellyfinServerLibrary } from "../kinds";
import { useVideoDetail } from "../useMediaDetail";
import { audioMenuItems, subtitleMenuItems, trackLabel } from "../trackLabels";
import { prefetchSubtitle } from "../api/subtitles";
import { saveTrackPreference, trackPreferenceValue, videoPreferenceKey } from "../api/videoPreferences";
import { type VideoDetail } from "../api/mediaDetail";
import { progressFraction, resumeAt, resumeLabel, timeLeftLabel } from "../videoResume";
import {
  registerVideoPreferenceWrite,
  useOptionalQueryClient,
  useVideoAnswerFresh,
} from "../../../lib/videoPreferenceRefresh";

export function VideoDetailScreen() {
  const { libraryId, itemId } = useParams({ strict: false }) as {
    libraryId?: string;
    itemId?: string;
  };
  const router = useRouter();
  const navigate = useNavigate();
  const [selectedSourceId, setSelectedSourceId] = useState<string | undefined>(undefined);
  const queryClient = useOptionalQueryClient();
  const query = useVideoDetail(libraryId, itemId, selectedSourceId);
  // A kept answer that was invalidated by a language pick must not paint old tracks while it refetches. This item
  // is remembered once a fresh answer has been shown so a pick made on this page never blanks it out.
  const [activeReadyKey, setActiveReadyKey] = useState<string | undefined>(undefined);
  const answerKey = `${libraryId ?? ""}\u0000${itemId ?? ""}\u0000${selectedSourceId ?? ""}`;
  const answerFresh = useVideoAnswerFresh(query.data);
  if (query.data !== undefined && answerFresh && activeReadyKey !== answerKey) {
    setActiveReadyKey(answerKey);
  }
  const waitingForFresh = query.data !== undefined && activeReadyKey !== answerKey && !query.isError;
  const gatedQuery: AsyncQueryLike<VideoDetail> = waitingForFresh
    ? { data: undefined, isLoading: true, isError: false, error: undefined, refetch: () => void query.refetch() }
    : {
        data: query.data,
        isLoading: query.isLoading,
        isError: query.isError,
        error: query.error,
        refetch: () => void query.refetch(),
      };
  const [matching, setMatching] = useState(false);
  const [favoriteError, setFavoriteError] = useState<string | null>(null);
  const [watchedError, setWatchedError] = useState<string | null>(null);
  // Pre-play track choices. Local until Play / Start from the beginning carries them to the player as `?audio=`
  // and `?subtitle=`; tagged with the item id so navigating from one detail page to another never inherits a pick.
  // A subtitle pick of `null` is the explicit Off choice, which must win over a subtitle default.
  const [audioChoice, setAudioChoice] = useState<{ itemId: string; index: number } | undefined>(undefined);
  const [subtitleChoice, setSubtitleChoice] = useState<{ itemId: string; index: number | null } | undefined>(
    undefined,
  );

  return (
    <Page wide flush>
      <Async
        query={gatedQuery}
        skeleton={
          <>
            <DetailHeaderSkeleton options />
            <DetailBody>{null}</DetailBody>
          </>
        }
      >
        {(item) => {
          const title = item.metadata_override?.title ?? item.title;
          const overview = item.metadata_override?.overview ?? item.overview;
          const year = item.metadata_override?.year ?? item.year;
          const fraction = progressFraction(item);
          const finished = videoFinished(item.progress?.finished, fraction);
          const resumable = resumeAt(item) > 0;
          const hasSource = item.stream_url !== undefined || item.hls_url !== undefined;
          // Jellyfin items with several MediaSources offer a version picker; the first is selected by default.
          // A single-source item has no `versions` list and keeps the old default (no source parameter).
          const versions = item.versions ?? [];
          const versionSource =
            versions.length > 1
              ? (versions.find((version) => version.id === selectedSourceId)?.id ?? versions[0]?.id)
              : undefined;
          const selectedVersion =
            versionSource === undefined ? undefined : versions.find((version) => version.id === versionSource);
          // Pre-play track selectors: the server has already applied the saved rules (show pick, account default,
          // server default and the file's own fallback), so its chosen indexes are what an untouched page shows.
          const audioTracks = item.audio_streams;
          const subtitleTracks = item.subtitle_streams;
          // A direct-playable file can still pick another audio track when the server has a converted
          // stream for it (`hls_url`): the player uses HLS for any audio other than the file's own
          // default and keeps direct play for the default. Without `hls_url` there is no way to carry
          // another audio, so the selector stays hidden.
          const audioSelectable =
            audioTracks.length > 1 && (item.stream_url === undefined || item.hls_url !== undefined);
          const defaultAudio = audioTracks.find((track) => track.default === true) ?? audioTracks[0];
          const serverAudioIndex =
            item.audio_track_index !== undefined &&
            audioTracks.some((track) => track.index === item.audio_track_index)
              ? item.audio_track_index
              : undefined;
          const serverSubtitleIndex =
            item.subtitle_track_index !== undefined &&
            subtitleTracks.some((track) => track.index === item.subtitle_track_index)
              ? item.subtitle_track_index
              : undefined;
          const chosenAudioIndex =
            audioChoice !== undefined &&
            audioChoice.itemId === item.id &&
            audioTracks.some((track) => track.index === audioChoice.index)
              ? audioChoice.index
              : (serverAudioIndex ?? defaultAudio?.index);
          const localSubtitle =
            subtitleChoice !== undefined && subtitleChoice.itemId === item.id ? subtitleChoice : undefined;
          const chosenSubtitleIndex =
            localSubtitle !== undefined
              ? localSubtitle.index === null
                ? undefined
                : subtitleTracks.some((track) => track.index === localSubtitle.index)
                  ? (localSubtitle.index ?? undefined)
                  : undefined
              : serverSubtitleIndex;
          const chosenAudioTrack = audioTracks.find((track) => track.index === chosenAudioIndex);
          const chosenAudioLabel =
            chosenAudioTrack === undefined ? "" : trackLabel(chosenAudioTrack, `Track ${chosenAudioTrack.index}`);
          const chosenSubtitleItem = subtitleMenuItems(subtitleTracks).find(
            (entry) => entry.id === (chosenSubtitleIndex === undefined ? "off" : String(chosenSubtitleIndex)),
          );
          const preferenceSubject = videoPreferenceKey(item);
          const rememberPick = (kind: "audio" | "subtitle", value: string | undefined) => {
            if (libraryId === undefined || value === undefined || value === "") return;
            registerVideoPreferenceWrite(
              queryClient,
              saveTrackPreference(libraryId, preferenceSubject, kind, value),
            ).catch(() => {
              // Remembering a pick is a convenience; a failed save must not disturb the page or playback.
            });
          };
          // `?audio=`/`?subtitle=` are omitted for the defaults so an untouched detail page keeps the old URL.
          // An explicit Off pick is sent as `subtitle=off` so it can win over a stored default.
          const trackSearch: { audio?: string; subtitle?: string } = {};
          if (
            audioChoice !== undefined &&
            audioChoice.itemId === item.id &&
            chosenAudioIndex !== undefined &&
            chosenAudioIndex !== serverAudioIndex
          ) {
            trackSearch.audio = String(chosenAudioIndex);
          }
          if (localSubtitle !== undefined) {
            if (localSubtitle.index === null) {
              trackSearch.subtitle = "off";
            } else if (chosenSubtitleIndex !== undefined && chosenSubtitleIndex !== serverSubtitleIndex) {
              trackSearch.subtitle = String(chosenSubtitleIndex);
            }
          }
          const play = () => {
            const params = { libraryId: libraryId!, itemId: item.id };
            const search: { source?: string; audio?: string; subtitle?: string } = { ...trackSearch };
            if (versionSource !== undefined) search.source = versionSource;
            void navigate({ to: "/play/$libraryId/$itemId", params, search });
          };
          const restart = () => {
            const search: { restart: string; source?: string; audio?: string; subtitle?: string } = {
              restart: "1",
              ...trackSearch,
            };
            if (versionSource !== undefined) search.source = versionSource;
            void navigate({
              to: "/play/$libraryId/$itemId",
              params: { libraryId: libraryId!, itemId: item.id },
              search,
            });
          };

          const episodeCode =
            item.episode === undefined
              ? undefined
              : item.season === undefined
                ? `E${item.episode}`
                : `S${item.season} · E${item.episode}`;
          const timeLeft = timeLeftLabel(item);
          const facts = [
            item.show !== undefined && item.show !== "" ? <span key="show">{item.show}</span> : null,
            episodeCode !== undefined ? <span key="episode">{episodeCode}</span> : null,
            year !== undefined ? <span key="year">{year}</span> : null,
            resolutionLabel(item) !== undefined ? <span key="resolution">{resolutionLabel(item)}</span> : null,
            timeLeft !== undefined ? <span key="left">{timeLeft}</span> : null,
          ].filter((fact): fact is ReactElement => fact !== null);

          const hasOptions = versions.length > 1 || audioSelectable || subtitleTracks.length > 0;
          const options = hasOptions ? (
            <>
              {versions.length > 1 && (
                <Menu
                  variant="option"
                  prefix="Version"
                  label="Version"
                  icon="version"
                  text={selectedVersion?.label ?? ""}
                  items={versions.map((version) => ({ id: version.id, label: version.label }))}
                  activeIds={versionSource === undefined ? [] : [versionSource]}
                  onSelect={(id) => {
                    setSelectedSourceId(id);
                    setSubtitleChoice(undefined);
                    setAudioChoice(undefined);
                  }}
                  align="start"
                />
              )}
              {audioSelectable && (
                <Menu
                  variant="option"
                  prefix="Audio"
                  label="Audio"
                  icon="audioTrack"
                  text={chosenAudioLabel}
                  items={audioMenuItems(audioTracks)}
                  activeIds={chosenAudioIndex === undefined ? [] : [String(chosenAudioIndex)]}
                  onSelect={(id) => {
                    const index = Number(id);
                    setAudioChoice({ itemId: item.id, index });
                    const track = audioTracks.find((entry) => entry.index === index);
                    rememberPick("audio", track === undefined ? undefined : trackPreferenceValue(track));
                  }}
                  align="start"
                />
              )}
              {subtitleTracks.length > 0 && (
                <Menu
                  variant="option"
                  prefix="Subtitles"
                  label="Subtitles"
                  icon="subtitles"
                  text={chosenSubtitleItem?.label ?? "Off"}
                  items={subtitleMenuItems(subtitleTracks)}
                  activeIds={[chosenSubtitleIndex === undefined ? "off" : String(chosenSubtitleIndex)]}
                  onSelect={(id) => {
                    if (id === "off") {
                      setSubtitleChoice({ itemId: item.id, index: null });
                      rememberPick("subtitle", "off");
                      return;
                    }
                    const index = Number(id);
                    setSubtitleChoice({ itemId: item.id, index });
                    const track = subtitleTracks.find((entry) => entry.index === index);
                    rememberPick("subtitle", track === undefined ? undefined : trackPreferenceValue(track));
                    if (track?.text === true && libraryId !== undefined) {
                      prefetchSubtitle(libraryId, item.id, index, versionSource, resumeAt(item));
                    }
                  }}
                  align="start"
                />
              )}
            </>
          ) : undefined;

          const actions = (
            <>
              {hasSource && (
                <IconButton
                  icon="play"
                  variant="primary"
                  size="primary"
                  large
                  label={resumeLabel(item)}
                  progress={resumable ? fraction : undefined}
                  onClick={play}
                />
              )}
              {hasSource && resumable && (
                <IconButton icon="restart" label="Start from the beginning" onClick={restart} />
              )}
              {/* Server-side Jellyfin libraries show Jellyfin's favourite toggle; local libraries carry the TMDB
                  match in the More menu instead. */}
              {isJellyfinServerLibrary(libraryId) ? (
                <FavoriteButton
                  key={`favorite-${item.id}`}
                  libraryId={libraryId as string}
                  itemId={item.id}
                  favorite={item.favorite ?? false}
                  onError={setFavoriteError}
                />
              ) : null}
              <MarkWatchedButton
                key={`watched-${item.id}`}
                libraryId={libraryId as string}
                itemId={item.id}
                finished={finished}
                onError={setWatchedError}
              />
              {!isJellyfinServerLibrary(libraryId) && (
                <Menu
                  icon="more"
                  label="More actions"
                  items={[{ id: "match", label: "Fix the TMDB match" }]}
                  onSelect={() => setMatching(true)}
                />
              )}
            </>
          );

          return (
            <>
              <DetailHeader
                title={title}
                facts={facts}
                description={overview}
                backdropUrl={item.backdrop_url}
                posterUrl={item.artwork_url ?? ""}
                posterAlt={title}
                onBack={() => router.history.back()}
                actions={actions}
                options={options}
              />
              <DetailBody>
                {!hasSource && (
                  <Text size="13" muted>
                    This file has no playable source — the server could not find a stream for it. Use the classic
                    app for now.
                  </Text>
                )}
                {favoriteError !== null && (
                  <Text size="13" tone="error">
                    {favoriteError}
                  </Text>
                )}
                {watchedError !== null && (
                  <Text size="13" tone="error">
                    {watchedError}
                  </Text>
                )}
                {matching && !isJellyfinServerLibrary(libraryId) && (
                  <VideoMatchSheet
                    libraryId={libraryId as string}
                    itemId={item.id}
                    show={undefined}
                    initialQuery={title}
                    onSave={async (override) => {
                      await saveItemOverride(libraryId as string, item.id, override);
                      await query.refetch();
                    }}
                    onClear={async () => {
                      await clearItemOverride(libraryId as string, item.id);
                      await query.refetch();
                    }}
                    onClose={() => setMatching(false)}
                  />
                )}
              </DetailBody>
            </>
          );
        }}
      </Async>
    </Page>
  );
}
