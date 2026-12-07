// Deliberate violation for scripts/check-lint-fixtures.mjs: `status` is never declared here, so it resolves to
// lib.dom's `window.status` and type-checks. no-restricted-globals must reject it.
export function EmptyMessage({ noun }: { noun: string }) {
  return <p>{status === "read" ? `No finished ${noun} yet.` : `No ${noun} yet.`}</p>;
}
