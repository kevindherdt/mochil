// features/editor/screens/EditorScreen.tsx — the metadata editor: a table of books you can correct in place.
//
// This is the first slice of the editor, and it covers what the editor is actually for: finding a wrong field on many
// books at once and fixing it without opening each book. Deliberately included: the preview-before-write step (a
// metadata editor that writes without showing you what it will change is a footgun), and undo.
//
// Deliberately not here yet, and each has its own slice: the ISBN lookup and the AI "ask" helpers, metadata matching
// against online providers, collections and custom columns, transfer/import, and the ingest triage screen. The server
// endpoints for all of them already exist; none of them are pretended at by a disabled button here.
import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Page, Heading, Text, Button, TextField, Stack, Inline, Async } from "../../../ui";
import {
  editableFieldsFor,
  CALIBRE_OWNED_FIELDS,
  applyChanges,
  changeCount,
  fetchEditorBooks,
  previewChanges,
  undoChanges,
  valueOf,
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

/** Column headings, in the order the table shows them. `#` is the series position, which is one of the fields people
    most often come here to fix. */
const COLUMNS: { field: EditorField; label: string; width: string }[] = [
  { field: "title", label: "Title", width: "minmax(220px, 2fr)" },
  { field: "authors", label: "Authors", width: "minmax(160px, 1.4fr)" },
  { field: "series", label: "Series", width: "minmax(140px, 1.2fr)" },
  { field: "series_index", label: "#", width: "56px" },
  { field: "published", label: "Year", width: "72px" },
  { field: "publisher", label: "Publisher", width: "minmax(120px, 1fr)" },
];

export function EditorScreen() {
  const libraries = useQuery({
    queryKey: ["editor", "libraries"],
    queryFn: async (): Promise<LibraryOption[]> => {
      const response = await fetch("/api/libraries", { credentials: "include" });
      if (!response.ok) throw new Error("The libraries could not be loaded.");
      // Settings carries the authoritative source type; /api/libraries does not expose it.
      const settings = (await fetch("/api/settings", { credentials: "include" }).then((result) => result.json())) as {
        libraries?: { id?: string; source?: { type?: string } }[];
      };
      const sourceTypes = new Map((settings.libraries ?? []).map((entry) => [entry.id ?? "", entry.source?.type ?? "filesystem"]));
      const body = (await response.json()) as { libraries?: Omit<LibraryOption, "sourceType">[] } | Omit<LibraryOption, "sourceType">[];
      const list = Array.isArray(body) ? body : (body.libraries ?? []);
      return list
        .filter((library) => PUBLICATION_KINDS.includes(library.kind))
        .map((library) => ({ ...library, sourceType: sourceTypes.get(library.id) ?? "filesystem" }));
    },
    staleTime: 5 * 60_000,
  });

  // Derived, not stored: the first publication library is the default until someone picks another. Storing it would
  // mean an effect that copies query data into state, which is both a lint error and a source of stale selection.
  const [chosenLibrary, setChosenLibrary] = useState<string | undefined>(undefined);
  const libraryId = chosenLibrary ?? libraries.data?.[0]?.id;
  const [offset, setOffset] = useState(0);
  const [filter, setFilter] = useState("");
  const [changes, setChanges] = useState<EditorChanges>({});
  const [editing, setEditing] = useState<{ book: string; field: EditorField } | undefined>(undefined);
  const [draft, setDraft] = useState("");
  const [preview, setPreview] = useState<EditorChange[] | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | undefined>(undefined);
  const [undoToken, setUndoToken] = useState<string | undefined>(undefined);

  const page = useQuery({
    queryKey: ["editor", "books", libraryId, offset],
    queryFn: () => fetchEditorBooks(libraryId as string, offset, PAGE_SIZE),
    enabled: libraryId !== undefined,
    staleTime: 30_000,
  });

  const rows = useMemo(() => {
    const items = page.data?.items ?? [];
    const needle = filter.trim().toLowerCase();
    if (needle === "") return items;
    return items.filter((book) =>
      [book.title, book.authors.join(" "), book.series, book.publisher, book.identifiers]
        .join(" ")
        .toLowerCase()
        .includes(needle),
    );
  }, [page.data, filter]);

  function currentValue(book: EditorBook, field: EditorField): string {
    return changes[book.id]?.[field] ?? valueOf(book, field);
  }

  function startEditing(book: EditorBook, field: EditorField) {
    setEditing({ book: book.id, field });
    setDraft(currentValue(book, field));
  }

  function commitCell() {
    if (editing === undefined) return;
    const { book, field } = editing;
    const next = draft;
    setEditing(undefined);
    setChanges((current) => {
      const forBook = { ...(current[book] ?? {}) };
      // Typing a value back to what it was clears the pending change instead of saving a no-op.
      const original = page.data?.items.find((row) => row.id === book);
      if (original !== undefined && valueOf(original, field) === next) delete forBook[field];
      else forBook[field] = next;
      const nextChanges = { ...current };
      if (Object.keys(forBook).length === 0) delete nextChanges[book];
      else nextChanges[book] = forBook;
      return nextChanges;
    });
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

  const pending = changeCount(changes);
  // A Calibre library is read-only for the fields Calibre owns; say so instead of accepting edits the server rejects.
  const chosen = libraries.data?.find((library) => library.id === libraryId);
  const editable = editableFieldsFor(chosen?.sourceType ?? "filesystem");
  const calibreOwned = chosen?.sourceType === "calibre";

  return (
    <Page>
      <Stack gap={16}>
        <Stack gap={4}>
          <Heading size="22">Metadata editor</Heading>
          <Text size="13" muted>
            Fix titles, authors, series and years on many books at once. Nothing is written until you review and
            confirm; every save can be undone.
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
          <div style={{ flex: 1, minWidth: 0 }}>
            <TextField label="Filter this page" value={filter} onChange={(event) => setFilter(event.target.value)} />
          </div>
          <Text size="11" muted>
            {page.data === undefined ? "" : `${rows.length} of ${page.data.total} books`}
          </Text>
        </Inline>

        {calibreOwned && (
          <Text size="12" muted>
            This library is managed by Calibre, so {CALIBRE_OWNED_FIELDS.join(", ")} are read-only here — Calibre would
            overwrite them on its next save. Year, publisher and language are Mochil&apos;s to keep.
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

        {libraryId !== undefined && (
          <Async query={page}>
            {() => (
              <Stack gap={12}>
                <div style={{ overflowX: "auto" }}>
                  <div
                    style={{
                      display: "grid",
                      gridTemplateColumns: COLUMNS.map((column) => column.width).join(" "),
                      gap: "var(--space-8)",
                      minWidth: 720,
                    }}
                  >
                    {COLUMNS.map((column) => (
                      <Text key={column.field} size="11" muted>
                        {column.label}
                      </Text>
                    ))}
                    {rows.map((book) => (
                      <Row
                        key={book.id}
                        book={book}
                        editing={editing}
                        draft={draft}
                        onDraft={setDraft}
                        onStart={startEditing}
                        onCommit={commitCell}
                        onCancel={() => setEditing(undefined)}
                        value={currentValue}
                        pendingFor={changes[book.id] ?? {}}
                        editable={editable}
                      />
                    ))}
                  </div>
                </div>

                <Inline gap={8} align="center">
                  <Button
                    variant="secondary"
                    disabled={offset === 0 || busy}
                    onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
                  >
                    Previous
                  </Button>
                  <Button
                    variant="secondary"
                    disabled={page.data === undefined || offset + PAGE_SIZE >= page.data.total || busy}
                    onClick={() => setOffset(offset + PAGE_SIZE)}
                  >
                    Next
                  </Button>
                  <div style={{ flex: 1 }} />
                  <Text size="11" muted>
                    {pending === 0 ? "No pending changes" : `${pending} pending`}
                  </Text>
                  <Button variant="primary" disabled={pending === 0 || busy} onClick={() => void review()}>
                    Review changes
                  </Button>
                </Inline>

                {preview !== undefined && (
                  <div
                    style={{
                      border: "1px solid var(--color-line)",
                      borderRadius: "var(--radius-12)",
                      padding: "var(--space-16)",
                      background: "var(--color-surface)",
                    }}
                  >
                    <Stack gap={8}>
                      <Heading size="16">
                        {preview.length === 0 ? "Nothing would change" : `${preview.length} changes`}
                      </Heading>
                      {preview.map((change, index) => (
                        <div key={`${change.book}-${change.field}-${index}`} style={{ display: "flex", gap: "var(--space-8)", flexWrap: "wrap" }}>
                          <Text size="12">{change.title}</Text>
                          <Text size="11" muted>
                            {change.field}
                          </Text>
                          <Text size="12">{change.from === "" ? "(empty)" : change.from}</Text>
                          <Text size="12" muted>
                            →
                          </Text>
                          <Text size="12">{change.to === "" ? "(empty)" : change.to}</Text>
                        </div>
                      ))}
                      <Inline gap={8}>
                        <Button variant="primary" disabled={preview.length === 0 || busy} onClick={() => void apply()}>
                          Apply
                        </Button>
                        <Button variant="secondary" onClick={() => setPreview(undefined)} disabled={busy}>
                          Cancel
                        </Button>
                      </Inline>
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
  editing,
  draft,
  onDraft,
  onStart,
  onCommit,
  onCancel,
  value,
  pendingFor,
  editable,
}: {
  book: EditorBook;
  editing: { book: string; field: EditorField } | undefined;
  draft: string;
  onDraft: (value: string) => void;
  onStart: (book: EditorBook, field: EditorField) => void;
  onCommit: () => void;
  onCancel: () => void;
  value: (book: EditorBook, field: EditorField) => string;
  pendingFor: Partial<Record<EditorField, string>>;
  editable: readonly EditorField[];
}) {
  return (
    <>
      {COLUMNS.map((column) => {
        const isEditing = editing?.book === book.id && editing.field === column.field;
        const pending = pendingFor[column.field] !== undefined;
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
                  padding: "6px 8px",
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
                disabled={!editable.includes(column.field)}
                onClick={() => onStart(book, column.field)}
                style={{
                  all: "unset",
                  cursor: "text",
                  display: "block",
                  width: "100%",
                  padding: "6px 8px",
                  borderRadius: "var(--radius-8)",
                  fontSize: "var(--font-size-12)",
                  color: pending
                    ? "var(--color-accent)"
                    : editable.includes(column.field)
                      ? "var(--color-text)"
                      : "var(--color-muted, var(--color-text))",
                  opacity: editable.includes(column.field) ? 1 : 0.6,
                  background: pending ? "color-mix(in srgb, var(--color-accent) 14%, transparent)" : "transparent",
                  overflow: "hidden",
                  textOverflow: "ellipsis",
                  whiteSpace: "nowrap",
                }}
                title={value(book, column.field)}
              >
                {value(book, column.field) === "" ? "—" : value(book, column.field)}
              </button>
            )}
          </div>
        );
      })}
    </>
  );
}
