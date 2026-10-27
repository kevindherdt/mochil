import { renderWikiTree, wikiTree } from './wiki-tree.js?v=2'
import { bindWikiDrag } from './wiki-drag.js?v=1'
import { mountWiki } from './wiki-template.js?v=1'
import { renderWikiPage } from './wiki-page-view.js?v=1'
import { renderWikiComparison, renderWikiHistory } from './wiki-history-view.js?v=1'
import { renderWikiEditor, wikiSaveFailureMessage } from './wiki-editor-view.js?v=1'
import { wikiFailureMessage } from './wiki-errors.js?v=1'

export function createWiki({ document, $, escapeHTML, requestJSON }) {
  mountWiki(document)
  let pages=[], folders=[], current=null, trash=false, dirty=false
  const filtered=()=>{const q=$('#wiki-search').value.trim().toLowerCase();return pages.filter(p=>!q||p.title.toLowerCase().includes(q))}
  function renderList(){const shown=filtered(),tree=shown.length||folders.length?renderWikiTree(wikiTree(shown,trash?[]:folders),escapeHTML,current?.id):`<p>${trash?'Trash is empty.':'No pages yet.'}</p>`;$('#wiki-pages').innerHTML=trash?tree:`<div class="wiki-root-drop" data-drop-folder="">All pages <small>Drop here to move to root</small></div>${tree}`}
  async function load(){const [pageResult,folderResult]=await Promise.all([requestJSON(`/api/wiki${trash?'?deleted=1':''}`),trash?Promise.resolve({data:[]}):requestJSON('/api/wiki/folders')]);pages=pageResult.data||[];folders=folderResult.data||[];renderList();if(current&&!pages.some(p=>p.id===current.id)){current=null;empty()}}
  function empty(){$('#wiki-workspace').innerHTML=`<p class="empty-state">${trash?'Choose a deleted page to restore it.':'Choose a page or create your first note.'}</p>`}
  async function open(id){if(dirty&&!confirm('Discard your unsaved changes?'))return;const result=await requestJSON(`/api/wiki/${id}`);current=result.data;dirty=false;renderList();renderPage()}
  async function renderPage(){const backlinks=(await requestJSON(`/api/wiki/${current.id}/backlinks`)).data;$('#wiki-workspace').innerHTML=renderWikiPage(current,backlinks,escapeHTML)
    $('#wiki-edit')?.addEventListener('click',()=>edit());$('#wiki-delete')?.addEventListener('click',remove);$('#wiki-restore')?.addEventListener('click',restore);$('#wiki-purge')?.addEventListener('click',purge);$('#wiki-history')?.addEventListener('click',history)
  }
  function edit(folder=current?.folder||''){dirty=false;$('#wiki-workspace').innerHTML=renderWikiEditor(current,folder,escapeHTML);const form=$('.wiki-editor');form.oninput=()=>{dirty=true};$('#wiki-cancel').onclick=()=>{dirty=false;current?renderPage():empty()};form.onsubmit=save;$('#wiki-title').focus()}
  async function save(event){event.preventDefault();const body={title:$('#wiki-title').value,folder:$('#wiki-folder').value,content:$('#wiki-content').value};if(current)body.expected_revision=current.revision;try{const result=await requestJSON(current?`/api/wiki/${current.id}`:'/api/wiki',{method:current?'PUT':'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});current=result.data;dirty=false;await load();await renderPage()}catch(error){$('#wiki-editor-status').textContent=wikiSaveFailureMessage(error)}}
  async function movePage(id, folder){const summary=pages.find(page=>page.id===id);if(!summary||summary.folder===folder)return;const ownPath=[summary.folder,summary.title].filter(Boolean).join('/');if(folder===ownPath||folder.startsWith(`${ownPath}/`)){alert('A page cannot be moved inside itself.');return}try{const result=await requestJSON(`/api/wiki/${id}`);const page=result.data;const moved=await requestJSON(`/api/wiki/${id}`,{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({title:page.title,folder,content:page.content,expected_revision:page.revision})});if(current?.id===id)current=moved.data;await load();if(current?.id===id)await renderPage()}catch(error){alert(`Could not move page: ${wikiFailureMessage(error)}`)}}
  async function remove(){if(!confirm(`Move “${current.title}” to trash? You can restore it later.`))return;const result=await requestJSON(`/api/wiki/${current.id}?expected_revision=${current.revision}`,{method:'DELETE'});current=result.data;await load();empty()}
  async function restore(){const result=await requestJSON(`/api/wiki/${current.id}/restore`,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({expected_revision:current.revision})});current=result.data;trash=false;$('#wiki-trash').setAttribute('aria-pressed','false');await load();renderPage()}
  async function purge(){const required=`PURGE ${current.title}`,confirmation=prompt(`This permanently deletes “${current.title}” and every saved revision. This cannot be undone.\n\nType ${required} to continue.`);if(confirmation===null)return;if(confirmation!==required){alert('The confirmation did not match. Nothing was deleted.');return}try{await requestJSON(`/api/wiki/${current.id}/purge`,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({expected_revision:current.revision,confirmation})});current=null;await load();empty()}catch(error){alert(wikiFailureMessage(error,'The page could not be deleted. Check the connection and try again.'))}}
  async function history(){const entries=(await requestJSON(`/api/wiki/${current.id}/history`)).data;$('#wiki-workspace').insertAdjacentHTML('beforeend',renderWikiHistory(entries,escapeHTML));const panel=$('.wiki-history');panel._entries=Array.isArray(entries)?entries:[];$('#wiki-history-close').onclick=()=>panel.remove()}
  $('#wiki-pages').onclick=e=>{const b=e.target.closest('[data-wiki-id]');if(b)open(b.dataset.wikiId)}
  $('#wiki-workspace').onclick=async e=>{const link=e.target.closest('[data-wiki-title]');if(link){const match=pages.find(p=>p.title.toLowerCase()===link.dataset.wikiTitle.trim().toLowerCase());if(match)open(match.id);else if(confirm(`Create “${link.dataset.wikiTitle}”?`)){current=null;edit();$('#wiki-title').value=link.dataset.wikiTitle}}const compareButton=e.target.closest('[data-wiki-compare]');if(compareButton){e.preventDefault();const panel=compareButton.closest('.wiki-history'),details=compareButton.closest('details');details.open=!details.open;if(details.open&&!details.dataset.rendered){details.querySelector('.wiki-comparison').innerHTML=renderWikiComparison(panel._entries[Number(compareButton.dataset.wikiCompare)],current,escapeHTML);details.dataset.rendered='true'}}const restoreButton=e.target.closest('[data-wiki-revision]');if(restoreButton&&confirm('Restore this version? Your current version will remain in history.')){const result=await requestJSON(`/api/wiki/${current.id}/restore-version`,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({revision:Number(restoreButton.dataset.wikiRevision),expected_revision:current.revision})});current=result.data;dirty=false;await load();renderPage()}}
  $('#wiki-search').oninput=renderList
  $('#wiki-new').onclick=()=>{if(dirty&&!confirm('Discard your unsaved changes?'))return;current=null;edit()}
  const folderForm=$('#wiki-folder-create'),folderInput=$('#wiki-folder-name'),folderStatus=$('#wiki-folder-status')
  const closeFolderForm=()=>{folderForm.hidden=true;folderInput.value='';folderStatus.textContent='Use / to create nested folders.';$('#wiki-new-folder').setAttribute('aria-expanded','false')}
  $('#wiki-new-folder').setAttribute('aria-controls','wiki-folder-create')
  $('#wiki-new-folder').setAttribute('aria-expanded','false')
  $('#wiki-new-folder').onclick=()=>{if(trash)return;folderForm.hidden=false;$('#wiki-new-folder').setAttribute('aria-expanded','true');folderInput.focus()}
  $('#wiki-folder-cancel').onclick=closeFolderForm
  folderInput.onkeydown=event=>{if(event.key==='Escape'){event.preventDefault();closeFolderForm()}}
  folderForm.onsubmit=async event=>{event.preventDefault();const folder=folderInput.value.trim();if(!folder)return;const submit=folderForm.querySelector('[type="submit"]');submit.disabled=true;folderStatus.textContent='Creating…';try{await requestJSON('/api/wiki/folders',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({folder})});closeFolderForm();await load()}catch(error){folderStatus.textContent=`Could not create folder: ${wikiFailureMessage(error)}`}finally{submit.disabled=false}}
  $('#wiki-trash').onclick=async()=>{trash=!trash;current=null;dirty=false;closeFolderForm();$('#wiki-trash').setAttribute('aria-pressed',String(trash));$('#wiki-new-folder').disabled=trash;await load();empty()}
  $('#wiki-export').onclick=()=>{location.href='/api/wiki/export'}
  $('#wiki-pages').dataset.dropFolder=''
  bindWikiDrag($('#wiki-pages'),movePage)
  return {load}
}
