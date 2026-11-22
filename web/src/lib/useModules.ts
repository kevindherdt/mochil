// lib/useModules — /api/modules, one of the 8 contract-fixtured endpoints. Both the shell (does the dock get a
// Lyana place?) and the library header (does the AI button exist?) ask this, so it lives in lib/ rather than in
// either feature.
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { request } from "./http";

const moduleSchema = z.object({
  id: z.string(),
  name: z.string(),
  description: z.string().nullish(),
  enabled: z.boolean(),
  default_on: z.boolean().nullish(),
  // The live server sends `"kinds": null` for modules that apply to no library kind (narration, hermes, editor…),
  // while the contract fixture simply omits the field. `.optional()` alone rejected the null and made this whole
  // query throw — which silently hid the AI button. `.nullish()` accepts both shapes.
  kinds: z.array(z.string()).nullish(),
});

export type ModuleInfo = z.infer<typeof moduleSchema>;

/** The chat/AI module's id on the real server is `hermes` (name "Hermes chat", surfaced as Lyana AI). */
export const AI_MODULE_ID = "hermes";

export async function fetchModules(): Promise<ModuleInfo[]> {
  const raw = await request<unknown>("/api/modules");
  return z.array(moduleSchema).parse(raw);
}

/** Modules only change in Settings, so this is cached for the session instead of refetched per screen. */
export function useModules(): ModuleInfo[] {
  const query = useQuery({ queryKey: ["modules"], queryFn: fetchModules, staleTime: Infinity, retry: false });
  return query.data ?? [];
}

/** Whether the AI/Lyana module is enabled — the one thing the chrome needs to know. */
export function useAiEnabled(): boolean {
  return useModules().some((module) => module.id === AI_MODULE_ID && module.enabled);
}
