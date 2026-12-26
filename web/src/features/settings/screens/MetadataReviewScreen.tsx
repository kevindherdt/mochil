// features/settings/screens/MetadataReviewScreen.tsx — Settings → Metadata → Review.
//
// Phase 2.8's "metadata review" was the last thing in that line with a real backend and no UI: the server already
// inspects every book and reports what is wrong (`/api/metadata/issues` → `metadata.Report`, internal/metadata/
// inspection.go). Before this, the only way to see that a shelf had 300 books with no author was the legacy page.
//
// What it deliberately does not do: apply fixes itself. The per-book editor lives at
// `/api/metadata/editor/<library>/<book>` and belongs on the book's own screen; this is a triage list — what is
// wrong, how bad, and a way to get to the book. Offering a second edit surface here would duplicate that screen and
// drift from it.
//
// The endpoint is per-library and answers 409 while a shelf's embedded metadata is still hydrating, with a
// Retry-After header. That is a real state, not an error to shout about: it renders as "still loading, try again".
import { useQuery } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import * as z from "zod/mini";
import { Async, DestinationRow, EmptyState, ErrorState, FilterChips, Page, PageTitle, Stack, Text } from "../../../ui";
import { Group, Row } from "../../../ui";
import { request } from "../../../lib/http";
import { HttpError } from "../../../lib/http";
import { useLibraries } from "../../library/useLibraries";

const issueSchema = z.looseObject({
  book_id: z.string(),
  title: z.optional(z.string()),
  authors: z.optional(z.array(z.string())),
  format: z.optional(z.string()),
  code: z.string(),
  reason: z.string(),
  confidence: z.optional(z.string()),
});

const reportSchema = z.looseObject({
  books_inspected: z.number(),
  issue_count: z.number(),
  counts: z.optional(z.record(z.string(), z.number())),
  // The server marshals a nil slice as `null` when a shelf has no issues at all (Go's json.Marshal), which is not
  // the same thing as the field being absent — a bare z.array() rejects it and turned "no issues" into an error.
  issues: z.pipe(
    z.nullable(z.array(issueSchema)),
    z.transform((value) => value ?? []),
  ),
});

type Issue = z.infer<typeof issueSchema>;

export function MetadataReviewScreen() {
  const search = useSearch({ strict: false }) as { lib?: string };
  const navigate = useNavigate();
  const libraries = useLibraries();
  const books = (libraries.data ?? []).filter(
    (library) => library.kind === "books" || library.kind === "manga" || library.kind === "comics" || library.kind === "audiobooks",
  );
  const libraryId = search.lib ?? books[0]?.id;
  const libraryListFailed = libraries.data === undefined && libraries.isError;

  const query = useQuery({
    queryKey: ["metadata", "issues", libraryId],
    queryFn: async () => {
      try {
        const raw = await request<unknown>(`/api/metadata/issues?library=${encodeURIComponent(libraryId as string)}&limit=500`);
        return { kind: "report" as const, report: reportSchema.parse(raw) };
      } catch (error) {
        // 409 is the server saying "this shelf is still loading its embedded metadata" — a wait, not a failure.
        if (error instanceof HttpError && error.status === 409) return { kind: "hydrating" as const };
        throw error;
      }
    },
    enabled: libraryId !== undefined,
    staleTime: 30_000,
  });

  return (
    <Page>
      <Stack gap={24}>
        <Stack gap={8}>
          <PageTitle>Metadata review</PageTitle>
          <Text size="13" muted>
            What the catalogue is missing — titles, authors, series gaps and lookalike editions — as the server sees it.
            Open a book to fix it; this list only triages.
          </Text>
        </Stack>

        {books.length > 1 && (
          <FilterChips
            label="Library"
            items={books.map((library) => ({ id: library.id, label: library.name }))}
            activeId={libraryId}
            onSelect={(id) => void navigate({ to: "/settings/metadata/review", search: { lib: id } })}
          />
        )}

        {libraryListFailed ? (
          <ErrorState onRetry={libraries.refetch} />
        ) : (
          <Async query={query}>
            {(result) => {
              if (result.kind === "hydrating") {
                return (
                  <Group>
                    <Row>
                      <Stack gap={8}>
                        <Text size="14">This shelf is still reading its embedded metadata.</Text>
                        <Text size="13" muted>
                          The inspection will be accurate once it finishes — try again in a minute. Nothing is wrong with
                          the books.
                        </Text>
                      </Stack>
                    </Row>
                  </Group>
                );
              }
              const report = result.report;
              return (
                <Stack gap={16}>
                  {report.issue_count === 0 ? (
                    <EmptyState message={`No issues found in ${report.books_inspected} books.`} />
                  ) : (
                    <>
                      <Text size="13" muted>
                        {`${report.issue_count} issues across ${report.books_inspected} books.`}
                      </Text>
                      <Group>
                        {report.issues.map((issue, index) => (
                          <IssueRow key={`${issue.book_id}-${issue.code}-${index}`} issue={issue} libraryId={libraryId as string} />
                        ))}
                      </Group>
                    </>
                  )}
                </Stack>
              );
            }}
          </Async>
        )}
      </Stack>
    </Page>
  );
}

function IssueRow({ issue, libraryId }: { issue: Issue; libraryId: string }) {
  const meta = [issue.code, issue.format?.toUpperCase(), (issue.authors ?? []).join(", ")]
    .filter((part) => part !== undefined && part !== "")
    .join(" · ");
  const description = [issue.reason, meta].filter((part) => part !== "").join(" · ");
  return (
    <DestinationRow
      to={`/library/book/${encodeURIComponent(libraryId)}/${encodeURIComponent(issue.book_id)}`}
      title={issue.title !== undefined && issue.title !== "" ? issue.title : issue.book_id}
      description={description}
      icon="book"
    />
  );
}
