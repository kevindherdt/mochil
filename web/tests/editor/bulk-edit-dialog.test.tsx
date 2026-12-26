// BulkEditDialog moved onto the shared Modal/SelectField/TextField shell; this smoke test still drives the Replace
// operation end to end and asserts the same staged changes the dialog produced before the rewrite.
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { BulkEditDialog } from "../../src/features/editor/BulkEditDialog";
import { replaceInBooks, type EditorBook } from "../../src/features/editor/api/editor";

function book(id: string, title: string, series: string): EditorBook {
  return {
    id,
    title,
    authors: ["Ada Ferreira"],
    series,
    seriesIndex: undefined,
    format: "epub",
    tags: [],
    publisher: "",
    published: "",
    language: "en",
    rating: 0,
    description: "",
    identifiers: "",
    titleSort: title,
    authorSort: "Ferreira, Ada",
    path: `${title}.epub`,
    edited: false,
    issues: [],
    custom: {},
    collections: [],
    progress: 0,
    words: 0,
    pages: 0,
    isbnFound: "",
    isbnNote: "",
    match: undefined,
    matchClear: false,
    matchNote: "",
    hardcover: "",
    hardcoverNote: "",
  };
}

afterEach(cleanup);

describe("BulkEditDialog", () => {
  it("stages Find & replace changes from the shared dialog shell", () => {
    const books = [book("b1", "Salt Harbour", "Harbour Saga"), book("b2", "Harbour Nights", "Other")];
    const onApply = vi.fn();
    const onCancel = vi.fn();
    render(<BulkEditDialog books={books} editable={["title", "series"]} onCancel={onCancel} onApply={onApply} />);

    expect(screen.getByRole("dialog", { name: "Bulk edit 2 books" })).toBeTruthy();
    fireEvent.change(screen.getByLabelText("What to do"), { target: { value: "replace" } });
    fireEvent.change(screen.getByLabelText("In"), { target: { value: "title" } });
    fireEvent.change(screen.getByLabelText("Find"), { target: { value: "Harbour" } });
    fireEvent.change(screen.getByLabelText("Replace with (empty removes it)"), { target: { value: "Port" } });
    fireEvent.click(screen.getByRole("checkbox", { name: /Only at the start/ }));
    fireEvent.click(screen.getByRole("button", { name: "Stage on 2" }));

    expect(onApply).toHaveBeenCalledTimes(1);
    expect(onApply).toHaveBeenCalledWith(
      replaceInBooks(books, "title", "Harbour", "Port", { prefixOnly: true, matchCase: false }),
      false,
    );
    expect(onCancel).not.toHaveBeenCalled();
  });
});
