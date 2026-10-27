import { diffLines } from './wiki-diff.js?v=1'

function historyDate(value) {
  const date = new Date(value)
  return Number.isFinite(date.getTime()) ? date.toLocaleString() : 'Saved time unavailable'
}

export function renderWikiComparison(snapshot, current, escapeHTML) {
  const earlier = String(snapshot?.content ?? '')
  const latest = String(current?.content ?? '')
  const changes = diffLines(earlier, latest)
  if (!changes) return `<p class="wiki-diff-note">This revision is too large for an inline comparison. Its complete earlier text is shown below.</p><pre class="wiki-snapshot">${escapeHTML(earlier)}</pre>`
  if (!changes.some(line => line.kind !== 'same')) return '<p class="wiki-diff-note">The text is unchanged; only the title or page state changed.</p>'
  const revision = Number.isFinite(Number(snapshot?.revision)) ? Number(snapshot.revision) : 0
  return `<div class="wiki-diff" aria-label="Changes from revision ${revision}">${changes.map(line => `<div class="${line.kind}"><span aria-hidden="true">${line.kind === 'add' ? '+' : line.kind === 'remove' ? '−' : ' '}</span><code>${escapeHTML(line.text) || ' '}</code></div>`).join('')}</div>`
}

export function renderWikiHistory(entries, escapeHTML) {
  const revisions = Array.isArray(entries) ? entries : []
  const rows = revisions.map((entry, index) => {
    const revision = Number.isFinite(Number(entry?.revision)) ? Number(entry.revision) : 0
    return `<details><summary><span><strong>Revision ${revision}</strong><small>${escapeHTML(historyDate(entry?.saved_at))}</small></span><span class="wiki-history-actions"><button type="button" data-wiki-compare="${index}">Compare</button><button type="button" data-wiki-revision="${revision}">Restore</button></span></summary><div class="wiki-comparison"></div></details>`
  }).join('') || '<p>No earlier versions.</p>'
  return `<section class="wiki-history"><header><div><h3>History</h3><small>Compare an earlier revision with the current page.</small></div><button id="wiki-history-close" aria-label="Close history">×</button></header>${rows}</section>`
}
