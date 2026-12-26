// features/library/api/media.ts — the non-book shelves. This server does **not** serve movies, TV or music from
// /api/books: `/api/books` is the *catalogue* (epub/cbz/pdf and audiobook files that were indexed as books), while
// video and audio live in their own stores behind their own endpoints. The first version of the video/music slice
// assumed books served everything, so those shelves rendered "No titles in this shelf yet." for a library holding
// 1388 tracks — the counts in /api/libraries are the proof, and they disagree with an empty /api/books.
//
//   video kind tv|anime → /api/video-shows   (one card per show: name, year, episode count, progress counts)
//   video kind movies    → /api/videos        (one card per film: title, year, poster, position/duration)
//   audio kinds          → /api/audio         (one card per track: title, artist, album, container, artwork)
//
// Everything is normalised to `ShelfItem` so the screens stay unaware of which endpoint answered.
import * as z from "zod/mini";
import { requestEnvelope } from "../../../lib/http";

export interface ShelfItem {
  id: string;
  title: string;
  /** Year, artist or episode count — whatever this shelf uses as the second line. */
  subtitle: string;
  coverUrl: string;
  /** 0..1, only when the shelf has real progress for the item. */
  progress?: number | undefined;
  finished?: boolean | undefined;
  /** Audio only: the saved playback position in seconds (so a tap can resume where listening stopped). */
  positionSeconds?: number | undefined;
  /** Resolution ("1080p") or container ("FLAC") printed on the artwork. */
  formatLabel?: string | undefined;
  /** Audio only: present so a tap can hand this straight to the global player (features/player/PlayerContext)
      without a second fetch. Undefined for video/show items, which still navigate to a detail screen. */
  streamUrl?: string | undefined;
}

export interface ShelfPage {
  items: ShelfItem[];
  total: number | null;
  /** The server's cursor for the next window, on endpoints that provide one (/api/audio). */
  nextCursor?: string | null | undefined;
}

/** Video streams and metadata overrides are deep; only the fields a card prints are parsed, and the rest is
    tolerated so a richer server response can't break a shelf (`looseObject` on the containers). */
const videoItemSchema = z.looseObject({
  id: z.string(),
  title: z.string(),
  year: z.optional(z.number()),
  container: z.optional(z.string()),
  duration_seconds: z.optional(z.number()),
  video_streams: z._default(z.array(z.looseObject({ height: z.optional(z.number()) })), []),
  artwork_url: z.optional(z.string()),
  metadata_override: z.optional(
    z.looseObject({ title: z.optional(z.string()), artwork_url: z.optional(z.string()), year: z.optional(z.number()) }),
  ),
  progress: z.optional(z.looseObject({ position_seconds: z.number(), duration_seconds: z.number(), finished: z.optional(z.boolean()) })),
  // The three fields playback needs. `stream_url` is present only for DirectPlay files and `hls_url` for anything the
  // server transcodes — exactly one of them shows up, which is why the player takes both as optional.
  stream_url: z.optional(z.string()),
  hls_url: z.optional(z.string()),
  // Changes whenever the file is replaced; sent with progress so an old position cannot attach to a new file.
  revision: z._default(z.string(), ""),
  overview: z.optional(z.string()),
});

const showSchema = z.looseObject({
  name: z.string(),
  source_name: z.optional(z.string()),
  item_id: z.string(),
  count: z.number(),
  artwork_url: z.optional(z.string()),
  year: z.optional(z.number()),
  seasons: z._default(z.array(z.looseObject({ number: z.number(), count: z.number() })), []),
  metadata_override: z.optional(
    z.looseObject({ title: z.optional(z.string()), artwork_url: z.optional(z.string()), year: z.optional(z.number()) }),
  ),
});

export const audioItemSchema = z.looseObject({
  id: z.string(),
  title: z.string(),
  artist: z.optional(z.string()),
  album_artist: z.optional(z.string()),
  album: z.optional(z.string()),
  container: z.optional(z.string()),
  track: z.optional(z.number()),
  artwork_url: z.optional(z.string()),
  duration_seconds: z.optional(z.number()),
  stream_url: z.optional(z.string()),
  // Podcasts only: which feed an episode came from, and when it was published. Presence of `feed_id` is what
  // tells a podcast episode apart from an audiobook track on the same endpoint.
  feed_id: z.optional(z.string()),
  modified: z.optional(z.string()),
  // The account's own progress for this item, when it has any. This is what makes "unplayed" more than a guess:
  // the server filters on the same field (`matchesPlayedFilter`, internal/web/audio_http.go).
  progress: z.optional(
    z.looseObject({
      position_seconds: z.optional(z.number()),
      duration_seconds: z.optional(z.number()),
      finished: z.optional(z.boolean()),
    }),
  ),
});

/** Matches internal/video/progress.go: a video is finished once position/duration reaches 95%, or when the server
    already flagged the progress record (a status patch can set it independently of the fraction). */
export const VIDEO_FINISHED_FRACTION = 0.95;

export function videoFinished(finished: boolean | undefined, fraction: number): boolean {
  return finished === true || fraction >= VIDEO_FINISHED_FRACTION;
}

/** Shared by the flat shelf below and api/audioGroups.ts's group-tracks fetch — both endpoints answer the same
    audioView shape, and a track found via "Albums" must look identical to the same track found via "All tracks". */
export function toShelfAudioItem(item: z.infer<typeof audioItemSchema>): ShelfItem {
  const position = item.progress?.position_seconds ?? 0;
  const duration = item.progress?.duration_seconds ?? item.duration_seconds ?? 0;
  const fraction = duration > 0 ? position / duration : 0;
  const finished = item.progress?.finished === true || fraction >= 0.98;
  return {
    id: item.id,
    title: item.title,
    // Artist for music, album for audiobooks (where the "artist" is usually the narrator), whichever exists.
    subtitle: item.artist ?? item.album ?? item.album_artist ?? "",
    coverUrl: item.artwork_url ?? "",
    // No container label ("FLAC", "MP3"): on a music shelf it was the same word on every card (Kevin, 7 Dec 2026: "the
    // flac badge is not necessary"). The track's own page still names the format.
    streamUrl: item.stream_url,
    // Same two thresholds the catalogue uses: a few seconds in is not progress, and 98% is finished. Kept
    // consistent so a half-heard podcast episode draws the same bar a half-read book does.
    progress: fraction > 0.001 && fraction < 0.98 ? fraction : undefined,
    finished,
    // Resume position travels with the shelf item; a finished item starts over instead of resuming in its tail.
    positionSeconds: position > 0 && !finished ? position : undefined,
  };
}

/** "1080p" from the first video stream — real probe data, which is why the video card can show a quality label
    instead of the tag pill the mock-up rules out. Exported: the video detail screen prints the same label. */
export function resolutionLabel(item: { video_streams: { height?: number | undefined }[] }): string | undefined {
  const height = item.video_streams.find((stream) => typeof stream.height === "number")?.height;
  if (height === undefined) return undefined;
  // The usual ladder, rounded down: a 800-line encode is "720p" in every interface a person has ever used.
  if (height >= 2000) return "4K";
  if (height >= 1000) return "1080p";
  if (height >= 700) return "720p";
  if (height >= 400) return "480p";
  return `${height}p`;
}

function posterUrl(item: { artwork_url?: string | undefined }): string {
  // Always the server's own URL. When a matched provider poster exists the server already points artwork_url at
  // /api/video-metadata-artwork/… , which serves that poster through our origin. metadata_override.artwork_url is
  // the raw remote provider URL (image.tmdb.org), and the SPA ships `img-src 'self' data: blob:` — so preferring it
  // meant the browser refused the request and every matched poster rendered blank.
  return item.artwork_url ?? "";
}

export async function fetchVideoItems(
  libraryId: string,
  options: { q?: string | undefined; offset?: number | undefined; limit?: number | undefined; played?: "unplayed" | undefined } = {},
): Promise<ShelfPage> {
  const { q, offset = 0, limit = 120, played } = options;
  const params = new URLSearchParams({ library: libraryId, limit: String(limit), offset: String(offset) });
  if (q !== undefined && q !== "") params.set("q", q);
  if (played !== undefined) params.set("played", played);
  const envelope = await requestEnvelope<unknown>(`/api/videos?${params}`);
  const items = z.array(videoItemSchema).parse(envelope.data).map((item): ShelfItem => {
    const duration = item.progress?.duration_seconds ?? item.duration_seconds ?? 0;
    const fraction = duration > 0 ? (item.progress?.position_seconds ?? 0) / duration : 0;
    return {
      id: item.id,
      // A matched provider title wins over the filename the scanner parsed.
      title: item.metadata_override?.title ?? item.title,
      subtitle: (item.metadata_override?.year ?? item.year)?.toString() ?? "",
      coverUrl: posterUrl(item),
      // 0.1% watched is not progress; the legacy player writes a position the moment playback starts.
      progress: fraction > 0.001 && fraction < 1 ? fraction : undefined,
      finished: videoFinished(item.progress?.finished, fraction),
      formatLabel: resolutionLabel(item),
    };
  });
  return { items, total: envelope.total };
}

export async function fetchShows(
  libraryId: string,
  options: { q?: string | undefined; offset?: number | undefined; limit?: number | undefined; played?: "unplayed" | undefined } = {},
): Promise<ShelfPage> {
  const { q, offset = 0, limit = 120, played } = options;
  const params = new URLSearchParams({ library: libraryId, limit: String(limit), offset: String(offset) });
  if (q !== undefined && q !== "") params.set("q", q);
  if (played !== undefined) params.set("played", played);
  const envelope = await requestEnvelope<unknown>(`/api/video-shows?${params}`);
  const items = z.array(showSchema).parse(envelope.data).map((show): ShelfItem => {
    const seasons = show.seasons.length;
    const episodes = show.count === 1 ? "1 episode" : `${show.count} episodes`;
    return {
      id: show.item_id,
      title: show.metadata_override?.title ?? show.name,
      // Season count only when it's plural: "1 season" on every anime is noise.
      subtitle: [show.year !== undefined ? String(show.year) : "", seasons > 1 ? `${seasons} seasons` : ""]
        .filter((part) => part !== "")
        .join(" · ") || episodes,
      coverUrl: posterUrl(show),
      formatLabel: undefined,
    };
  });
  return { items, total: envelope.total };
}

/** `sort` and `played` are the server's own parameters (internal/web/audio_http.go — sortAudioItems and
 *  matchesPlayedFilter), not something this client filters: a podcast shelf is 1836 episodes, so hiding played
 *  ones has to happen before paging, or the first page is still full of them. */
export interface AudioShelfOptions {
  q?: string | undefined;
  cursor?: string | null | undefined;
  limit?: number | undefined;
  sort?: "title" | "recent" | "oldest" | undefined;
  played?: "played" | "unplayed" | "continue" | undefined;
  /** One podcast show's episodes (apiAudio's `feed` parameter). */
  feed?: string | undefined;
}

export async function fetchAudioItems(libraryId: string, options: AudioShelfOptions = {}): Promise<ShelfPage> {
  const { q, cursor, limit = 120, sort, played, feed } = options;
  const params = new URLSearchParams({ library: libraryId, limit: String(limit) });
  if (q !== undefined && q !== "") params.set("q", q);
  if (cursor !== undefined && cursor !== null && cursor !== "") params.set("cursor", cursor);
  if (sort !== undefined) params.set("sort", sort);
  if (played !== undefined) params.set("played", played);
  if (feed !== undefined) params.set("feed", feed);
  const envelope = await requestEnvelope<unknown>(`/api/audio?${params}`);
  const items = z.array(audioItemSchema).parse(envelope.data).map(toShelfAudioItem);
  return { items, total: envelope.total, nextCursor: envelope.nextCursor };
}
