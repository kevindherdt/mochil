// features/library/api/mediaDetail.ts — single-item lookups for the detail screens. A video item is fetched with
// `/api/videos?library=<lib>&item=<id>`, which answers a one-element page for both local and Jellyfin-srv
// libraries (Jellyfin resolves the item with GET /Users/{uid}/Items/{id} so its MediaSources and audio index are
// present even when the list endpoint omits them). Audio still has no `/api/audio/{id}`, so `findInPages` walks
// the audio page sequence instead; shows use the same paging walk against `/api/video-shows`.
//
// `/api/books/{id}` is a real single-item endpoint (findBook resolves across every library by id), so the book
// detail fetch below doesn't need this at all.
import * as z from "zod/mini";
import { requestEnvelope } from "../../../lib/http";

async function findInPages<T>(
  page: (offset: number, limit: number) => Promise<{ items: T[]; total: number | null }>,
  matches: (item: T) => boolean,
  limit = 500,
): Promise<T | undefined> {
  let offset = 0;
  for (;;) {
    const { items, total } = await page(offset, limit);
    const found = items.find(matches);
    if (found !== undefined) return found;
    offset += items.length;
    if (items.length === 0 || (total !== null && offset >= total)) return undefined;
  }
}

const videoStreamSchema = z.looseObject({ height: z.optional(z.number()) });

/** An audio or subtitle track, as the probe reported it. `text` is the one that decides whether a subtitle can be
 *  offered at all: the server converts text tracks to WebVTT and 404s image-based ones (PGS), so listing those would
 *  be offering a control that always fails. */
export const mediaTrackSchema = z.looseObject({
  index: z.number(),
  codec: z.optional(z.string()),
  language: z.optional(z.string()),
  title: z.optional(z.string()),
  channels: z.optional(z.number()),
  default: z.optional(z.boolean()),
  forced: z.optional(z.boolean()),
  text: z.optional(z.boolean()),
});

export type MediaTrack = z.infer<typeof mediaTrackSchema>;

/** One selectable Jellyfin MediaSource version of an item (AIOStreams bridges return many). */
const videoVersionSchema = z.looseObject({ id: z.string(), label: z.string() });
export type VideoVersion = z.infer<typeof videoVersionSchema>;

const videoDetailSchema = z.looseObject({
  id: z.string(),
  title: z.string(),
  favorite: z.optional(z.boolean()),
  year: z.optional(z.number()),
  overview: z.optional(z.string()),
  show: z.optional(z.string()),
  season: z.optional(z.number()),
  episode: z.optional(z.number()),
  episode_title: z.optional(z.string()),
  artwork_url: z.optional(z.string()),
  backdrop_url: z.optional(z.string()),
  stream_url: z.optional(z.string()),
  hls_url: z.optional(z.string()),
  versions: z.optional(z.array(videoVersionSchema)),
  // Server-resolved starting tracks for this account and item version; a missing subtitle index is Off.
  audio_track_index: z.optional(z.number()),
  subtitle_track_index: z.optional(z.number()),
  preference_key: z.optional(z.string()),
  video_streams: z._default(z.array(videoStreamSchema), []),
  audio_streams: z._default(z.array(mediaTrackSchema), []),
  subtitle_streams: z._default(z.array(mediaTrackSchema), []),
  metadata_override: z.optional(
    z.looseObject({ title: z.optional(z.string()), overview: z.optional(z.string()), artwork_url: z.optional(z.string()), year: z.optional(z.number()) }),
  ),
  progress: z.optional(z.looseObject({ position_seconds: z.number(), duration_seconds: z.number(), finished: z.optional(z.boolean()) })),
  // Playback needs these two: `duration_seconds` for the fallback when there is no stored progress yet, and
  // `revision` so a saved position is pinned to this exact version of the file.
  duration_seconds: z.optional(z.number()),
  revision: z._default(z.string(), ""),
});

export type VideoDetail = z.infer<typeof videoDetailSchema>;

const showDetailSchema = z.looseObject({
  name: z.string(),
  source_name: z.optional(z.string()),
  item_id: z.string(),
  count: z.optional(z.number()),
  favorite: z.optional(z.boolean()),
  year: z.optional(z.number()),
  overview: z.optional(z.string()),
  artwork_url: z.optional(z.string()),
  backdrop_url: z.optional(z.string()),
  seasons: z._default(z.array(z.looseObject({ number: z.number(), count: z.number() })), []),
  metadata_override: z.optional(
    z.looseObject({ title: z.optional(z.string()), overview: z.optional(z.string()), artwork_url: z.optional(z.string()), year: z.optional(z.number()) }),
  ),
});

export type ShowDetail = z.infer<typeof showDetailSchema>;

const audioDetailSchema = z.looseObject({
  id: z.string(),
  title: z.string(),
  artist: z.optional(z.string()),
  album_artist: z.optional(z.string()),
  album: z.optional(z.string()),
  container: z.optional(z.string()),
  track: z.optional(z.number()),
  artwork_url: z.optional(z.string()),
  backdrop_url: z.optional(z.string()),
  stream_url: z.optional(z.string()),
  /** Direct download link the server already builds (`?download=1`); the detail header offers it as an icon. */
  download_url: z.optional(z.string()),
  duration_seconds: z.optional(z.number()),
  progress: z.optional(
    z.looseObject({
      position_seconds: z.optional(z.number()),
      duration_seconds: z.optional(z.number()),
      finished: z.optional(z.boolean()),
    }),
  ),
  description: z.optional(z.string()),
  // Real chapters, when the file carries them (an m4b with chapter markers): `audio.Item.Chapters`, probed by the
  // scanner and sent on the view. Most mp3 audiobooks have none, which is why this is optional rather than assumed.
  chapters: z.optional(
    z.array(
      z.looseObject({
        title: z.string(),
        start_seconds: z.number(),
        end_seconds: z.number(),
      }),
    ),
  ),
});

export type AudioDetail = z.infer<typeof audioDetailSchema>;
export type AudioChapter = { title: string; start: number; end: number };

export async function fetchVideoDetail(
  libraryId: string,
  id: string,
  sourceId?: string,
): Promise<VideoDetail | undefined> {
  const params = new URLSearchParams({ library: libraryId, item: id });
  if (sourceId !== undefined && sourceId !== "") params.set("source", sourceId);
  const envelope = await requestEnvelope<unknown>(`/api/videos?${params}`);
  const items = z.array(videoDetailSchema).parse(envelope.data);
  return items[0];
}

export async function fetchShowDetail(libraryId: string, itemId: string): Promise<ShowDetail | undefined> {
  const params = new URLSearchParams({ library: libraryId, limit: "500" });
  return findInPages(
    async (offset) => {
      params.set("offset", String(offset));
      const envelope = await requestEnvelope<unknown>(`/api/video-shows?${params}`);
      return { items: z.array(showDetailSchema).parse(envelope.data), total: envelope.total };
    },
    (show) => show.item_id === itemId,
  );
}

/** Episodes of one season (or every season, if `season` is omitted) — a direct, un-paged filter on `/api/videos`,
    unlike the id lookups above: a show rarely has more than a season's worth of rows, and the plan calls for
    exactly the season the reader picked, not the whole library scanned to find it. */
export async function fetchEpisodes(libraryId: string, showSourceName: string, season?: number): Promise<VideoDetail[]> {
  const params = new URLSearchParams({ library: libraryId, show: showSourceName, limit: "500" });
  if (season !== undefined) params.set("season", String(season));
  const envelope = await requestEnvelope<unknown>(`/api/videos?${params}`);
  return z.array(videoDetailSchema).parse(envelope.data);
}

export async function fetchAudioDetail(libraryId: string, id: string): Promise<AudioDetail | undefined> {
  return findInPages(
    async (offset, limit) => {
      const params = new URLSearchParams({ library: libraryId, limit: String(limit), offset: String(offset) });
      const envelope = await requestEnvelope<unknown>(`/api/audio?${params}`);
      return { items: z.array(audioDetailSchema).parse(envelope.data), total: envelope.total };
    },
    (item) => item.id === id,
  );
}
