import { readAlongMarkup } from './read-along-badge.js?v=2';

// Home's "Recently added" row: the newest publications across visible shelves.
export function createRecentRail({ $, escapeHTML, requestJSON, releaseCovers, installCoverFallbacks, isLibraryVisible = () => true, limit = 14 }) {
  async function load() {
    const rail = $("#recent-rail");
    try {
      const { data } = await requestJSON(`/api/books?sort=recent&limit=${limit * 2}`);
      const books = (data || []).filter((book) => isLibraryVisible(book.library_id)).slice(0, limit);
      rail.hidden = books.length === 0;
      if (rail.hidden) return;
      $("#dashboard-empty").hidden = true;
      releaseCovers($("#recent-track"));
      $("#recent-track").innerHTML = books
        .map((book) => {
          const title = escapeHTML(book.title || "Untitled");
          const by = escapeHTML((book.authors || []).join(", "));
          return `<a class="recent-card" href="${escapeHTML(book.read_url)}" aria-label="Open ${title}"><span class="cover-frame"><img class="cover" decoding="async" data-src="${escapeHTML(book.cover_url)}" data-title="${title}" alt="">${readAlongMarkup(book, "cover")}</span><strong>${title}</strong>${by ? `<small>${by}</small>` : ""}</a>`;
        })
        .join("");
      installCoverFallbacks($("#recent-track"));
    } catch {
      rail.hidden = true;
    }
  }
  return { load };
}
