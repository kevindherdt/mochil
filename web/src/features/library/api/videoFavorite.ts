// features/library/api/videoFavorite.ts — writing a Jellyfin favorite from the
// detail screens. POST adds the item to Jellyfin's favorites, DELETE removes
// it; the server forwards to /Users/{uid}/FavoriteItems/{itemId} and echoes the
// state now held upstream. Local Mochil libraries are rejected by the server.
import * as z from "zod/mini";
import { request } from "../../../lib/http";

const favoriteResponseSchema = z.object({ favorite: z.boolean() });

export async function setVideoFavorite(
  libraryId: string,
  itemId: string,
  favorite: boolean,
): Promise<boolean> {
  const raw = await request<unknown>("/api/video-favorite", {
    method: favorite ? "POST" : "DELETE",
    body: { library: libraryId, item: itemId },
  });
  return favoriteResponseSchema.parse(raw).favorite;
}
