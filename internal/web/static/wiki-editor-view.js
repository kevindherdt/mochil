import { wikiSaveFailureMessage } from './wiki-errors.js?v=1'

export { wikiSaveFailureMessage }

export const wikiEditorStatus = 'Markdown · [[Page links]] · use / for nested folders · changes are versioned'

export function renderWikiEditor(page, folder, escapeHTML) {
  const title = escapeHTML(page?.title || '')
  const folderValue = escapeHTML(folder ?? page?.folder ?? '')
  const content = escapeHTML(page?.content || '')
  return `<form class="wiki-editor"><header><div class="wiki-editor-identity"><input id="wiki-title" maxlength="300" required value="${title}" placeholder="Page title" aria-label="Page title"><input id="wiki-folder" maxlength="600" value="${folderValue}" placeholder="Folder / nested folder" aria-label="Folder path"></div><div><button type="button" id="wiki-cancel">Cancel</button><button class="primary">Save</button></div></header><textarea id="wiki-content" maxlength="2097152" placeholder="Write in Markdown. Link another page with [[Page title]].">${content}</textarea><p id="wiki-editor-status" role="status">${wikiEditorStatus}</p></form>`
}
