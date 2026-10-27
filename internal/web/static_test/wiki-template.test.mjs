import assert from "node:assert/strict";
import test from "node:test";
import { mountWiki, wikiHTML } from "../static/wiki-template.js";

test("Wiki template retains navigation, folder, and workspace contracts", () => {
  for (const id of [
    "wiki-view",
    "wiki-export",
    "wiki-new-folder",
    "wiki-new",
    "wiki-search",
    "wiki-trash",
    "wiki-folder-create",
    "wiki-folder-name",
    "wiki-folder-cancel",
    "wiki-folder-status",
    "wiki-pages",
    "wiki-workspace",
  ])
    assert.match(wikiHTML, new RegExp(`id="${id}"`));
  assert.match(wikiHTML, /aria-label="Find a page"/);
  assert.match(wikiHTML, /aria-label="Wiki pages"/);
  assert.match(wikiHTML, /wiki-folder-create" hidden/);
});

test("Wiki mounts once before the library surface", () => {
  const insertions = [];
  let mounted = false;
  const library = {
    insertAdjacentHTML(position, markup) {
      insertions.push({ position, markup });
      mounted = true;
    },
  };
  const document = {
    querySelector(selector) {
      return selector === "#wiki-view" ? (mounted ? {} : null) : library;
    },
  };
  mountWiki(document);
  mountWiki(document);
  assert.deepEqual(insertions, [{ position: "beforebegin", markup: wikiHTML }]);
});
