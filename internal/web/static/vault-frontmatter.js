/** Presentation only: preserve YAML verbatim, never evaluate or rewrite it. */
export function splitVaultFrontmatter(value) {
  const source = String(value ?? '')
  const opening = source.match(/^\uFEFF?---(?:\r\n|\r|\n)/)
  if (!opening) return {properties: null, body: source}
  const remainder = source.slice(opening[0].length)
  const closing = /^---(?:\r\n|\r|\n|$)/m.exec(remainder)
  if (!closing) return {properties: null, body: source}
  return {
    properties: remainder.slice(0, closing.index),
    body: remainder.slice(closing.index + closing[0].length),
  }
}
