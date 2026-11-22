// features/auth/api/session.ts — typed endpoint + zod schema for /api/accounts (plan §5.2), validated against
// contracts/api/accounts.json — the real Go test fixture, not a guess at the shape.
import { z } from "zod";
import { request } from "../../../lib/http";

const accountSchema = z.object({
  id: z.string(),
  username: z.string(),
  role: z.string(),
  disabled: z.boolean(),
});

const accountsResponseSchema = z.object({
  current_account_id: z.string(),
  registration_enabled: z.boolean(),
  environment_recovery_enabled: z.boolean(),
  items: z.array(accountSchema),
});

export type Account = z.infer<typeof accountSchema>;
export type AccountsResponse = z.infer<typeof accountsResponseSchema>;

export async function fetchAccounts(): Promise<AccountsResponse> {
  const raw = await request<unknown>("/api/accounts");
  return accountsResponseSchema.parse(raw);
}
