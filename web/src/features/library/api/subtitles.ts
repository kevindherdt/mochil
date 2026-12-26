// features/library/api/subtitles.ts — the one place a text-subtitle URL is built, shared by the <track> element,
// the windowed remote-subtitle loader and the detail screen's early start so every surface names the same version.
import { isJellyfinServerLibrary } from "../kinds";
import { subtitleWindowAt, type SubtitleWindow } from "../subtitleWindows";

export function subtitleTrackUrl(
  libraryId: string,
  itemId: string,
  index: number,
  sourceId?: string,
  retry?: number,
): string {
  const base = `/api/video-subtitles/${encodeURIComponent(libraryId)}/${encodeURIComponent(itemId)}/${index}.vtt`;
  const params = new URLSearchParams();
  if (sourceId !== undefined && sourceId !== "") params.set("source", sourceId);
  if (retry !== undefined && retry > 0) params.set("retry", String(retry));
  const query = params.toString();
  return query === "" ? base : `${base}?${query}`;
}

/** One aligned time window of a remote subtitle. The server shares these windows by cache. */
export function subtitleWindowUrl(
  libraryId: string,
  itemId: string,
  index: number,
  sourceId: string | undefined,
  window: SubtitleWindow,
): string {
  const base = `/api/video-subtitles/${encodeURIComponent(libraryId)}/${encodeURIComponent(itemId)}/${index}.vtt`;
  const params = new URLSearchParams();
  if (sourceId !== undefined && sourceId !== "") params.set("source", sourceId);
  params.set("window_start", String(window.start));
  params.set("window_end", String(window.end));
  return `${base}?${params.toString()}`;
}

/** Start preparing a chosen subtitle before Play.
 *  For a remote file only the window at the start/resume position is prepared — never a whole-file extraction.
 *  The server cancels a dropped window request, so the small window body is drained to let it finish and cache. */
export function prefetchSubtitle(
  libraryId: string,
  itemId: string,
  index: number,
  sourceId?: string,
  positionSeconds = 0,
): void {
  const remote = isJellyfinServerLibrary(libraryId);
  const url = remote
    ? subtitleWindowUrl(libraryId, itemId, index, sourceId, subtitleWindowAt(positionSeconds))
    : subtitleTrackUrl(libraryId, itemId, index, sourceId);
  void fetch(url, { credentials: "same-origin" })
    .then(async (response) => {
      if (remote && response.ok) {
        try {
          await response.arrayBuffer();
        } catch {
          // Starting early is an optimisation; Play will ask again and show any error there.
        }
        return;
      }
      try {
        await response.body?.cancel();
      } catch {
        // Starting early is an optimisation; Play will ask again and show any error there.
      }
    })
    .catch(() => {
      // Starting early is an optimisation; Play will ask again and show any error there.
    });
}
