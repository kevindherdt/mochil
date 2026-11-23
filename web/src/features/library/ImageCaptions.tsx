// features/library/ImageCaptions.tsx — bitmap subtitles (PGS/VobSub) drawn over the picture.
//
// A remux's subtitles are images, so they cannot become WebVTT and a <track> cannot carry them. The server decodes the
// chosen track into cue PNGs (internal/video/subtitle_images.go); this shows whichever cue covers the current
// position. Nothing is scaled by hand: the cue frame is the same size as the video, so drawing the <img> with the same
// inset and `object-fit: contain` it puts the caption exactly where the studio placed it, letterbox included.
//
// Until the extraction finishes the server answers "preparing" and this polls; there is nothing to show before that,
// and the menu item is already selectable, so the caption appears mid-film the moment the track is ready.
import { useQuery } from "@tanstack/react-query";
import { cueAt, fetchSubtitleManifest, subtitleCueUrl } from "./api/subtitleImages";

export interface ImageCaptionsProps {
  libraryId: string;
  itemId: string;
  streamIndex: number;
  /** Seconds of playback. */
  position: number;
}

export function ImageCaptions({ libraryId, itemId, streamIndex, position }: ImageCaptionsProps) {
  const query = useQuery({
    queryKey: ["subtitle-images", libraryId, itemId, streamIndex],
    queryFn: ({ signal }) => fetchSubtitleManifest(libraryId, itemId, streamIndex, signal),
    // Keep asking while the server is still extracting; then never again for this track.
    refetchInterval: (reference) => (reference.state.data === "preparing" ? 4_000 : false),
    staleTime: 10 * 60_000,
    retry: 1,
  });

  const manifest = query.data;
  if (manifest === undefined || manifest === "preparing") return null;
  const cue = cueAt(manifest.cues, position);
  if (cue === null) return null;

  return (
    <img
      // The src changes per cue; the key keeps React from animating a stale image into place.
      key={cue.file}
      src={subtitleCueUrl(libraryId, itemId, streamIndex, cue.file)}
      alt=""
      aria-hidden="true"
      style={{
        position: "absolute",
        inset: 0,
        width: "100%",
        height: "100%",
        objectFit: "contain",
        pointerEvents: "none",
      }}
    />
  );
}
