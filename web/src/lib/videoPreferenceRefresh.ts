// lib/videoPreferenceRefresh.ts — one place that knows which cached answers carry resolved video tracks and how
// preference writes order against the next detail/player request.
//
// The server resolves audio and subtitle tracks into video answers (video detail, episode lists, video shelves and
// Continue watching). A language pick, saved My languages, Forget or Forget all makes every one of those kept
// answers out of date at once. Queries are marked stale without refetching active ones, so the video that is
// currently playing is never torn down or seeked; the next page/player start waits for a fresh answer, and a
// request made while a preference write is still in flight waits for that write before it is sent.
import { useContext, useSyncExternalStore } from "react";
import { QueryClientContext, type QueryClient } from "@tanstack/react-query";

const TRACK_QUERY_PREFIXES: readonly (readonly unknown[])[] = [
  ["library", "video-detail"],
  ["library", "episodes"],
  ["library", "media"],
  ["discover", "watching"],
];

export function isResolvedTrackQueryKey(queryKey: readonly unknown[]): boolean {
  return TRACK_QUERY_PREFIXES.some((prefix) =>
    prefix.every((part, index) => queryKey[index] === part),
  );
}

export function useOptionalQueryClient(): QueryClient | undefined {
  return useContext(QueryClientContext);
}

export function invalidateVideoTrackAnswers(queryClient: QueryClient | undefined): void {
  if (queryClient === undefined) return;
  void queryClient.invalidateQueries({
    predicate: (query) => isResolvedTrackQueryKey(query.queryKey),
    refetchType: "none",
  });
}

function invalidateVideoLanguageAnswers(queryClient: QueryClient | undefined): void {
  if (queryClient === undefined) return;
  invalidateVideoTrackAnswers(queryClient);
  void queryClient.invalidateQueries({
    queryKey: ["settings", "account-languages"],
    refetchType: "none",
  });
}

let preferenceEpoch = 0;
const pendingWrites = new Set<Promise<void>>();
const epochListeners = new Set<() => void>();
const answerEpochs = new WeakMap<object, number>();

function bumpPreferenceEpoch(): void {
  preferenceEpoch += 1;
  for (const listener of epochListeners) listener();
}

function subscribePreferenceEpoch(listener: () => void): () => void {
  epochListeners.add(listener);
  return () => {
    epochListeners.delete(listener);
  };
}

/** True when the answer object was fetched after the latest language-preference write. */
export function isVideoAnswerFresh(data: unknown): boolean {
  return (
    typeof data === "object" &&
    data !== null &&
    (answerEpochs.get(data) ?? -1) >= preferenceEpoch
  );
}

/** Subscribes a screen to preference-write invalidations and reports whether its answer is current. */
export function useVideoAnswerFresh(data: unknown): boolean {
  useSyncExternalStore(
    subscribePreferenceEpoch,
    () => preferenceEpoch,
    () => preferenceEpoch,
  );
  return isVideoAnswerFresh(data);
}

/** Marks the track answers stale immediately and keeps later fetches behind this write until it settles. */
export function registerVideoPreferenceWrite<T>(
  queryClient: QueryClient | undefined,
  work: Promise<T>,
): Promise<T> {
  bumpPreferenceEpoch();
  invalidateVideoLanguageAnswers(queryClient);
  const done = work
    .then(
      () => undefined,
      () => undefined,
    )
    .then(() => {
      pendingWrites.delete(done);
      // Any request that raced the write must not leave an old answer looking fresh.
      invalidateVideoLanguageAnswers(queryClient);
    });
  pendingWrites.add(done);
  return work;
}

/** Runs one resolved-track fetch after pending preference writes, retrying if another write starts meanwhile. */
export async function fetchAfterVideoPreferenceWrites<T>(
  fetcher: () => Promise<T>,
): Promise<T> {
  for (;;) {
    if (pendingWrites.size > 0) {
      await Promise.all([...pendingWrites]);
    }
    const epoch = preferenceEpoch;
    const value = await fetcher();
    if (epoch === preferenceEpoch && pendingWrites.size === 0) {
      if (typeof value === "object" && value !== null) {
        answerEpochs.set(value, preferenceEpoch);
      }
      return value;
    }
  }
}
