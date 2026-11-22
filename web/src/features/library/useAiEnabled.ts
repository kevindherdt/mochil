// features/library/useAiEnabled.ts — whether the header should offer the AI button at all. Cheap and stable
// (modules only change in Settings), so it is cached for the session instead of refetched per screen.
import { useQuery } from "@tanstack/react-query";
import { AI_MODULE_ID, fetchModules } from "./api/modules";

export function useAiEnabled(): boolean {
  const query = useQuery({
    queryKey: ["modules"],
    queryFn: fetchModules,
    staleTime: Infinity,
    retry: false,
  });
  return query.data?.some((module) => module.id === AI_MODULE_ID && module.enabled) ?? false;
}
