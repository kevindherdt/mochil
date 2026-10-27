export const wikiTrashRetentionMilliseconds = 7 * 24 * 60 * 60 * 1000

export function wikiPurgeState(deletedAt, now = Date.now()) {
  const deleted = new Date(deletedAt)
  const purgeAt = new Date(deleted.getTime() + wikiTrashRetentionMilliseconds)
  return { purgeAt, eligible: Number.isFinite(purgeAt.getTime()) && purgeAt.getTime() <= Number(now) }
}
