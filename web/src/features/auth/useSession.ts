// features/auth/useSession.ts — the one hook feature screens read for "who is signed in" (plan §5.2: "screens
// only call hooks"). Session *expiry* is handled lower down, inside lib/http's request() (a 303-to-login on the
// real server, not a 401 — see lib/http.ts's comment) — this hook is for the common case: showing the signed-in
// account, e.g. on Settings → About. Shaped to match ui/Async's `AsyncQueryLike<Account>` directly (`data`, not
// `account`) so a screen can pass `useSession()` straight into `<Async query={useSession()}>` with no adapter.
import { useQuery } from "@tanstack/react-query";
import type { AsyncQueryLike } from "../../ui";
import { fetchAccounts, type Account } from "./api/session";

export function useSession(): AsyncQueryLike<Account> {
  const query = useQuery({ queryKey: ["session", "accounts"], queryFn: fetchAccounts });
  const data = query.data?.items.find((item) => item.id === query.data?.current_account_id);
  return {
    data,
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: () => void query.refetch(),
  };
}
