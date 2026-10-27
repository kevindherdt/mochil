import test from "node:test";
import assert from "node:assert/strict";
import {
  libraryFormHTML,
  mountLibraryFormTemplate,
} from "../static/library-form-template.js";

test("library form template retains every settings contract", () => {
  for (const field of [
    "name",
    "kind",
    "metadata_provider",
    "source.type",
    "source.path",
    "metadata_writes",
    "inference.folder_layout",
    "preferred_formats",
    "page_streaming",
  ]) {
    assert.match(
      libraryFormHTML,
      new RegExp(`data-field="${field.replace(".", "\\.")}"`),
    );
  }
  assert.match(libraryFormHTML, /class="scan-library"/);
  assert.match(libraryFormHTML, /class="remove"/);
  assert.match(libraryFormHTML, /Local folder/);
});

test("library ids are never asked of the user", () => {
  assert.doesNotMatch(libraryFormHTML, /data-field="id"/);
});

test("library form template mounts once", () => {
  const appended = [];
  const document = {
    getElementById: () => appended.find((node) => node.id === "library-form"),
    createElement: () => ({}),
    body: { append: (node) => appended.push(node) },
  };
  mountLibraryFormTemplate(document);
  mountLibraryFormTemplate(document);
  assert.equal(appended.length, 1);
  assert.equal(appended[0].id, "library-form");
  assert.equal(appended[0].innerHTML, libraryFormHTML);
});
