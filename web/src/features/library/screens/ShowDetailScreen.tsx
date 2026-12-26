// features/library/screens/ShowDetailScreen.tsx — a TV/anime show's detail page. Each season's episodes come
// straight from `/api/videos?library=&show=&season=`; the same query feeds the header's primary play/resume
// action and the episode list, so the button and the rows cannot disagree about where to start.
//
// 24 Dec 2026 redesign: the shared DetailHeader carries the backdrop, poster, display title, facts, description
// and one row of icon actions (round primary play/resume with its progress ring, restart only when resumable,
// the Jellyfin star or More menu with the TMDB match). Seasons are text tabs, or a menu when there are many;
// episodes are wide-thumbnail rows with number, title, short description, time left or Watched and the watched
// toggle.
import { useState, type ReactElement, type ReactNode } from "react";
import { useNavigate, useParams, useRouter } from "@tanstack/react-router";
import {
  Async,
  DetailBody,
  DetailHeader,
  DetailHeaderSkeleton,
  EpisodeList,
  FilterChips,
  FilterChipsSkeleton,
  IconButton,
  Menu,
  Page,
  Stack,
  Text,
} from "../../../ui";
import { formatTimeLeft } from "../../../ui/formatTime";
import { VideoMatchSheet } from "../VideoMatchSheet";
import { FavoriteButton } from "../FavoriteButton";
import { EpisodeWatchedButton } from "../WatchedButton";
import { clearShowOverride, saveShowOverride } from "../api/videoMatch";
import { videoFinished } from "../api/media";
import { isJellyfinServerLibrary } from "../kinds";
import { episodeDisplayTitle } from "../titles";
import { useEpisodes, useShowDetail } from "../useMediaDetail";
import { progressFraction, resumeAt, resumeLabel, timeLeftLabel } from "../videoResume";

const SEASON_TAB_LIMIT = 6;

export function ShowDetailScreen() {
  const { libraryId, itemId } = useParams({ strict: false }) as {
    libraryId?: string;
    itemId?: string;
  };
  const router = useRouter();
  const navigate = useNavigate();
  const showQuery = useShowDetail(libraryId, itemId);
  const [season, setSeason] = useState<number | undefined>(undefined);
  const [matching, setMatching] = useState(false);
  const [favoriteError, setFavoriteError] = useState<string | null>(null);

  const show = showQuery.data;
  const seasons = (show?.seasons ?? []).length > 1 ? (show?.seasons ?? []) : [];
  const effectiveSeason = season ?? (show?.seasons[0]?.number);
  const showSourceName = show?.source_name ?? show?.name;
  const episodesQuery = useEpisodes(libraryId, showSourceName, effectiveSeason);

  return (
    <Page wide flush>
      <Async
        query={showQuery}
        skeleton={
          <>
            <DetailHeaderSkeleton />
            <DetailBody>
              <FilterChipsSkeleton />
              <EpisodeList loading episodes={[]} />
            </DetailBody>
          </>
        }
      >
        {(show) => {
          const title = show.metadata_override?.title ?? show.name;
          const overview = show.metadata_override?.overview ?? show.overview;
          const allEpisodes = episodesQuery.data ?? [];
          const resumable = allEpisodes
            .map((episode) => ({ episode, at: resumeAt(episode), fraction: progressFraction(episode) }))
            .find(
              ({ episode, at, fraction }) =>
                at > 0 && !videoFinished(episode.progress?.finished, fraction),
            );
          const targetEpisode = resumable?.episode ?? allEpisodes[0];
          const resumeLeft = resumable === undefined ? undefined : timeLeftLabel(resumable.episode);
          const episodeCount =
            show.count ?? show.seasons.reduce((total, entry) => total + entry.count, 0);
          const facts: ReactNode[] = [
            show.year !== undefined ? <span key="year">{show.year}</span> : null,
            episodeCount > 0 ? (
              <span key="count">{episodeCount === 1 ? "1 episode" : `${episodeCount} episodes`}</span>
            ) : null,
            resumable !== undefined && resumable.episode.episode !== undefined ? (
              <span key="episode">Episode {resumable.episode.episode}</span>
            ) : null,
            resumeLeft !== undefined ? <span key="left">{resumeLeft}</span> : null,
          ].filter((fact): fact is ReactElement => fact !== null);

          const openPlay = (restart: boolean) => {
            if (targetEpisode === undefined || libraryId === undefined) return;
            const search: { restart?: string } = restart ? { restart: "1" } : {};
            void navigate({
              to: "/play/$libraryId/$itemId",
              params: { libraryId, itemId: targetEpisode.id },
              search,
            });
          };

          const actions = (
            <>
              <IconButton
                icon="play"
                variant="primary"
                size="primary"
                large
                label={resumable !== undefined ? resumeLabel(resumable.episode) : "Play"}
                progress={resumable !== undefined ? resumable.fraction : undefined}
                disabled={targetEpisode === undefined}
                onClick={() => openPlay(false)}
              />
              {resumable !== undefined && (
                <IconButton icon="restart" label="Start from the beginning" onClick={() => openPlay(true)} />
              )}
              {isJellyfinServerLibrary(libraryId) ? (
                <FavoriteButton
                  key={show.item_id}
                  libraryId={libraryId as string}
                  itemId={show.item_id}
                  favorite={show.favorite ?? false}
                  onError={setFavoriteError}
                />
              ) : (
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
                backdropUrl={show.backdrop_url}
                posterUrl={show.artwork_url ?? ""}
                posterAlt={title}
                onBack={() => router.history.back()}
                actions={actions}
              />
              <DetailBody>
                {favoriteError !== null && (
                  <Text size="13" tone="error">
                    {favoriteError}
                  </Text>
                )}
                {matching && !isJellyfinServerLibrary(libraryId) && (
                  <VideoMatchSheet
                    libraryId={libraryId as string}
                    itemId={undefined}
                    show={show.source_name ?? show.name}
                    initialQuery={title}
                    onSave={async (override) => {
                      await saveShowOverride(libraryId as string, show.source_name ?? show.name, override);
                      await showQuery.refetch();
                    }}
                    onClear={async () => {
                      await clearShowOverride(libraryId as string, show.source_name ?? show.name);
                      await showQuery.refetch();
                    }}
                    onClose={() => setMatching(false)}
                  />
                )}
                {seasons.length > 0 &&
                  (seasons.length > SEASON_TAB_LIMIT ? (
                    <Menu
                      variant="option"
                      prefix="Season"
                      label="Season"
                      icon="expanded"
                      text={effectiveSeason === undefined ? "" : String(effectiveSeason)}
                      items={seasons.map((entry) => ({
                        id: String(entry.number),
                        label: `Season ${entry.number}`,
                      }))}
                      activeIds={effectiveSeason === undefined ? [] : [String(effectiveSeason)]}
                      onSelect={(id) => setSeason(Number(id))}
                      align="start"
                    />
                  ) : (
                    <FilterChips
                      label="Seasons"
                      items={seasons.map((entry) => ({
                        id: String(entry.number),
                        label: `Season ${entry.number}`,
                      }))}
                      activeId={effectiveSeason === undefined ? undefined : String(effectiveSeason)}
                      onSelect={(id) => setSeason(Number(id))}
                    />
                  ))}
                <Episodes libraryId={libraryId} query={episodesQuery} />
              </DetailBody>
            </>
          );
        }}
      </Async>
    </Page>
  );
}

function Episodes({
  libraryId,
  query,
}: {
  libraryId: string | undefined;
  query: ReturnType<typeof useEpisodes>;
}) {
  const navigate = useNavigate();
  const [watchedError, setWatchedError] = useState<string | null>(null);
  return (
    <Stack gap={8}>
      {watchedError !== null && (
        <Text size="13" tone="error">
          {watchedError}
        </Text>
      )}
      <Async
        query={query}
        skeleton={<EpisodeList loading episodes={[]} />}
        empty={(items) => items.length === 0}
        emptyMessage="No episodes found for this season."
      >
        {(episodes) => (
          <EpisodeList
            episodes={episodes.map((episode) => {
              const title = episodeDisplayTitle(episode);
              const duration = episode.progress?.duration_seconds ?? episode.duration_seconds ?? 0;
              const fraction = progressFraction(episode);
              const finished = videoFinished(episode.progress?.finished, fraction);
              const position = episode.progress?.position_seconds ?? 0;
              const timeLeft = formatTimeLeft(position, duration);
              const timeLabel = finished ? "Watched" : timeLeft;
              return {
                id: episode.id,
                number: episode.episode,
                title,
                description: episode.metadata_override?.overview ?? episode.overview,
                coverUrl: episode.artwork_url ?? "",
                progress: fraction > 0.001 && fraction < 1 ? fraction : undefined,
                finished,
                timeLabel,
                action: (
                  <EpisodeWatchedButton
                    libraryId={libraryId!}
                    itemId={episode.id}
                    title={title}
                    finished={finished}
                    onError={setWatchedError}
                  />
                ),
                onOpen: () =>
                  void navigate({
                    to: "/library/video/$libraryId/$itemId",
                    params: { libraryId: libraryId!, itemId: episode.id },
                  }),
              };
            })}
          />
        )}
      </Async>
    </Stack>
  );
}
