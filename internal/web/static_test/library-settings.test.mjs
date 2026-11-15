import assert from "node:assert/strict";
import test from "node:test";
import {
  applyLibraryKind,
  defaultPreferredFormats,
  libraryIdFromName,
  newLibrary,
  normalizePreferredFormats,
  shouldShowFirstLibraryHint,
} from "../static/library-settings.js";

test("new libraries receive independent safe publication defaults", () => {
  const first = newLibrary(1);
  const second = newLibrary(2);
  assert.equal(first.id, "new-library-1");
  assert.equal(first.source.type, "filesystem");
  assert.equal(first.source.path, "");
  assert.deepEqual(first.preferred_formats, ["epub", "pdf", "mobi", "azw3"]);
  first.source.path = "/changed";
  first.preferred_formats.push("txt");
  assert.equal(second.source.path, "");
  assert.deepEqual(second.preferred_formats, defaultPreferredFormats("books"));
});

test("preferred formats normalize extensions and discard empty entries", () => {
  assert.deepEqual(normalizePreferredFormats(" .EPUB, pdf, , .CBZ "), [
    "epub",
    "pdf",
    "cbz",
  ]);
  assert.deepEqual(normalizePreferredFormats(""), []);
});

test("kind changes migrate only untouched defaults and enforce compatible storage", () => {
  const manga = newLibrary(1);
  applyLibraryKind(manga, "manga");
  assert.deepEqual(manga.preferred_formats, ["cbz", "pdf", "epub"]);
  assert.equal(manga.inference.folder_layout, "series");

  const documents = newLibrary(2);
  documents.source.type = "calibre";
  documents.preferred_formats = ["custom"];
  applyLibraryKind(documents, "documents");
  assert.equal(documents.source.type, "filesystem");
  assert.deepEqual(documents.preferred_formats, ["custom"]);
});

test("library ids are generated from names and stay unique", () => {
  assert.equal(libraryIdFromName("Light Novels"), "light-novels");
  assert.equal(libraryIdFromName("  Café / Bücher! "), "cafe-bucher");
  assert.equal(libraryIdFromName("日本語"), "library");
  assert.equal(libraryIdFromName("Books", new Set(["books", "books-2"])), "books-3");
  assert.match(libraryIdFromName("x".repeat(200)), /^[a-z0-9][a-z0-9-]{0,62}$/);
});

// The first install should say what to do in plain words, and only when there is nothing yet.
test("the first-library hint shows only while no library exists", () => {
  assert.equal(shouldShowFirstLibraryHint([]), true);
  assert.equal(shouldShowFirstLibraryHint([newLibrary(1)]), false);
  assert.equal(shouldShowFirstLibraryHint(undefined), false);
});
