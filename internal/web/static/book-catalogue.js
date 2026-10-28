import { emptySpec, errorSpec, renderStatePanel } from "./state-panel.js?v=1";

const stateHandlers = (retry) => ({
  retry,
  settings: () => { location.hash = "#/settings"; },
  "clear-search": () => {
    const input = document.querySelector("#search");
    if (!input) return;
    input.value = "";
    input.dispatchEvent(new Event("input", { bubbles: true }));
    input.focus();
  },
});

const defaultPageSize = 120;

export function createBookCatalogue({
  $,
  requestJSON,
  createBoundedWindow,
  createContinuousPager,
  cards,
  collections,
  libraryState,
  getItemLayout,
  abortSeries,
  onNavigationChange,
  setCurrentBucket,
  isActive = () => true,
  AbortController: AbortControllerClass = AbortController,
  pageSize = defaultPageSize,
  getSort = () => '',
}) {
  let books = [];
  let total = 0;
  let startOffset = 0;
  let navigation = [];
  let request;
  let navigationRequest;
  let continuation;
  let prepending;
  let nextPager;
  let previousPager;

  const container = $("#books");
  const status = $("#status");
  const bookWindow = createBoundedWindow({
    container,
    topSpacer: $("#book-top-spacer"),
    bottomSpacer: $("#book-bottom-spacer"),
    onRemove: (nodes) => nodes.forEach((node) => cards.releaseCovers(node)),
  });

  function queryFor(offset, limit = pageSize) {
    const query = new URLSearchParams({ limit, offset });
    if (!offset) query.delete("offset");
    if (libraryState.selected()) query.set("library", libraryState.selected());
    const search = $("#search").value.trim();
    if (search) query.set("q", search);
    if (getSort()) query.set("sort", getSort());
    return query;
  }

  // Only a search with results can be kept as a smart collection.
  function updateSaveSearch() {
    const button = $("#save-search");
    if (!button) return;
    const search = $("#search").value.trim();
    button.hidden = !(search && books.length && libraryState.selected());
    button.onclick = () => collections.saveSearch?.(search);
  }

  function render(newBooks, mode = "replace") {
    const layout = getItemLayout();
    const markup = newBooks.map((book) => cards.markup(book, layout)).join("");
    container.classList.toggle("book-list", layout === "list");
    if (mode === "replace") {
      bookWindow.reset();
      cards.releaseCovers(container);
      container.innerHTML = markup;
    } else {
      const insertion = bookWindow.begin(mode);
      container.insertAdjacentHTML(
        mode === "append" ? "beforeend" : "afterbegin",
        markup,
      );
      const removed = bookWindow.finish(insertion);
      if (removed.start) {
        books.splice(0, removed.start);
        startOffset += removed.start;
      }
      if (removed.end) books.splice(-removed.end, removed.end);
    }
    cards.installCoverFallbacks(container);
    collections.installActions(container);
    if (!books.length) {
      renderStatePanel(container, emptySpec({ noun: "books", query: $("#search")?.value || "" }), stateHandlers(() => load(true)));
      $("#load-more").hidden = true;
      status.textContent = "";
      updateSaveSearch();
      return;
    }
    const end = startOffset + books.length;
    status.textContent = "";
    updateSaveSearch();
    $("#load-more").hidden = end >= total;
    $("#load-more").disabled = false;
    $("#load-more").textContent = "Load more books";
    nextPager?.refresh();
    previousPager?.refresh();
  }

  async function loadNavigation() {
    navigationRequest?.abort();
    const currentRequest = new AbortControllerClass();
    navigationRequest = currentRequest;
    const query = queryFor(0, pageSize);
    query.delete("limit");
    try {
      const result = await requestJSON(`/api/book-navigation?${query}`, {
        signal: currentRequest.signal,
      });
      if (navigationRequest !== currentRequest) return;
      navigation = result.data;
    } catch (error) {
      if (error.name !== "AbortError" && navigationRequest === currentRequest)
        navigation = [];
    }
    if (navigationRequest === currentRequest) onNavigationChange();
  }

  async function load(reset = false, requestedOffset = 0) {
    if (reset) {
      abortSeries();
      request?.abort();
    }
    const currentRequest = new AbortControllerClass();
    request = currentRequest;
    if (reset) {
      startOffset = Math.max(0, requestedOffset);
      books = [];
      total = 0;
      navigation = [];
      onNavigationChange();
      if (!getSort()) void loadNavigation();
      cards.releaseCovers(container);
      container.innerHTML = "";
      status.textContent = "Opening the shelves…";
    }
    const offset = reset ? startOffset : startOffset + books.length;
    try {
      if (!reset) {
        $("#load-more").disabled = true;
        $("#load-more").textContent = "Loading…";
      }
      const { data, response } = await requestJSON(
        `/api/books?${queryFor(offset)}`,
        { signal: currentRequest.signal },
      );
      if (request !== currentRequest) return false;
      total = Number(response.headers.get("X-Total-Count")) || data.length;
      books.push(...data);
      render(data, reset ? "replace" : "append");
      return true;
    } catch (error) {
      if (error.name !== "AbortError" && request === currentRequest) {
        if (reset) {
          status.textContent = "";
          renderStatePanel(container, errorSpec(error, "your books"), stateHandlers(() => load(true, requestedOffset)));
        } else status.textContent = `Could not load more books: ${error.message}`;
      }
      return false;
    } finally {
      nextPager?.refresh();
    }
  }

  async function loadMore() {
    if (continuation) return continuation;
    continuation = load(false);
    try {
      return await continuation;
    } finally {
      continuation = null;
      nextPager?.refresh();
    }
  }

  async function loadPrevious() {
    if (prepending || startOffset <= 0) return prepending;
    prepending = (async () => {
      const offset = Math.max(0, startOffset - pageSize);
      try {
        const { data } = await requestJSON(
          `/api/books?${queryFor(offset, startOffset - offset)}`,
        );
        if (!data.length) return false;
        startOffset = offset;
        books.unshift(...data);
        render(data, "prepend");
        return true;
      } catch (error) {
        status.textContent = `Could not load earlier books: ${error.message}`;
        return false;
      }
    })();
    try {
      return await prepending;
    } finally {
      prepending = null;
      previousPager?.refresh();
    }
  }

  async function jump(bucket) {
    if (!bucket) {
      request?.abort();
      await load(true, 0);
      $("#book-catalog").scrollIntoView({ block: "start" });
      setCurrentBucket("");
      return;
    }
    const target = navigation.find((item) => item.bucket === bucket);
    if (!target) return;
    request?.abort();
    await load(true, Math.max(0, target.offset - 40));
    const card = [...container.children].find(
      (item) => item.dataset.bucket === bucket,
    );
    card?.scrollIntoView({ block: "start" });
    setCurrentBucket(bucket);
  }

  function bind() {
    nextPager = createContinuousPager({
      sentinel: $("#book-sentinel"),
      button: $("#load-more"),
      label: "books",
      canLoad: () =>
        isActive() &&
        !$("#book-catalog").hidden &&
        !continuation &&
        !prepending &&
        startOffset + books.length < total,
      load: loadMore,
    });
    previousPager = createContinuousPager({
      sentinel: $("#book-start-sentinel"),
      button: $("#book-load-previous"),
      label: "previous books",
      canLoad: () =>
        isActive() &&
        !$("#book-catalog").hidden &&
        !continuation &&
        !prepending &&
        startOffset > 0,
      load: loadPrevious,
      rootMargin: "500px",
    });
  }

  function updateCurrentFromScroll(top) {
    for (const card of container.children) {
      if (card.getBoundingClientRect().bottom > top + 8) {
        setCurrentBucket(card.dataset.bucket || "#");
        break;
      }
    }
  }

  function abort() {
    request?.abort();
    navigationRequest?.abort();
  }

  return {
    abort,
    bind,
    jump,
    load,
    navigation: () => navigation,
    updateCurrentFromScroll,
  };
}
