// features/import/screens/ImportScreen.tsx — the drop folder's contents, for a person to read and correct before anything
// moves.
//
// Slice two of the Import port: the list, the filters, the naming choice, and the four fields a person can correct —
// title, author, series and volume — with the server recomputing what each book will be called. Copying is still absent and
// the screen says so: nothing here moves a file.
import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { FilterChips } from "../../../ui/FilterChips";
import { Page } from "../../../ui/Page";
import { Stack } from "../../../ui/Stack";
import { Inline } from "../../../ui/Inline";
import { Heading, Text } from "../../../ui/Text";
import { Card } from "../../../ui/Card";
import { Button } from "../../../ui/Button";
import { TextField } from "../../../ui/TextField";
import { EmptyState } from "../../../ui/EmptyState";
import { DataTable, type DataTableCell } from "../../../ui/DataTable";
import { Async } from "../../../ui/Async";
import {
  IMPORT_FILTERS,
  STATUS_TEXT,
  editFromRow,
  fetchImportLibraries,
  fetchImportNames,
  fetchImportPage,
  type ImportEdit,
  type ImportPage,
  type ImportRow,
} from "../api/import";

const NAMINGS = [
  { id: "default", label: "Author / Series / Title" },
  { id: "folder", label: "Keep the folder's own names" },
];

export function ImportScreen() {
  const [filter, setFilter] = useState("fresh");
  const [naming, setNaming] = useState("default");
  const [edits, setEdits] = useState<Record<string, ImportEdit>>({});
  const [editing, setEditing] = useState<string | undefined>(undefined);

  const libraries = useQuery({ queryKey: ["import", "libraries"], queryFn: fetchImportLibraries });
  // Default to Light Novels when it exists, as the legacy page did, so the shelf a reader is most likely importing into
  // is the one already chosen.
  const library = useMemo(() => {
    const rows = libraries.data ?? [];
    return (rows.find((entry) => entry.id === "light-novels") ?? rows[0])?.id ?? "";
  }, [libraries.data]);

  const page = useQuery({
    queryKey: ["import", "page", library, naming, filter],
    queryFn: () => fetchImportPage({ library, naming, filter }),
    enabled: Boolean(library),
  });

  const rows = page.data?.items ?? [];
  const editOf = (row: ImportRow) => edits[row.source_path] ?? editFromRow(row);
  // A signature of the fields as they stand: the naming call is keyed by it, so an edit re-asks the server what that book
  // will be called and nothing else does.
  const signature = rows.map((row) => `${row.source_path}#${JSON.stringify(editOf(row))}`).join("|");

  const targets = useQuery({
    queryKey: ["import", "names", naming, signature],
    queryFn: () => fetchImportNames(naming, rows.map((row) => ({ source: row.source_path, edit: editOf(row) }))),
    enabled: rows.length > 0,
  });

  const editRow = (row: ImportRow, change: Partial<ImportEdit>) =>
    setEdits((current) => ({ ...current, [row.source_path]: { ...editOf(row), ...change } }));
  const resetRow = (source: string) =>
    setEdits((current) => {
      const next = { ...current };
      delete next[source];
      return next;
    });

  const editingRow = rows.find((row) => row.source_path === editing);

  return (
    <Page wide>
      <Stack gap={16}>
        <Stack gap={4}>
          <Heading size="26">Import</Heading>
          <Text muted>
            Books sitting in the drop folder, and what Mochil works out each one is. Nothing is copied, moved or renamed
            here.
          </Text>
        </Stack>

        <Async query={libraries}>
          {(shelves) =>
            shelves.length === 0 ? (
              <EmptyState message="Import copies books into a library, and this server has no books, comics, manga or mixed shelf to sort them into." />
            ) : (
              <Stack gap={12}>
                <Inline gap={12} align="center" wrap>
                  <FilterChips
                    items={IMPORT_FILTERS.map((entry) => ({ id: entry.id, label: entry.label }))}
                    activeId={filter}
                    onSelect={setFilter}
                  />
                  <Inline gap={8} align="center">
                    <Text size="12" muted>
                      Names
                    </Text>
                    <select value={naming} onChange={(event) => setNaming(event.target.value)}>
                      {NAMINGS.map((entry) => (
                        <option key={entry.id} value={entry.id}>
                          {entry.label}
                        </option>
                      ))}
                    </select>
                  </Inline>
                </Inline>

                <Async query={page}>
                  {(data) =>
                    !data.enabled ? (
                      <Card>
                        <Stack gap={8}>
                          <Heading size="18" level={3}>
                            No drop folder yet
                          </Heading>
                          <Text muted>
                            Import reads from a folder on the server that you point it at. Until one is set there is
                            nothing to list — and nothing here guesses at a path.
                          </Text>
                        </Stack>
                      </Card>
                    ) : (
                      <Stack gap={12}>
                        <Text muted>
                          Reading <code>{data.incoming_directory}</code>
                          {data.managed_directory ? (
                            <>
                              {" "}
                              · copied books go to <code>{data.managed_directory}</code>
                            </>
                          ) : null}
                        </Text>
                        {data.items.length === 0 ? (
                          <EmptyState message="Everything in the drop folder is already copied." />
                        ) : (
                          <>
                            <Card>
                              <DataTable
                                columns={[
                                  { key: "status", label: "Status" },
                                  { key: "title", label: "Title" },
                                  { key: "authors", label: "Author" },
                                  { key: "series", label: "Series" },
                                  { key: "index", label: "#", align: "end" },
                                  { key: "destination", label: "Will go to" },
                                  { key: "target", label: "Will be saved as" },
                                  { key: "source", label: "From the drop folder" },
                                ]}
                                rows={data.items.map((row) => ({
                                  key: row.source_path,
                                  cells: cellsFor(row, editOf(row), targets.data?.get(row.source_path) ?? "", destinationName(row, data)),
                                }))}
                              />
                            </Card>
                            <Inline gap={8} align="center" wrap>
                              <Text size="12" muted>
                                Correct a book and the name it is saved as follows:
                              </Text>
                              <Inline gap={8} wrap>
                                {data.items.map((row) => (
                                  <Button
                                    key={row.source_path}
                                    variant="secondary"
                                    onClick={() => setEditing(row.source_path)}
                                    title={editOf(row).title || row.source_path}
                                  >
                                    {(editOf(row).title || row.source_path).slice(0, 28)}
                                  </Button>
                                ))}
                              </Inline>
                            </Inline>
                            {editingRow ? (
                              <Card>
                                <Stack gap={12}>
                                  <Heading size="18" level={3}>
                                    {editOf(editingRow).title || editingRow.source_path}
                                  </Heading>
                                  <TextField
                                    label="Title"
                                    value={editOf(editingRow).title}
                                    onChange={(event) => editRow(editingRow, { title: event.target.value })}
                                  />
                                  <TextField
                                    label="Author"
                                    value={editOf(editingRow).authors.join(", ")}
                                    onChange={(event) =>
                                      editRow(editingRow, {
                                        authors: event.target.value
                                          .split(",")
                                          .map((value) => value.trim())
                                          .filter(Boolean),
                                      })
                                    }
                                  />
                                  <Inline gap={12} align="start" wrap>
                                    <TextField
                                      label="Series"
                                      value={editOf(editingRow).series}
                                      onChange={(event) => editRow(editingRow, { series: event.target.value })}
                                    />
                                    <TextField
                                      label="Volume"
                                      inputMode="decimal"
                                      value={editOf(editingRow).seriesIndex ?? ""}
                                      onChange={(event) =>
                                        editRow(editingRow, {
                                          seriesIndex: event.target.value.trim() === "" ? null : Number(event.target.value),
                                        })
                                      }
                                    />
                                  </Inline>
                                  <Text size="12" muted>
                                    Will be saved as{" "}
                                    <code>{targets.data?.get(editingRow.source_path) || "— needs a title"}</code>
                                  </Text>
                                  <Inline gap={8}>
                                    <Button variant="secondary" onClick={() => resetRow(editingRow.source_path)}>
                                      Undo my edits
                                    </Button>
                                    <Button onClick={() => setEditing(undefined)}>Done</Button>
                                  </Inline>
                                </Stack>
                              </Card>
                            ) : null}
                          </>
                        )}
                        <Text muted size="12">
                          {data.items.length} shown. Choosing a library per book and the copy itself come in the next
                          slice; this one is the reading and correcting half, so nothing can move by accident.
                        </Text>
                      </Stack>
                    )
                  }
                </Async>
              </Stack>
            )
          }
        </Async>
      </Stack>
    </Page>
  );
}

function destinationName(row: ImportRow, data: ImportPage) {
  const chosen = data.destinations.find((entry) => entry.id === row.destination);
  if (chosen) return chosen.name;
  return data.managed_library?.name ?? "Not sorted yet";
}

function cellsFor(row: ImportRow, edit: ImportEdit, target: string, destination: string): DataTableCell[] {
  const conflicts = row.proposal?.conflicts ?? [];
  const guessedAuthor = (row.proposal?.evidence ?? []).some(
    (entry) => entry.field === "authors" && entry.confidence === "low",
  );
  const titleChanged = edit.title !== (row.proposal?.title ?? "");
  return [
    {
      text: row.copied ? "Copied" : STATUS_TEXT[row.status] ?? row.status,
      tone: "pill",
      status: row.copied ? "in_library" : row.status,
    },
    {
      text: edit.title || "needs a title",
      ...(!edit.title ? { tone: "warn" as const } : titleChanged ? { tone: "warn" as const, title: "You changed this" } : {}),
      ...(conflicts.length > 0 ? { title: conflicts.join("\n") } : {}),
    },
    {
      text: edit.authors.join(", ") || "—",
      ...(guessedAuthor ? { tone: "warn" as const, title: "Guessed from a folder name" } : {}),
    },
    { text: edit.series || "—" },
    { text: edit.seriesIndex ?? "" },
    { text: destination },
    { text: target || "needs a title", ...(target ? { tone: "muted" as const } : { tone: "warn" as const }) },
    { text: row.source_path, tone: "muted", title: row.source_path },
  ];
}
