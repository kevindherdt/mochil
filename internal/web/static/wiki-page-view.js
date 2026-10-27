import { wikiPurgeState } from './wiki-retention.js?v=1'
import { renderWikiMarkdown } from './wiki-markdown.js?v=1'

function formattedDate(value) {
  const date = new Date(value)
  return Number.isFinite(date.getTime()) ? date.toLocaleString() : null
}

export function wikiPagePresentation(page, now = Date.now()) {
  if (!page?.deleted_at) {
    const updated = formattedDate(page?.updated_at)
    const folder = String(page?.folder || '').trim()
    const revision = Number.isFinite(Number(page?.revision)) ? Number(page.revision) : 0
    return {
      status: `${folder ? `${folder} · ` : ''}Revision ${revision}${updated ? ` · ${updated}` : ' · Update time unavailable'}`,
      actions: '<button id="wiki-history">History</button><button id="wiki-edit">Edit</button><button id="wiki-delete" class="quiet-danger">Trash</button>',
    }
  }

  const deleted = formattedDate(page.deleted_at)
  const purge = wikiPurgeState(page.deleted_at, now)
  const purgeDate = Number.isFinite(purge.purgeAt.getTime()) ? purge.purgeAt.toLocaleString() : null
  const available = purge.eligible
    ? 'Permanent deletion available'
    : purgeDate ? `Permanent deletion available ${purgeDate}` : 'Permanent deletion unavailable until the deletion time is known'
  return {
    status: `${deleted ? `Deleted ${deleted}` : 'Deletion time unavailable'} · ${available}`,
    actions: `<button id="wiki-restore">Restore</button><button id="wiki-purge" class="quiet-danger" ${purge.eligible ? '' : `disabled title="${purgeDate ? `Available ${purgeDate}` : 'Deletion time unavailable'}"`}>Delete permanently</button>`,
  }
}

export function renderWikiPage(page, backlinks, escapeHTML, now = Date.now()) {
  const presentation = wikiPagePresentation(page, now)
  const linked = Array.isArray(backlinks) ? backlinks : []
  const backlinkMarkup = linked.length
    ? `<aside class="wiki-backlinks"><h3>Linked from</h3>${linked.map(item => `<button data-wiki-id="${escapeHTML(item?.id ?? '')}">${escapeHTML(item?.title || 'Untitled')}</button>`).join('')}</aside>`
    : ''
  return `<header><div><h2>${escapeHTML(page?.title || 'Untitled')}</h2><small>${escapeHTML(presentation.status)}</small></div><div>${presentation.actions}</div></header><article class="wiki-reading">${renderWikiMarkdown(page?.content, escapeHTML)}</article>${backlinkMarkup}`
}
