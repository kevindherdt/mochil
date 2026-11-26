// features/import/screens/ImportScreen.tsx — the drop folder's contents, for a person to read before anything moves.
//
// Slice one of the Import port: the list, the filters and the two things a row has to say out loud — which library it
// will land in, and what it will be called there. Editing a row, choosing a library per row and the copy itself come
// next; the screen says so rather than pretending to be finished.
import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { FilterChips } from "../../../ui/FilterChips";
import { Page } from "../../../ui/Page";
import { Stack } from "../../../ui/Stack";
import { Inline } from "../../../ui/Inline";
import { Heading, Text } from "../../../ui/Text";
import { Card } from "../../../ui/Card";
import { EmptyState } from "../../../ui/EmptyState";
import { DataTable, type DataTableCell } from "../../../ui/DataTable";
import { Async } from "../../../ui/Async";
import { IMPORT_FILTERS, STATUS_TEXT, fetchImportLibraries, fetchImportPage, type ImportPage, type ImportRow } from "../api/import";

const NAMINGS = [
  { id: "default", label: "Author / Series / Title" },
  { id: "folder", label: "Keep the folder's own names" },
];

export function ImportScreen() {
  const [filter, setFilter] = useState("fresh");
  const [naming, setNaming] = useState("default");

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
          {(rows) =>
            rows.length === 0 ? (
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
                          <Card>
                            <DataTable
                              columns={[
                                { key: "status", label: "Status" },
                                { key: "title", label: "Title" },
                                { key: "authors", label: "Author" },
                                { key: "series", label: "Series" },
                                { key: "index", label: "#", align: "end" },
                                { key: "destination", label: "Will go to" },
                                { key: "source", label: "From the drop folder" },
                              ]}
                              rows={data.items.map((row) => ({ key: row.source_path, cells: rowCells(row, data) }))}
                            />
                          </Card>
                        )}
                        <Text muted size="12">
                          {data.items.length} shown. Editing a row, choosing a library for one book and copying come in
                          the next slice; this one is the reading half, so nothing can move by accident.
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

function destinationName(row: ImportRow, data: { destinations: { id: string; name: string }[]; managed_library?: { id: string; name: string } | null | undefined }) {
  const chosen = data.destinations.find((entry) => entry.id === row.destination);
  if (chosen) return chosen.name;
  return data.managed_library?.name ?? "Not sorted yet";
}

function rowCells(row: ImportRow, data: ImportPage): DataTableCell[] {
  const book = row.proposal;
  const conflicts = book?.conflicts ?? [];
  const guessedAuthor = (book?.evidence ?? []).some((entry) => entry.field === "authors" && entry.confidence === "low");
  const title: DataTableCell = {
    text: book?.title || "needs a title",
    ...(book?.title ? {} : { tone: "warn" as const }),
  };
  return [
    { text: row.copied ? "Copied" : STATUS_TEXT[row.status] ?? row.status, tone: "pill", status: row.copied ? "in_library" : row.status },
    conflicts.length > 0 ? { text: `${title.text} (check)`, tone: "warn", title: conflicts.join("\n") } : title,
    { text: (book?.authors ?? []).join(", ") || "—", ...(guessedAuthor ? { tone: "warn" as const, title: "Guessed from a folder name" } : {}) },
    { text: book?.series || "—" },
    { text: book?.series_index ?? "" },
    { text: destinationName(row, data) },
    { text: row.source_path, tone: "muted", title: row.source_path },
  ];
}
