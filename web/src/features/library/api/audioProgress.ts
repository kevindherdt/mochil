// features/library/api/audioProgress.ts — reading/writing an audio item's saved playback position.
//
// The `/api/audio` item payload already carries `progress` for spoken media, so resuming does not need this module;
// this is the write side, plus the re-read a 409 conflict needs to recover the current revision. Mirrors
// videoProgress.ts: a passive checkpoint carries `expected_revision` when known and obeys the server's monotonic
// guard, while a deliberate backward seek carries `explicit_seek: true`.
import * as z from "zod/mini";
import { request } from "../../../lib/http";

const audioProgressSchema = z.looseObject({
  library_id: z.optional(z.string()),
  item_id: z.optional(z.string()),
  position_seconds: z.number(),
  duration_seconds: z.number(),
  updated_at: z.optional(z.number()),
  revision: z.optional(z.number()),
  finished: z.optional(z.boolean()),
  dismissed: z.optional(z.boolean()),
});

export type AudioProgress = z.infer<typeof audioProgressSchema>;

function progressPath(libraryId: string, itemId: string): string {
  return `/api/audio-progress/${encodeURIComponent(libraryId)}/${encodeURIComponent(itemId)}`;
}

export async function fetchAudioProgress(libraryId: string, itemId: string): Promise<AudioProgress> {
  const raw = await request<unknown>(progressPath(libraryId, itemId));
  return audioProgressSchema.parse(raw);
}

export interface AudioProgressWrite {
  libraryId: string;
  itemId: string;
  positionSeconds: number;
  durationSeconds: number;
  /** Revision this write replaces; omitted until a response has told us one. */
  expectedRevision?: number | undefined;
  /** True only for a deliberate backward seek the server should accept against its monotonic guard. */
  explicitSeek?: boolean | undefined;
}

export async function saveAudioProgress(write: AudioProgressWrite): Promise<AudioProgress> {
  const raw = await request<unknown>(progressPath(write.libraryId, write.itemId), {
    method: "PUT",
    body: {
      position_seconds: write.positionSeconds,
      duration_seconds: write.durationSeconds,
      ...(write.expectedRevision === undefined ? {} : { expected_revision: write.expectedRevision }),
      ...(write.explicitSeek === true ? { explicit_seek: true } : {}),
    },
  });
  return audioProgressSchema.parse(raw);
}
