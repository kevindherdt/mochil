export type EmptyTargetReason = "title" | "failed" | "pending";

/** What an empty target cell says. A name the server could not work out is not a missing title. */
export function emptyTargetText(reason: EmptyTargetReason): string {
  if (reason === "failed") return "name unavailable";
  if (reason === "pending") return "working it out…";
  return "needs a title";
}
