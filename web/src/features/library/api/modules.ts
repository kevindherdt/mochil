// features/library/api/modules.ts — /api/modules, one of the 8 contract-fixtured endpoints. The library header
// shows an AI button only when the chat module is actually enabled: advertising a feature the server doesn't
// have is the same mistake the legacy dock avoided by hiding Lyana without her module.
import { z } from "zod";
import { request } from "../../../lib/http";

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

export async function fetchModules(): Promise<ModuleInfo[]> {
  const raw = await request<unknown>("/api/modules");
  return z.array(moduleSchema).parse(raw);
}

/** The chat/AI module's id on the real server is `hermes` (name "Hermes chat", surfaced as Lyana AI). */
export const AI_MODULE_ID = "hermes";
