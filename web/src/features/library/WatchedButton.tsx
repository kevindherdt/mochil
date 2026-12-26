// features/library/WatchedButton.tsx — the explicit "watched" toggle for a film/episode detail page and the quick
// toggle on a show's episode rows. Both write through PATCH /api/video-progress/{library}/{item} with
// `{finished}`: local libraries patch the progress store, Jellyfin libraries call PlayedItems POST/DELETE. The
// server response is the source of truth for the new state, and a failure leaves the old state on screen with the
// error reported through `onError` (same pattern as FavoriteButton).
import { useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { IconButton } from "../../ui";
import { messageFromError } from "../settings/api/accounts";
import { setVideoWatched } from "./api/videoProgress";

export interface MarkWatchedButtonProps {
  libraryId: string;
  itemId: string;
  /** Current state computed with `videoFinished` (`item.progress?.finished` plus the 95% rule). */
  finished: boolean;
  /** The detail screen renders the message inline beneath the actions row. */
  onError: (message: string | null) => void;
}

/** Secondary detail-page action labelled with the next action: "Mark as watched" while unfinished,
 *  "Mark as unwatched" once finished. Mount with `key={item.id}` so navigation resets the confirmed state. */
export function MarkWatchedButton({ libraryId, itemId, finished, onError }: MarkWatchedButtonProps) {
  const queryClient = useQueryClient();
  // The write's answer shows only while the invalidated queries refetch; the server's refetched value wins.
  const [override, setOverride] = useState<boolean | undefined>(undefined);
  const generation = useRef(0);
  const mutation = useMutation({
    mutationFn: async (next: boolean) => (await setVideoWatched(libraryId, itemId, next)).finished === true,
    onMutate: () => {
      generation.current += 1;
      setOverride(undefined);
      onError(null);
    },
    onSuccess: (result) => {
      const current = generation.current;
      onError(null);
      setOverride(result);
      void Promise.all([
        queryClient.invalidateQueries({ queryKey: ["library"] }),
        queryClient.invalidateQueries({ queryKey: ["discover"] }),
      ]).then(() => {
        if (generation.current === current) setOverride(undefined);
      });
    },
    onError: (caught) => {
      setOverride(undefined);
      onError(messageFromError(caught));
    },
  });
  const watched = override ?? finished;
  return (
    <IconButton
      icon={watched ? "watched" : "unwatched"}
      filled={watched}
      label={watched ? "Mark as unwatched" : "Mark as watched"}
      active={watched}
      pressed={watched}
      busy={mutation.isPending}
      onClick={() => {
        if (mutation.isPending) return;
        mutation.mutate(!watched);
      }}
    />
  );
}

export interface EpisodeWatchedButtonProps {
  libraryId: string;
  itemId: string;
  title: string;
  finished: boolean;
  onError?: ((message: string | null) => void) | undefined;
}

/** Compact per-row toggle: checked circle when watched, empty circle when not. Sits beside the row's own
 *  button (MediaList's `action` slot), so clicking it cannot bubble into the row's navigation. */
export function EpisodeWatchedButton({ libraryId, itemId, title, finished, onError }: EpisodeWatchedButtonProps) {
  const queryClient = useQueryClient();
  const [override, setOverride] = useState<boolean | undefined>(undefined);
  const generation = useRef(0);
  const mutation = useMutation({
    mutationFn: async (next: boolean) => (await setVideoWatched(libraryId, itemId, next)).finished === true,
    onMutate: () => {
      generation.current += 1;
      setOverride(undefined);
      onError?.(null);
    },
    onSuccess: (result) => {
      const current = generation.current;
      onError?.(null);
      setOverride(result);
      void Promise.all([
        queryClient.invalidateQueries({ queryKey: ["library", "episodes"] }),
        queryClient.invalidateQueries({ queryKey: ["library", "show-detail"] }),
        queryClient.invalidateQueries({ queryKey: ["library", "media"] }),
        queryClient.invalidateQueries({ queryKey: ["library", "count"] }),
        queryClient.invalidateQueries({ queryKey: ["discover"] }),
      ]).then(() => {
        if (generation.current === current) setOverride(undefined);
      });
    },
    onError: (caught) => {
      setOverride(undefined);
      onError?.(messageFromError(caught));
    },
  });
  const watched = override ?? finished;
  return (
    <IconButton
      icon={watched ? "watched" : "unwatched"}
      filled={watched}
      label={watched ? `Mark ${title} as unwatched` : `Mark ${title} as watched`}
      active={watched}
      pressed={watched}
      onClick={() => {
        if (mutation.isPending) return;
        mutation.mutate(!watched);
      }}
    />
  );
}
