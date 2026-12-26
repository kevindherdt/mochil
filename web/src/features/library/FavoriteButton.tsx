// features/library/FavoriteButton.tsx — the star beside a Jellyfin movie or
// show title. Filled/accent when Jellyfin says the item is a favorite, outline
// when not. The write goes through POST/DELETE /api/video-favorite; on success
// every library query is invalidated so the hub's Favorites counts and grids
// re-read Jellyfin when next opened.
import { useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { IconButton } from "../../ui";
import { messageFromError } from "../settings/api/accounts";
import { setVideoFavorite } from "./api/videoFavorite";

export interface FavoriteButtonProps {
  libraryId: string;
  itemId: string;
  favorite: boolean;
  /** The screen renders the message inline beneath its title row. */
  onError: (message: string | null) => void;
}

export function FavoriteButton({ libraryId, itemId, favorite, onError }: FavoriteButtonProps) {
  const queryClient = useQueryClient();
  // The write's answer shows only until the library queries it invalidated have refetched: after that the
  // server's own value (the prop) is the truth, even when it disagrees with the mutation's last answer.
  const [override, setOverride] = useState<boolean | undefined>(undefined);
  const generation = useRef(0);
  const mutation = useMutation({
    mutationFn: (next: boolean) => setVideoFavorite(libraryId, itemId, next),
    onMutate: () => {
      generation.current += 1;
      setOverride(undefined);
      onError(null);
    },
    onSuccess: (result) => {
      const current = generation.current;
      onError(null);
      setOverride(result);
      void queryClient.invalidateQueries({ queryKey: ["library"] }).then(() => {
        if (generation.current === current) setOverride(undefined);
      });
    },
    onError: (caught) => {
      setOverride(undefined);
      onError(messageFromError(caught));
    },
  });
  const active = override ?? favorite;
  return (
    <IconButton
      icon="favourite"
      filled={active}
      label={active ? "Remove from favorites" : "Add to favorites"}
      active={active}
      pressed={active}
      busy={mutation.isPending}
      onClick={() => {
        if (mutation.isPending) return;
        mutation.mutate(!active);
      }}
    />
  );
}
