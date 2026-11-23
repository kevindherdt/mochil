// features/editor/screens/EditorScreen.tsx — the metadata editor, modelled on the legacy Calibre-style one.
//
// Calibre's editor is a spreadsheet over the library: pick columns, sort by any of them, select many rows and set one
// field across all of them, then inspect a single book's every field in a details pane underneath. That shape is kept
// here because it is the shape the work has — fixing a wrong series name is a bulk job, fixing a description is not.
//
// Everything the grid asks the server for is server-side (search, filter, sort, paging): the legacy editor searched the
// whole library, and a table that only sorts the 100 rows in front of you is a different, worse tool.
//
// Deliberately included: preview-before-write and undo (an editor that writes metadata must show what it will change),
// and the Calibre ownership guard (title/authors/series/position/ISBN are refused by the server on a Calibre library, so
// they are not offered).
//
// Deliberately not here yet, each a later slice with real endpoints behind it: ISBN lookup, the AI match/ISBN asks,
// online matching, collections, custom columns, transfer/import and the ingest triage screen. Rating is shown but not
// written yet — the server stores it 0–10 while the column reads 0–5 stars, and guessing which one an edit expects is
// exactly the kind of near-miss this screen should not ship.
import { useEffect, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Page, Heading, Text, Button, TextField, Stack, Inline, Async } from "../../../ui";
import {
  FIELD_LABELS,
  applyChanges,
  changeCount,
  editableFieldsFor,
  CALIBRE_OWNED_FIELDS,
  fetchEditorBooks,
  previewChanges,
  setOnBooks,
  undoChanges,
  valueOf,
  yearOf,
  type EditorBook,
  type EditorChange,
  type EditorChanges,
  type EditorField,
} from "../api/editor";

interface LibraryOption {
  id: string;
  name: string;
  kind: string;
  /** "filesystem", "calibre", … — decides which fields may be written. */
  sourceType: string;
}

const PUBLICATION_KINDS = ["books", "comics", "manga", "mixed"];
const PAGE_SIZE = 100;

interface Column {
  field: EditorField;
  label: string;
  width: string;
  /** Optional columns start hidden, like Calibre's default view. */
  optional?: boolean;
}

const COLUMNS: Column[] = [
  { field: "title", label: "Title", width: "minmax(200px, 2fr)" },
  { field: "authors", label: "Authors", width: "minmax(150px, 1.4fr)" },
  { field: "series", label: "Series", width: "minmax(130px, 1.2fr)" },
  { field: "series_index", label: "#", width: "52px" },
  { field: "published", label: "Year", width: "64px" },
  { field: "publisher", label: "Publisher", width: "minmax(110px, 1fr)" },
  { field: "tags", label: "Tags", width: "minmax(120px, 1fr)", optional: true },
  { field: "language", label: "Language", width: "80px", optional: true },
  { field: "identifiers", label: "Identifiers", width: "minmax(120px, 1fr)", optional: true },
];

const FILTERS = [
  { value: "", label: "All books" },
  { value: "edited", label: "Edited" },
  { value: "issues", label: "Issues" },
];

export function EditorScreen() {
  const libraries = useQuery({
    queryKey: ["editor", "libraries"],
    queryFn: async (): Promise<LibraryOption[]> => {
      const [settings, response] = await Promise.all([
        fetch("/api/settings", { credentials: "include" }).then((result) => result.json()),
        fetch("/api/libraries", { credentials: "include" }),
      ]);
      if (!response.ok) throw new Error("The libraries could not be loaded.");
      // Settings carries the authoritative source type; /api/libraries does not expose it.
      const sourceTypes = new Map<string, string>(
        ((settings as { libraries?: { id?: string; source?: { type?: string } }[] }).libraries ?? []).map((entry) => [
          entry.id ?? "",
          entry.source?.type ?? "filesystem",
        ]),
      );
      const body = (await response.json()) as { libraries?: Omit<LibraryOption, "sourceType">[] } | Omit<LibraryOption, "sourceType">[];
      const list = Array.isArray(body) ? body : (body.libraries ?? []);
      return list
        .filter((library) => PUBLICATION_KINDS.includes(library.kind))
        .map((library) => ({ ...library, sourceType: sourceTypes.get(library.id) ?? "filesystem" }));
    },
    staleTime: 5 * 60_000,
  });

  // Derived, not stored: the first publication library is the default until someone picks another.
  const [chosenLibrary, setChosenLibrary] = useState<string | undefined>(undefined);
  const libraryId = chosenLibrary ?? libraries.data?.[0]?.id;

  const [search, setSearch] = useState("");
  const [appliedSearch, setAppliedSearch] = useState("");
  const [filter, setFilter] = useState("");
  const [sort, setSort] = useState<EditorField>("title");
  const [dir, setDir] = useState<"asc" | "desc">("asc");
  const [offset, setOffset] = useState(0);
  const [optional, setOptional] = useState<EditorField[]>([]);
  const [showColumns, setShowColumns] = useState(false);
  const [selected, setSelected] = useState<string[]>([]);
  const [focusId, setFocusId] = useState<string | undefined>(undefined);
  const [bulkField, setBulkField] = useState<EditorField>("series");
  const [bulkValue, setBulkValue] = useState("");
  const [changes, setChanges] = useState<EditorChanges>({});
  const [editing, setEditing] = useState<{ book: string; field: EditorField } | undefined>(undefined);
  const [draft, setDraft] = useState("");
  const [preview, setPreview] = useState<EditorChange[] | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | undefined>(undefined);
  const [undoToken, setUndoToken] = useState<string | undefined>(undefined);

  // Typing in the search box should not fire a request per keystroke; the server searches the whole library.
  useEffect(() => {
    const timer = setTimeout(() => {
      setAppliedSearch(search.trim());
      setOffset(0);
    }, 300);
    return () => clearTimeout(timer);
  }, [search]);

  const page = useQuery({
    queryKey: ["editor", "books", libraryId, appliedSearch, filter, sort, dir, offset],
    queryFn: () =>
      fetchEditorBooks({
        library: libraryId as string,
        q: appliedSearch,
        filter,
        sort,
        dir,
        offset,
        limit: PAGE_SIZE,
      }),
    enabled: libraryId !== undefined,
    staleTime: 15_000,
  });

  const books = useMemo(() => page.data?.items ?? [], [page.data]);
  const columns = useMemo(() => COLUMNS.filter((column) => !column.optional || optional.includes(column.field)), [optional]);
  const focus = useMemo(() => books.find((book) => book.id === focusId) ?? books[0], [books, focusId]);

  const chosen = libraries.data?.find((library) => library.id === libraryId);
  const editable = editableFieldsFor(chosen?.sourceType ?? "filesystem");
  const calibreOwned = chosen?.sourceType === "calibre";
  const pending = changeCount(changes);

  function currentValue(book: EditorBook, field: EditorField): string {
    return changes[book.id]?.[field] ?? valueOf(book, field);
  }

  function write(book: EditorBook, field: EditorField, next: string) {
    setChanges((current) => {
      const forBook = { ...(current[book.id] ?? {}) };
      if (valueOf(book, field) === next) delete forBook[field];
      else forBook[field] = next;
      const nextChanges = { ...current };
      if (Object.keys(forBook).length === 0) delete nextChanges[book.id];
      else nextChanges[book.id] = forBook;
      return nextChanges;
    });
  }

  function startEditing(book: EditorBook, field: EditorField) {
    setFocusId(book.id);
    setEditing({ book: book.id, field });
    setDraft(currentValue(book, field));
  }

  function commitCell() {
    if (editing === undefined) return;
    const book = books.find((row) => row.id === editing.book);
    if (book !== undefined) write(book, editing.field, draft);
    setEditing(undefined);
  }

  function toggleSort(field: EditorField) {
    if (sort === field) setDir(dir === "asc" ? "desc" : "asc");
    else {
      setSort(field);
      setDir("asc");
    }
    setOffset(0);
  }

  function toggleSelected(book: EditorBook) {
    setSelected((current) => (current.includes(book.id) ? current.filter((id) => id !== book.id) : [...current, book.id]));
  }

  async function review() {
    if (libraryId === undefined) return;
    setBusy(true);
    setMessage(undefined);
    try {
      setPreview(await previewChanges(libraryId, changes));
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Those changes could not be checked.");
    } finally {
      setBusy(false);
    }
  }

  async function apply() {
    if (libraryId === undefined) return;
    setBusy(true);
    setMessage(undefined);
    try {
      const result = await applyChanges(libraryId, changes);
      setPreview(undefined);
      setChanges({});
      setSelected([]);
      setUndoToken(result.undo);
      setMessage(`Saved ${result.changed} ${result.changed === 1 ? "change" : "changes"}.`);
      await page.refetch();
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Those changes could not be saved.");
    } finally {
      setBusy(false);
    }
  }

  async function undo() {
    if (libraryId === undefined || undoToken === undefined) return;
    setBusy(true);
    try {
      await undoChanges(libraryId, undoToken);
      setUndoToken(undefined);
      setMessage("Undone.");
      await page.refetch();
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "That undo could not be applied.");
    } finally {
      setBusy(false);
    }
  }

  const template = `24px ${columns.map((column) => column.width).join(" ")}`;

  return (
    <Page>
      <Stack gap={16}>
        <Stack gap={4}>
          <Heading size="22">Metadata editor</Heading>
          <Text size="13" muted>
            The library as a spreadsheet. Search and sort the whole library, change a field on one book or on every
            selected book, and review the changes before anything is written.
          </Text>
        </Stack>

        <Async query={libraries}>
          {(options) =>
            options.length === 0 ? (
              <Text muted>No book libraries yet — add a folder of books first.</Text>
            ) : (
              <div style={{ display: "flex", flexWrap: "wrap", gap: "var(--space-8)" }}>
                {options.map((library) => {
                  const active = library.id === libraryId;
                  return (
                    <button
                      key={library.id}
                      type="button"
                      onClick={() => {
                        setChosenLibrary(library.id);
                        setOffset(0);
                        setSelected([]);
                        setFocusId(undefined);
                        setChanges({});
                        setMessage(undefined);
                        setUndoToken(undefined);
                      }}
                      style={{
                        padding: "6px 12px",
                        borderRadius: "var(--radius-pill)",
                        border: active ? "1px solid transparent" : "1px solid var(--color-line)",
                        background: active ? "var(--color-accent)" : "var(--color-surface)",
                        color: active ? "var(--color-accent-ink)" : "var(--color-text)",
                        font: "inherit",
                        fontSize: "var(--font-size-12)",
                        cursor: "pointer",
                      }}
                    >
                      {library.name}
                    </button>
                  );
                })}
              </div>
            )
          }
        </Async>

        <Inline gap={12} align="end">
          <div style={{ flex: "1 1 260px", minWidth: 0 }}>
            <TextField
              label="Search the library"
              placeholder="title, author, series, ISBN…"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
          </div>
          <div style={{ display: "flex", gap: "var(--space-8)", flexWrap: "wrap" }}>
            {FILTERS.map((entry) => {
              const active = filter === entry.value;
              return (
                <button
                  key={entry.label}
                  type="button"
                  onClick={() => {
                    setFilter(entry.value);
                    setOffset(0);
                  }}
                  style={{
                    padding: "6px 12px",
                    borderRadius: "var(--radius-pill)",
                    border: active ? "1px solid transparent" : "1px solid var(--color-line)",
                    background: active ? "var(--color-accent)" : "transparent",
                    color: active ? "var(--color-accent-ink)" : "var(--color-text)",
                    font: "inherit",
                    fontSize: "var(--font-size-11)",
                    cursor: "pointer",
                  }}
                >
                  {entry.label}
                </button>
              );
            })}
            <Button variant="secondary" onClick={() => setShowColumns(!showColumns)}>
              Columns
            </Button>
          </div>
        </Inline>

        {showColumns && (
          <Inline gap={12} wrap>
            {COLUMNS.filter((column) => column.optional).map((column) => (
              <label key={column.field} style={{ display: "flex", gap: "var(--space-8)", alignItems: "center", fontSize: "var(--font-size-12)" }}>
                <input
                  type="checkbox"
                  checked={optional.includes(column.field)}
                  onChange={() =>
                    setOptional((current) =>
                      current.includes(column.field)
                        ? current.filter((field) => field !== column.field)
                        : [...current, column.field],
                    )
                  }
                />
                {column.label}
              </label>
            ))}
          </Inline>
        )}

        {calibreOwned && (
          <Text size="12" muted>
            This library is managed by Calibre, so {CALIBRE_OWNED_FIELDS.map((field) => FIELD_LABELS[field].toLowerCase()).join(", ")}{" "}
            are read-only here — Calibre would overwrite them on its next save.
          </Text>
        )}

        {message !== undefined && (
          <Inline gap={12} align="center">
            <Text size="13">{message}</Text>
            {undoToken !== undefined && (
              <Button variant="secondary" onClick={() => void undo()} disabled={busy}>
                Undo
              </Button>
            )}
          </Inline>
        )}

        {selected.length > 0 && (
          <Inline gap={8} align="end" wrap>
            <Text size="12">{selected.length} selected</Text>
            <select
              value={bulkField}
              onChange={(event) => setBulkField(event.target.value as EditorField)}
              style={{ padding: "6px 8px", borderRadius: "var(--radius-8)", border: "1px solid var(--color-line)", background: "var(--color-surface)", color: "var(--color-text)", font: "inherit", fontSize: "var(--font-size-12)" }}
            >
              {editable.map((field) => (
                <option key={field} value={field}>
                  {FIELD_LABELS[field]}
                </option>
              ))}
            </select>
            <div style={{ flex: "1 1 200px" }}>
              <TextField label="New value for the selected books" value={bulkValue} onChange={(event) => setBulkValue(event.target.value)} />
            </div>
            <Button
              variant="secondary"
              disabled={busy || !editable.includes(bulkField)}
              onClick={() => {
                setChanges((current) => setOnBooks(current, selected, bulkField, bulkValue));
                setBulkValue("");
              }}
            >
              Set on {selected.length}
            </Button>
            <Button variant="secondary" onClick={() => setSelected([])}>
              Clear selection
            </Button>
          </Inline>
        )}

        {libraryId !== undefined && (
          <Async query={page}>
            {(data) => (
              <Stack gap={12}>
                <div style={{ overflowX: "auto" }}>
                  <div style={{ display: "grid", gridTemplateColumns: template, gap: "var(--space-6)", minWidth: 760 }}>
                    <input
                      type="checkbox"
                      aria-label="Select every book on this page"
                      checked={books.length > 0 && selected.length >= books.length}
                      onChange={() => setSelected(selected.length >= books.length ? [] : books.map((book) => book.id))}
                    />
                    {columns.map((column) => (
                      <button
                        key={column.field}
                        type="button"
                        onClick={() => toggleSort(column.field)}
                        style={{
                          all: "unset",
                          cursor: "pointer",
                          fontSize: "var(--font-size-11)",
                          color: sort === column.field ? "var(--color-accent)" : "var(--color-text-muted, inherit)",
                          padding: "4px 6px",
                          textAlign: "left",
                        }}
                      >
                        {column.label}
                        {sort === column.field ? (dir === "asc" ? " ↑" : " ↓") : ""}
                      </button>
                    ))}
                    {books.map((book) => (
                      <Row
                        key={book.id}
                        book={book}
                        columns={columns}
                        editing={editing}
                        draft={draft}
                        onDraft={setDraft}
                        onStart={startEditing}
                        onCommit={commitCell}
                        onCancel={() => setEditing(undefined)}
                        value={currentValue}
                        pendingFor={changes[book.id] ?? {}}
                        editable={editable}
                        selected={selected.includes(book.id)}
                        onSelect={() => toggleSelected(book)}
                        focused={focus?.id === book.id}
                      />
                    ))}
                  </div>
                </div>

                <Inline gap={8} align="center" wrap>
                  <Button variant="secondary" disabled={offset === 0 || busy} onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}>
                    Previous
                  </Button>
                  <Button
                    variant="secondary"
                    disabled={offset + PAGE_SIZE >= data.total || busy}
                    onClick={() => setOffset(offset + PAGE_SIZE)}
                  >
                    Next
                  </Button>
                  <Text size="11" muted>
                    {data.total === 0
                      ? "No books match"
                      : `${offset + 1}–${Math.min(offset + PAGE_SIZE, data.total)} of ${data.total}${appliedSearch === "" && filter === "" ? ` · ${data.libraryTotal} in the library` : ""}`}
                  </Text>
                  <div style={{ flex: 1 }} />
                  <Text size="11" muted>
                    {pending === 0 ? "No pending changes" : `${pending} pending`}
                  </Text>
                  <Button variant="primary" disabled={pending === 0 || busy} onClick={() => void review()}>
                    Review changes
                  </Button>
                </Inline>

                {preview !== undefined && (
                  <div style={{ border: "1px solid var(--color-line)", borderRadius: "var(--radius-12)", padding: "var(--space-16)", background: "var(--color-surface)" }}>
                    <Stack gap={8}>
                      <Heading size="16">{preview.length === 0 ? "Nothing would change" : `${preview.length} changes`}</Heading>
                      <div style={{ maxHeight: 280, overflowY: "auto" }}>
                        <Stack gap={4}>
                          {preview.map((change, index) => (
                            <div key={`${change.book}-${change.field}-${index}`} style={{ display: "flex", gap: "var(--space-8)", flexWrap: "wrap", fontSize: "var(--font-size-12)" }}>
                              <Text size="12">{change.title}</Text>
                              <Text size="11" muted>
                                {FIELD_LABELS[change.field as EditorField] ?? change.field}
                              </Text>
                              <Text size="12">{change.from === "" ? "(empty)" : change.from}</Text>
                              <Text size="11" muted>
                                →
                              </Text>
                              <Text size="12">{change.to === "" ? "(empty)" : change.to}</Text>
                            </div>
                          ))}
                        </Stack>
                      </div>
                      <Inline gap={8}>
                        <Button variant="primary" disabled={preview.length === 0 || busy} onClick={() => void apply()}>
                          Apply
                        </Button>
                        <Button variant="secondary" disabled={busy} onClick={() => setPreview(undefined)}>
                          Cancel
                        </Button>
                      </Inline>
                    </Stack>
                  </div>
                )}

                {focus !== undefined && (
                  <div style={{ borderTop: "1px solid var(--color-line)", paddingTop: "var(--space-16)" }}>
                    <Stack gap={12}>
                      <Inline gap={8} align="center" wrap>
                        <Heading size="16">{focus.title}</Heading>
                        {focus.edited && (
                          <Text size="11" muted>
                            edited
                          </Text>
                        )}
                        <div style={{ flex: 1 }} />
                        <Text size="11" muted>
                          {[focus.format, focus.path].filter((part) => part !== "").join(" · ")}
                        </Text>
                      </Inline>
                      <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(240px, 1fr))", gap: "var(--space-12)" }}>
                        {(["title", "authors", "series", "series_index", "published", "publisher", "language", "tags", "identifiers", "title_sort", "author_sort"] as EditorField[]).map((field) => {
                          const locked = !editable.includes(field);
                          return (
                            <label key={field} style={{ display: "block" }}>
                              <Text size="11" muted>
                                {FIELD_LABELS[field]}
                                {locked ? " · Calibre's" : ""}
                              </Text>
                              <input
                                value={currentValue(focus, field)}
                                disabled={locked}
                                onChange={(event) => write(focus, field, event.target.value)}
                                style={{
                                  width: "100%",
                                  boxSizing: "border-box",
                                  padding: "6px 8px",
                                  border: "1px solid var(--color-line)",
                                  borderRadius: "var(--radius-8)",
                                  background: locked ? "transparent" : "var(--color-bg)",
                                  color: "var(--color-text)",
                                  font: "inherit",
                                  fontSize: "var(--font-size-12)",
                                  opacity: locked ? 0.6 : 1,
                                }}
                              />
                            </label>
                          );
                        })}
                        <label style={{ display: "block", gridColumn: "1 / -1" }}>
                          <Text size="11" muted>
                            Description
                          </Text>
                          <textarea
                            value={currentValue(focus, "description")}
                            disabled={!editable.includes("description")}
                            onChange={(event) => write(focus, "description", event.target.value)}
                            rows={4}
                            style={{
                              width: "100%",
                              boxSizing: "border-box",
                              padding: "8px",
                              border: "1px solid var(--color-line)",
                              borderRadius: "var(--radius-8)",
                              background: "var(--color-bg)",
                              color: "var(--color-text)",
                              font: "inherit",
                              fontSize: "var(--font-size-12)",
                              resize: "vertical",
                            }}
                          />
                        </label>
                      </div>
                      <Text size="11" muted>
                        {[
                          focus.rating > 0 ? `rated ${focus.rating / 2} of 5` : "unrated",
                          focus.issues.length > 0 ? `${focus.issues.length} issue${focus.issues.length === 1 ? "" : "s"}: ${focus.issues.join(", ")}` : "no issues",
                          `published ${yearOf(focus.published) || "unknown"}`,
                        ].join(" · ")}
                      </Text>
                    </Stack>
                  </div>
                )}
              </Stack>
            )}
          </Async>
        )}
      </Stack>
    </Page>
  );
}

function Row({
  book,
  columns,
  editing,
  draft,
  onDraft,
  onStart,
  onCommit,
  onCancel,
  value,
  pendingFor,
  editable,
  selected,
  onSelect,
  focused,
}: {
  book: EditorBook;
  columns: Column[];
  editing: { book: string; field: EditorField } | undefined;
  draft: string;
  onDraft: (value: string) => void;
  onStart: (book: EditorBook, field: EditorField) => void;
  onCommit: () => void;
  onCancel: () => void;
  value: (book: EditorBook, field: EditorField) => string;
  pendingFor: Partial<Record<EditorField, string>>;
  editable: readonly EditorField[];
  selected: boolean;
  onSelect: () => void;
  focused: boolean;
}) {
  return (
    <>
      <input type="checkbox" aria-label={`Select ${book.title}`} checked={selected} onChange={onSelect} />
      {columns.map((column) => {
        const isEditing = editing?.book === book.id && editing.field === column.field;
        const pending = pendingFor[column.field] !== undefined;
        const locked = !editable.includes(column.field);
        const shown = value(book, column.field);
        return (
          <div key={column.field} style={{ minWidth: 0 }}>
            {isEditing ? (
              <input
                autoFocus
                value={draft}
                onChange={(event) => onDraft(event.target.value)}
                onBlur={onCommit}
                onKeyDown={(event) => {
                  if (event.key === "Enter") onCommit();
                  if (event.key === "Escape") onCancel();
                }}
                style={{
                  width: "100%",
                  boxSizing: "border-box",
                  padding: "5px 7px",
                  border: "1px solid var(--color-accent)",
                  borderRadius: "var(--radius-8)",
                  background: "var(--color-bg)",
                  color: "var(--color-text)",
                  font: "inherit",
                  fontSize: "var(--font-size-12)",
                }}
              />
            ) : (
              <button
                type="button"
                disabled={locked}
                onClick={() => onStart(book, column.field)}
                style={{
                  all: "unset",
                  cursor: locked ? "default" : "text",
                  display: "block",
                  width: "100%",
                  padding: "5px 7px",
                  borderRadius: "var(--radius-8)",
                  fontSize: "var(--font-size-12)",
                  color: pending ? "var(--color-accent)" : "var(--color-text)",
                  background: pending
                    ? "color-mix(in srgb, var(--color-accent) 14%, transparent)"
                    : focused
                      ? "color-mix(in srgb, var(--color-text) 6%, transparent)"
                      : "transparent",
                  opacity: locked ? 0.65 : 1,
                  overflow: "hidden",
                  textOverflow: "ellipsis",
                  whiteSpace: "nowrap",
                }}
                title={shown}
              >
                {shown === "" ? "—" : shown}
              </button>
            )}
          </div>
        );
      })}
    </>
  );
}
