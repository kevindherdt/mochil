import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { AsyncQueryLike } from "../../ui";
import {
  fetchAccountLanguages,
  forgetAllRememberedShows,
  forgetRememberedShow,
  saveAccountLanguages,
  type AccountLanguagePreferences,
} from "./api/videoLanguages";
import { registerVideoPreferenceWrite } from "../../lib/videoPreferenceRefresh";

export function useAccountLanguages(): AsyncQueryLike<AccountLanguagePreferences> {
  const query = useQuery({
    queryKey: ["settings", "account-languages"],
    queryFn: fetchAccountLanguages,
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

export function useSaveAccountLanguages(): {
  save: (audioLanguage: string, subtitleLanguage: string, onDone?: () => void) => void;
  isPending: boolean;
  error: unknown;
  reset: () => void;
} {
  const queryClient = useQueryClient();
  const mutation = useMutation({
    mutationFn: ({ audioLanguage, subtitleLanguage }: { audioLanguage: string; subtitleLanguage: string }) =>
      registerVideoPreferenceWrite(
        queryClient,
        saveAccountLanguages(audioLanguage, subtitleLanguage),
      ),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["settings", "account-languages"] });
    },
  });
  return {
    save: (audioLanguage, subtitleLanguage, onDone) =>
      mutation.mutate({ audioLanguage, subtitleLanguage }, { onSuccess: () => onDone?.() }),
    isPending: mutation.isPending,
    error: mutation.error,
    reset: () => mutation.reset(),
  };
}

export function useForgetRememberedShows(): {
  forget: (library: string, show: string, onDone?: () => void) => void;
  forgetAll: (onDone?: () => void) => void;
  isPending: boolean;
  error: unknown;
  reset: () => void;
} {
  const queryClient = useQueryClient();
  const mutation = useMutation({
    mutationFn: (target: { library?: string; show?: string }) =>
      registerVideoPreferenceWrite(
        queryClient,
        target.library !== undefined && target.show !== undefined
          ? forgetRememberedShow(target.library, target.show)
          : forgetAllRememberedShows(),
      ),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["settings", "account-languages"] });
    },
  });
  return {
    forget: (library, show, onDone) => mutation.mutate({ library, show }, { onSuccess: () => onDone?.() }),
    forgetAll: (onDone) => mutation.mutate({}, { onSuccess: () => onDone?.() }),
    isPending: mutation.isPending,
    error: mutation.error,
    reset: () => mutation.reset(),
  };
}
