// Books the Hardcover shelf sync could not match by name, with a way to say which Hardcover book each one is.
// It only shows while the Hardcover module is on.
const escape = (value) =>
  String(value ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);

export const hardcoverShelfHTML = `
  <details class="settings-accordion hardcover-shelf" data-hardcover-shelf hidden>
    <summary><span><strong>Hardcover shelf</strong><small>Books that could not be matched</small></span><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m8 10 4 4 4-4" /></svg></summary>
    <div class="settings-accordion-body">
      <p>Books are matched to Hardcover by title and author. When that fails, a book is listed here after you read it: find it on Hardcover and choose the right entry, and it syncs from then on.</p>
      <div id="hardcover-shelf-list"></div>
      <p id="hardcover-shelf-status" role="status"></p>
    </div>
  </details>`;

export function mountHardcoverShelf(document) {
  if (document.querySelector("[data-hardcover-shelf]")) return;
  document
    .querySelector('[data-settings-panel="metadata"]')
    .insertAdjacentHTML("beforeend", hardcoverShelfHTML);
}

export function createHardcoverShelf({ document, $, requestJSON }) {
  mountHardcoverShelf(document);
  const root = () => $("[data-hardcover-shelf]");
  let items = [];
  let open = null; // the book being linked: {library, book, query, results, busy}

  const keyOf = (item) => `${item.library}/${item.book}`;
  const status = (text) => ($("#hardcover-shelf-status").textContent = text || "");

  function resultsMarkup(search) {
    if (search.busy) return "<p>Searching Hardcover…</p>";
    if (!search.results) return "";
    if (!search.results.length) return "<p>Nothing found. Try fewer words.</p>";
    return `<ul class="hardcover-results">${search.results
      .map(
        (result) =>
          `<li><span><strong>${escape(result.title)}</strong><small>${escape((result.authors || []).join(", "))}${result.year ? ` · ${escape(result.year)}` : ""}</small></span>` +
          `<a href="${escape(result.source_url)}" target="_blank" rel="noopener noreferrer">View</a>` +
          `<button type="button" class="primary" data-action="choose" data-id="${escape(result.provider_id)}">Choose</button></li>`,
      )
      .join("")}</ul>`;
  }

  function render() {
    const list = $("#hardcover-shelf-list");
    if (!items.length) {
      list.innerHTML = "<p>Nothing to link. Every book you have read was matched.</p>";
      return;
    }
    list.innerHTML = `<ul class="hardcover-skipped">${items
      .map((item) => {
        const search = open && keyOf(open) === keyOf(item) ? open : null;
        const authors = (item.authors || []).join(", ");
        return (
          `<li data-key="${escape(keyOf(item))}"><div class="hardcover-skipped-row"><span><strong>${escape(item.title)}</strong>${authors ? `<small>${escape(authors)}</small>` : ""}</span>` +
          (search ? "" : `<button type="button" data-action="find" data-library="${escape(item.library)}" data-book="${escape(item.book)}">Find on Hardcover</button>`) +
          `</div>` +
          (search
            ? `<div class="hardcover-search"><input id="hardcover-search-input" value="${escape(search.query)}" aria-label="Search Hardcover" /><button type="button" data-action="search">Search</button><button type="button" data-action="cancel">Cancel</button></div>${resultsMarkup(search)}`
            : "") +
          `</li>`
        );
      })
      .join("")}</ul>`;
  }

  async function load() {
    try {
      const data = (await requestJSON("/api/metadata/hardcover/skipped")).data;
      items = data.items || [];
      root().hidden = !data.enabled;
      if (data.enabled) render();
    } catch (_) {
      root().hidden = true; // not an administrator, or the module is unavailable
    }
  }

  async function search() {
    const query = $("#hardcover-search-input")?.value.trim();
    if (!open || !query) return;
    open.query = query;
    open.busy = true;
    open.results = null;
    render();
    try {
      open.results = (await requestJSON(`/api/metadata/hardcover/search?q=${encodeURIComponent(query)}`)).data;
      status("");
    } catch (error) {
      open.results = [];
      status(error.message || "Hardcover could not be reached.");
    }
    open.busy = false;
    render();
  }

  async function choose(providerID) {
    if (!open) return;
    const { library, book } = open;
    try {
      await requestJSON("/api/metadata/hardcover/link", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ library, book, provider_id: providerID }),
      });
      items = items.filter((item) => keyOf(item) !== `${library}/${book}`);
      open = null;
      status("Linked. The book is being sent to your Hardcover shelf now.");
    } catch (error) {
      status(error.message || "The link could not be saved.");
    }
    render();
  }

  function onClick(event) {
    const target = event.target.closest?.("[data-action]");
    if (!target) return;
    const { action } = target.dataset;
    if (action === "find") {
      const item = items.find((entry) => entry.library === target.dataset.library && entry.book === target.dataset.book);
      if (!item) return;
      open = { library: item.library, book: item.book, query: item.title, results: null, busy: false };
      status("");
      render();
      search();
    } else if (action === "search") search();
    else if (action === "cancel") {
      open = null;
      render();
    } else if (action === "choose") choose(target.dataset.id);
  }

  return {
    bind() {
      $("#hardcover-shelf-list").addEventListener("click", onClick);
      root().addEventListener("toggle", () => {
        if (root().open) load();
      });
    },
    load,
  };
}
