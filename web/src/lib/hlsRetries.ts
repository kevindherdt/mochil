// lib/hlsRetries.ts — the retry allowance for fatal HLS network errors.
//
// The cap exists so a manifest 404 or an offline client stops after a few attempts instead of reloading forever
// against our own server. The allowance is therefore *consecutive* failures, not a budget for the whole session:
// a film that recovered from three separate blips and then hits a fourth must still be retried, because the player
// has already proven that the server serves it.
//
// What counts as proof is a fragment that actually arrived (`FRAG_LOADED`), never a parsed manifest: a playlist that
// parses and then 404s its segments would reset the count on every attempt and turn the cap back into exactly the
// request loop it was added to stop.

export const HLS_NETWORK_RETRY_LIMIT = 3;
const BASE_DELAY_MS = 500;

export interface HlsRetries {
  /** Records a fatal network error: the delay to wait before reloading, or undefined when the allowance is spent. */
  fail(): number | undefined;
  /** Records that media data reached the player, which clears the allowance. */
  healthy(): void;
}

export function hlsRetries(limit = HLS_NETWORK_RETRY_LIMIT, baseDelayMs = BASE_DELAY_MS): HlsRetries {
  let consecutive = 0;
  return {
    fail() {
      if (consecutive >= limit) return undefined;
      consecutive += 1;
      return baseDelayMs * 2 ** (consecutive - 1);
    },
    healthy() {
      consecutive = 0;
    },
  };
}
