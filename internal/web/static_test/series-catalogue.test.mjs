import test from "node:test";
import assert from "node:assert/strict";
import {
  createSeriesCatalogue,
  seriesContext,
} from "../static/series-catalogue.js";

function deferred() {
  let resolve;
  const promise = new Promise((done) => (resolve = done));
  return { promise, resolve };
}

function fixture(requestJSON) {
  const index = {
    hidden: true,
    innerHTML: "",
    querySelectorAll: () => [],
  };
  const elements = {
    "#series-index": index,
    "#book-catalog": {},
    "#status": {},
    "#search": { value: "Robot" },
    "#series-sentinel": {},
    "#series-load-more": {},
  };
  let bookAborts = 0;
  const catalogue = createSeriesCatalogue({
    $: (selector) => elements[selector],
    document: { createElement() {} },
    escapeHTML: String,
    requestJSON,
    createContinuousPager: () => ({ refresh() {} }),
    cards: {
      markup() {},
      bookmarkIcon: "bookmark",
      installCoverFallbacks() {},
      releaseCovers() {},
    },
    collections: { installActions() {} },
    libraryState: { selected: () => "books" },
    getBrowseMode: () => "series",
    getSeriesLayout: () => "covers",
    getItemLayout: () => "covers",
    getActiveBucket: () => "R",
    abortBooks: () => bookAborts++,
    AbortController: class {
      constructor() {
        this.signal = {};
      }
      abort() {
        this.signal.aborted = true;
      }
    },
  });
  catalogue.bind();
  return { catalogue, elements, getBookAborts: () => bookAborts };
}

const response = (data, total = data.length) => ({
  data,
  response: { headers: { get: () => String(total) } },
});

test("series context omits unknown authors and includes shelf in all-shelves mode", () => {
  const item = {
    authors: ["Unknown", "Ada Lovelace"],
    library_name: "Classics",
  };
  assert.equal(seriesContext(item, true), "Ada Lovelace · Classics");
  assert.equal(seriesContext(item, false), "Ada Lovelace");
});

test("series catalogue owns its filters and empty state", async () => {
  let requested;
  const { catalogue, elements, getBookAborts } = fixture(async (url) => {
    requested = url;
    return response([]);
  });
  assert.equal(await catalogue.load(), true);
  assert.match(requested, /library=books/);
  assert.match(requested, /bucket=R/);
  assert.match(requested, /q=Robot/);
  assert.match(elements["#series-index"].innerHTML, /No matches for “Robot”/);
  assert.equal(getBookAborts(), 1);
});

test("a superseded series response cannot replace newer state", async () => {
  const requests = [];
  const { catalogue, elements } = fixture(() => {
    const request = deferred();
    requests.push(request);
    return request.promise;
  });
  const first = catalogue.load();
  const second = catalogue.load();
  requests[1].resolve(response([], 2));
  assert.equal(await second, true);
  requests[0].resolve(response([], 99));
  assert.equal(await first, false);
  assert.equal(elements["#status"].textContent, "Series under R");
});
