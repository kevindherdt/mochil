export const wikiHTML = `
  <section id="wiki-view" hidden>
    <header class="wiki-head">
      <div><h1>Wiki &amp; notes</h1><p>One linked workspace. Reading-note exports appear here too.</p></div>
      <div>
        <button id="wiki-export">Export</button>
        <button id="wiki-new-folder">New folder</button>
        <button class="primary" id="wiki-new">New page</button>
      </div>
    </header>
    <div class="wiki-shell">
      <aside class="wiki-sidebar">
        <div class="wiki-filter">
          <input id="wiki-search" type="search" placeholder="Find a page" aria-label="Find a page" />
          <button id="wiki-trash" aria-pressed="false">Trash</button>
        </div>
        <form class="wiki-folder-create" id="wiki-folder-create" hidden>
          <label for="wiki-folder-name">New folder</label>
          <div>
            <input id="wiki-folder-name" maxlength="600" placeholder="Folder name or Parent / Child" autocomplete="off" required />
            <button type="button" id="wiki-folder-cancel">Cancel</button>
            <button class="primary" type="submit">Create</button>
          </div>
          <small id="wiki-folder-status" role="status">Use / to create nested folders.</small>
        </form>
        <nav id="wiki-pages" aria-label="Wiki pages"></nav>
      </aside>
      <section class="wiki-workspace" id="wiki-workspace">
        <p class="empty-state">Choose a page or create your first note.</p>
      </section>
    </div>
  </section>`;

export function mountWiki(document) {
  if (document.querySelector("#wiki-view")) return;
  document
    .querySelector("#library-view")
    .insertAdjacentHTML("beforebegin", wikiHTML);
}
