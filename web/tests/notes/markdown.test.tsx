// tests/notes/markdown.test.tsx — the note renderer. Two things here are not cosmetic:
//   1. it TERMINATES. The first version shared one module-level /g regex across a recursive inline scan, which
//      hung the tab on a 6 kB note (the outer scan resumed from the inner call's lastIndex). These tests fail
//      loudly — vitest's per-test timeout — if that shape ever comes back.
//   2. it renders Obsidian's own syntax (`![[image.png]]` with a size, `[[Note]]`) instead of leaving it as text,
//      which is the whole reason a plain markdown renderer was not enough for a real vault.
import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { Markdown, type MarkdownContext } from "../../src/features/notes/markdown";
import type { VaultEntry } from "../../src/features/notes/api/vault";

const context = (entries: VaultEntry[] = [], onOpenNote = () => {}): MarkdownContext => ({ noteFolder: "Personal", entries, onOpenNote });

const render = (source: string, ctx: MarkdownContext = context()) => renderToStaticMarkup(<Markdown source={source} context={ctx} />);

describe("Markdown", () => {
  it("renders the basics and terminates on nested emphasis", () => {
    const html = render("# Title\n\nSome **bold with *italic* inside** text.\n\n- one\n- two\n");
    expect(html).toContain("Title");
    expect(html).toContain("<strong>");
    expect(html).toContain("<em>");
    expect(html).toContain("<li");
  });

  it("does not hang on a long note with repeated emphasis", () => {
    // 400 lines of mixed inline syntax: the shape that hung the first cut.
    const source = Array.from({ length: 400 }, (_, index) => `Line ${index} with **bold** and *it* and [[Note]].`).join("\n\n");
    const markup = render(source);
    expect(markup).toContain("Line 399");
  });

  it("drops frontmatter instead of rendering it as prose", () => {
    const html = render("---\ntags: [a, b]\n---\n\nBody text.\n");
    expect(html).toContain("Body text.");
    expect(html).not.toContain("tags:");
  });

  it("resolves an Obsidian image embed, including its size", () => {
    const entries: VaultEntry[] = [
      { id: "1", library_id: "wiki", path: "Personal/photo.png", title: "photo", format: "png", size: 10, modified: "", revision: "r", open_url: "/documents/wiki/1/photo.png" },
    ];
    const html = render("![[photo.png|220]]", context(entries));
    expect(html).toContain('src="/documents/wiki/1/photo.png"');
    expect(html).toContain("width:220px");
  });

  it("resolves a wikilink to a note in the vault and leaves a dangling one visibly dangling", () => {
    const entries: VaultEntry[] = [
      { id: "2", library_id: "wiki", path: "Agent/map.md", title: "map", format: "md", size: 10, modified: "", revision: "r", text_url: "/api/documents/wiki/2/text" },
    ];
    const html = render("[[map]] and [[missing note]]", context(entries));
    expect(html).toContain("<button");
    expect(html).toContain("map");
    expect(html).toContain("No note with that name");
    expect(html).toContain("missing note");
  });

  it("renders task lists as checkboxes", () => {
    const html = render("- [x] done\n- [ ] todo\n");
    expect(html).toContain('type="checkbox"');
    expect(html).toContain("checked");
  });

  // A real vault writes its lists like a person: the sentence wraps, so the item's remaining lines sit on
  // continuation lines. Before this was handled, every wrapped item became its OWN one-item list — the
  // recipe's Bereiding section rendered "1. 1. 1." — and the wrapped remainder came out as a loose paragraph
  // between the items. Both are in this one fixture, which is Kevin's actual note.
  const count = (html: string, needle: string) => html.split(needle).length - 1;

  it("keeps a wrapped numbered recipe in one list, numbered from one", () => {
    const source = [
      "## Bereiding",
      "",
      "1. Verhit een flinke klont boter in een pan en schroei het vlees rondom dicht — best",
      "   in porties, zodat het vlees bakt en niet kookt. Schep het uit de pan en zet even",
      "   opzij.",
      "2. Fruit in dezelfde pan de ui in wat extra boter. Doe er het vlees weer bij en de",
      "   laurier. Kruid met peper en zout.",
      "3. Overgiet met het bier en een scheutje azijn.",
      "",
    ].join("\n");
    const html = render(source);
    expect(count(html, "<ol")).toBe(1);
    expect(count(html, "<li")).toBe(3);
    expect(html).toContain("zet even opzij.");
    expect(html).toContain("Kruid met peper en zout.");
    // No list restarts: one <ol>, no start attribute, and no paragraph wedged between the items.
    expect(html).not.toContain("<ol start=");
    expect(html).not.toMatch(/<\/li><p>/);
  });

  it("numbers from the source when a list does not start at one", () => {
    const html = render("5. five\n6. six\n");
    expect(html).toContain('<ol start="5"');
    expect(count(html, "<li")).toBe(2);
  });

  it("nests an indented list inside its item instead of flattening it", () => {
    const html = render("- Reference\n  - Hermes\n  - Linux\n- Projects\n");
    expect(count(html, "<ul")).toBe(2);
    expect(count(html, "<li")).toBe(4);
    expect(html).toMatch(/<li[^>]*>Reference<ul/);
  });

  it("keeps items separated by a blank line in the same list", () => {
    const html = render("1. one\n\n2. two\n");
    expect(count(html, "<ol")).toBe(1);
    expect(count(html, "<li")).toBe(2);
  });


  it("does not throw on malformed percent escapes in an image path", () => {
    for (const source of ["![photo](50%)", "![photo](%ZZ.png)", "![photo](%E0%A4%A)"]) {
      expect(() => render(source)).not.toThrow();
    }
    expect(render("![photo](%ZZ.png)")).toContain("photo");
  });

  it("keeps safe links as anchors and renders an unsafe scheme as plain text", () => {
    const safe = render("[site](https://example.com) and [local](/notes/a) and [mail](mailto:a@b.test)");
    expect(safe).toContain('href="https://example.com"');
    expect(safe).toContain('href="/notes/a"');
    expect(safe).toContain('href="mailto:a@b.test"');

    const unsafe = render("[click](javascript:alert(1))");
    expect(unsafe).not.toContain('href="javascript:');
    expect(unsafe).toContain("click");
    expect(unsafe).not.toContain("<a");

    expect(render("[x](vbscript:alert(1))")).not.toContain("<a");
    expect(render("[x](data:text/html,hi)")).not.toContain("<a");
  });

  it("rejects a link target that begins with a C0 control character", () => {
    const html = render("[x](\u0001data:text/html,hi)");
    expect(html).not.toContain("<a");
    expect(html).not.toContain("href=");
    expect(html).toContain("x");
  });

  it("keeps a sub-list that starts after a blank line inside its item", () => {
    const html = render("- Reference:\n\n  - Hermes\n  - Linux\n\n- People\n");
    expect(count(html, "<ul")).toBe(2);
    expect(count(html, "<li")).toBe(4);
    expect(html).toMatch(/<li[^>]*>Reference:<ul/);
  });
});
