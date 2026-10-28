import assert from "node:assert/strict";
import test from "node:test";
import { createHardcoverShelf } from "../static/hardcover-shelf-settings.js";

function fixture({ enabled = true, items = [], search = [] } = {}) {
  const nodes = {};
  const node = (selector) => (nodes[selector] ||= { textContent: "", innerHTML: "", value: "", hidden: false, listeners: {}, addEventListener(type, fn) { this.listeners[type] = fn; } });
  const calls = [];
  const document = { querySelector: (selector) => (selector === "[data-hardcover-shelf]" ? node(selector) : { insertAdjacentHTML() {} }) };
  const requestJSON = async (url, options = {}) => {
    calls.push({ url, options });
    if (url.endsWith("/skipped")) return { data: { enabled, items } };
    if (url.includes("/search")) return { data: search };
    if (url.endsWith("/link")) return { data: { linked: true } };
    throw new Error("unexpected " + url);
  };
  const shelf = createHardcoverShelf({ document, $: node, requestJSON });
  shelf.bind();
  const click = (dataset) => node("#hardcover-shelf-list").listeners.click({ target: { closest: () => ({ dataset }) } });
  return { shelf, node, calls, click };
}

const skipped = [{ library: "light-novels", book: "b1", title: "86--EIGHTY-SIX - Volume 01", authors: ["Asato Asato"] }];

test("the screen stays hidden while the module is off, or for someone who may not see it", async () => {
  const off = fixture({ enabled: false });
  await off.shelf.load();
  assert.equal(off.node("[data-hardcover-shelf]").hidden, true);
  const nodes = {};
  const node = (selector) => (nodes[selector] ||= { textContent: "", innerHTML: "", hidden: false, addEventListener() {} });
  const denied = createHardcoverShelf({
    document: { querySelector: (selector) => (selector === "[data-hardcover-shelf]" ? node(selector) : { insertAdjacentHTML() {} }) },
    $: node,
    requestJSON: async () => { throw new Error("Administrator access is required"); },
  });
  await denied.load();
  assert.equal(node("[data-hardcover-shelf]").hidden, true, "a reader who is not an administrator never sees it");
});

test("skipped books are listed, and a book title is escaped", async () => {
  const { shelf, node } = fixture({ items: [{ library: "b", book: "1", title: "<img src=x onerror=alert(1)>", authors: ["A & B"] }] });
  await shelf.load();
  const html = node("#hardcover-shelf-list").innerHTML;
  assert.equal(node("[data-hardcover-shelf]").hidden, false);
  assert.doesNotMatch(html, /<img/);
  assert.match(html, /&lt;img/);
  assert.match(html, /A &amp; B/);
});

test("an empty list says so", async () => {
  const { shelf, node } = fixture();
  await shelf.load();
  assert.match(node("#hardcover-shelf-list").innerHTML, /Nothing to link/);
});

test("finding a book searches Hardcover by its title, and choosing a result links it and removes it from the list", async () => {
  const { shelf, node, calls, click } = fixture({
    items: skipped,
    search: [{ title: "86--EIGHTY-SIX, Vol. 1", authors: ["Asato Asato"], year: 2019, provider_id: "1234", source_url: "https://hardcover.app/books/86" }],
  });
  await shelf.load();
  node("#hardcover-search-input").value = "86--EIGHTY-SIX - Volume 01"; // what the box shows once drawn: the book's title
  click({ action: "find", library: "light-novels", book: "b1" });
  await new Promise((resolve) => setTimeout(resolve, 5));
  const search = calls.find((c) => c.url.includes("/search"));
  assert.ok(search, "searching starts right away");
  assert.match(decodeURIComponent(search.url), /q=86--EIGHTY-SIX - Volume 01/);
  assert.match(node("#hardcover-shelf-list").innerHTML, /86--EIGHTY-SIX, Vol\. 1/);
  click({ action: "choose", id: "1234" });
  await new Promise((resolve) => setTimeout(resolve, 5));
  const link = calls.find((c) => c.url.endsWith("/link"));
  assert.deepEqual(JSON.parse(link.options.body), { library: "light-novels", book: "b1", provider_id: "1234" });
  assert.match(node("#hardcover-shelf-status").textContent, /Linked/);
  assert.match(node("#hardcover-shelf-list").innerHTML, /Nothing to link/);
});

test("a failed link keeps the book listed and says why", async () => {
  const nodes = {};
  const node = (selector) => (nodes[selector] ||= { textContent: "", innerHTML: "", value: "", hidden: false, listeners: {}, addEventListener(type, fn) { this.listeners[type] = fn; } });
  const requestJSON = async (url) => {
    if (url.endsWith("/skipped")) return { data: { enabled: true, items: skipped } };
    if (url.includes("/search")) return { data: [{ title: "x", authors: [], provider_id: "9", source_url: "https://hardcover.app/books/x" }] };
    throw new Error("The link could not be saved");
  };
  const shelf = createHardcoverShelf({ document: { querySelector: (s) => (s === "[data-hardcover-shelf]" ? node(s) : { insertAdjacentHTML() {} }) }, $: node, requestJSON });
  shelf.bind();
  await shelf.load();
  const click = (dataset) => node("#hardcover-shelf-list").listeners.click({ target: { closest: () => ({ dataset }) } });
  node("#hardcover-search-input").value = "86";
  click({ action: "find", library: "light-novels", book: "b1" });
  await new Promise((resolve) => setTimeout(resolve, 5));
  click({ action: "choose", id: "9" });
  await new Promise((resolve) => setTimeout(resolve, 5));
  assert.match(node("#hardcover-shelf-status").textContent, /could not be saved/);
  assert.match(node("#hardcover-shelf-list").innerHTML, /86--EIGHTY-SIX - Volume 01/);
});
