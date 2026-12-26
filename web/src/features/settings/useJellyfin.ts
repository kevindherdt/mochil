// features/settings/useJellyfin.ts — the Jellyfin Settings panel's data: the account's connections, add-rename-
// remove-refresh and the server-side Quick Connect pairing loop. Every successful change also invalidates the
// library list, because connected Jellyfin servers appear through GET /api/libraries.
import { useCallback, useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { AsyncQueryLike } from "../../ui";
import {
  addJellyfinConnection,
  cancelJellyfinQuickConnect,
  fetchJellyfinConnections,
  fetchJellyfinQuickConnectStatus,
  refreshJellyfinConnection,
  removeJellyfinConnection,
  renameJellyfinConnection,
  startJellyfinQuickConnect,
  type JellyfinConnection,
  type JellyfinQuickConnectState,
} from "./api/jellyfin";

/** How often the browser asks Mochil whether the user approved the code; the server's own Jellyfin poll is 5 s. */
export const QUICK_CONNECT_POLL_MS = 1500;

export function useJellyfinConnections(enabled = true): AsyncQueryLike<JellyfinConnection[]> {
  const query = useQuery({
    queryKey: ["settings", "jellyfin"],
    queryFn: fetchJellyfinConnections,
    enabled,
    staleTime: 10_000,
  });
  return {
    data: query.data,
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: () => void query.refetch(),
  };
}

export interface JellyfinMutations {
  add: (input: { serverUrl: string; username: string; password: string }, onDone?: () => void) => void;
  rename: (id: string, name: string, onDone?: () => void) => void;
  remove: (id: string) => void;
  refresh: (id: string) => void;
  isPending: boolean;
  error: unknown;
  reset: () => void;
}

export function useJellyfinMutations(): JellyfinMutations {
  const queryClient = useQueryClient();
  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ["settings", "jellyfin"] });
    void queryClient.invalidateQueries({ queryKey: ["settings", "modules"] });
    void queryClient.invalidateQueries({ queryKey: ["modules"] });
    void queryClient.invalidateQueries({ queryKey: ["library", "libraries"] });
  };
  const add = useMutation({ mutationFn: addJellyfinConnection, onSuccess: invalidate });
  const rename = useMutation({
    mutationFn: (input: { id: string; name: string }) => renameJellyfinConnection(input.id, input.name),
    onSuccess: invalidate,
  });
  const remove = useMutation({ mutationFn: removeJellyfinConnection, onSuccess: invalidate });
  const refresh = useMutation({
    mutationFn: refreshJellyfinConnection,
    onSuccess: invalidate,
    // A rejected token changes the row to "Sign-in needed" on the server; refresh the list even though the call
    // itself failed so the status is not left saying Connected.
    onError: () => void queryClient.invalidateQueries({ queryKey: ["settings", "jellyfin"] }),
  });

  const errors = [add.error, rename.error, remove.error, refresh.error].filter(
    (error) => error !== null && error !== undefined,
  );

  return {
    add: (input, onDone) => add.mutate(input, { onSuccess: () => onDone?.() }),
    rename: (id, name, onDone) => rename.mutate({ id, name }, { onSuccess: () => onDone?.() }),
    remove: (id) => remove.mutate(id),
    refresh: (id) => refresh.mutate(id),
    isPending: add.isPending || rename.isPending || remove.isPending || refresh.isPending,
    error: errors[0] ?? null,
    reset: () => {
      add.reset();
      rename.reset();
      remove.reset();
      refresh.reset();
    },
  };
}

export interface JellyfinQuickConnectSession {
  pendingId: string;
  code: string;
  expiresAt: string;
  status: JellyfinQuickConnectState;
  connectionId?: string | undefined;
  error?: string | undefined;
}

export interface JellyfinQuickConnectControls {
  /** Starts a pairing; pass connectionId to re-auth an existing row and keep its id/device id. */
  start: (serverUrl: string, connectionId?: string) => void;
  /** Cancels a pending pairing on the server and clears the local state. */
  cancel: () => void;
  /** Cancels any pending pairing and clears the previous start error. */
  reset: () => void;
  session: JellyfinQuickConnectSession | null;
  startError: unknown;
  isStarting: boolean;
}

/**
 * Drives one Quick Connect attempt from the browser: start, then poll Mochil every 1.5 s (pending → authorized /
 * expired / failed). The Jellyfin secret never reaches this hook — the server only returns pending id, display code
 * and expiry. Authorizing invalidates the connection list and the library list.
 */
export function useJellyfinQuickConnect(onAuthorized?: (connectionId?: string) => void): JellyfinQuickConnectControls {
  const queryClient = useQueryClient();
  const [session, setSession] = useState<JellyfinQuickConnectSession | null>(null);
  const [startError, setStartError] = useState<unknown>(null);
  const [isStarting, setIsStarting] = useState(false);
  const pendingIdRef = useRef<string | null>(null);
  const startSequence = useRef(0);
  const onAuthorizedRef = useRef(onAuthorized);

  useEffect(() => {
    onAuthorizedRef.current = onAuthorized;
  }, [onAuthorized]);

  const invalidate = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: ["settings", "jellyfin"] });
    void queryClient.invalidateQueries({ queryKey: ["settings", "modules"] });
    void queryClient.invalidateQueries({ queryKey: ["modules"] });
    void queryClient.invalidateQueries({ queryKey: ["library", "libraries"] });
  }, [queryClient]);

  const start = (serverUrl: string, connectionId?: string) => {
    const sequence = startSequence.current + 1;
    startSequence.current = sequence;
    pendingIdRef.current = null;
    setSession(null);
    setStartError(null);
    setIsStarting(true);
    const input = connectionId === undefined ? { serverUrl } : { serverUrl, connectionId };
    void startJellyfinQuickConnect(input)
      .then((started) => {
        if (startSequence.current !== sequence) {
          // Cancelled or unmounted while the start request was in flight: stop the server-side poller.
          void cancelJellyfinQuickConnect(started.pending_id).catch(() => undefined);
          return;
        }
        setIsStarting(false);
        if (started.status === "pending") pendingIdRef.current = started.pending_id;
        setSession({
          pendingId: started.pending_id,
          code: started.code,
          expiresAt: started.expires_at,
          status: started.status,
          connectionId: started.connection_id,
          error: started.error,
        });
        if (started.status === "authorized") {
          pendingIdRef.current = null;
          invalidate();
          onAuthorizedRef.current?.(started.connection_id);
        }
      })
      .catch((error: unknown) => {
        if (startSequence.current !== sequence) return;
        pendingIdRef.current = null;
        setSession(null);
        setIsStarting(false);
        setStartError(error);
      });
  };

  const cancel = () => {
    startSequence.current += 1;
    const pending = pendingIdRef.current;
    pendingIdRef.current = null;
    setIsStarting(false);
    setSession(null);
    if (pending !== null) {
      void cancelJellyfinQuickConnect(pending).catch(() => undefined);
    }
  };

  const reset = () => {
    cancel();
    setStartError(null);
  };

  const pendingId = session?.status === "pending" ? session.pendingId : null;
  useEffect(() => {
    if (pendingId === null) return undefined;
    let cancelled = false;
    const poll = () => {
      void fetchJellyfinQuickConnectStatus(pendingId)
        .then((status) => {
          if (cancelled || status.status === "pending") return;
          pendingIdRef.current = null;
          setSession((current) =>
            current === null || current.pendingId !== pendingId
              ? current
              : {
                  ...current,
                  status: status.status,
                  connectionId: status.connection_id,
                  error: status.error,
                },
          );
          if (status.status === "authorized") {
            invalidate();
            onAuthorizedRef.current?.(status.connection_id);
          }
        })
        .catch(() => {
          // A transient poll failure keeps the countdown running; the next request or server expiry settles it.
        });
    };
    const interval = window.setInterval(poll, QUICK_CONNECT_POLL_MS);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, [pendingId, invalidate]);

  useEffect(
    () => () => {
      startSequence.current += 1;
      const pending = pendingIdRef.current;
      pendingIdRef.current = null;
      if (pending !== null) {
        void cancelJellyfinQuickConnect(pending).catch(() => undefined);
      }
    },
    [],
  );

  return { start, cancel, reset, session, startError, isStarting };
}
