// features/editor/EditorTools.tsx — the bulk metadata tools: find first, then use what was found.
//
// Per-book lookups are useless on a library of thousands, so this follows the legacy editor's two stages:
//
//   1. FIND — a background job on the server, scoped to the selection or the whole library. It keeps running if the page
//      closes, it can be stopped, and starting it again continues where a stop left off. Four of them: find ISBNs, find
//      Hardcover matches, and the two AI asks that only decide the cases the plain lookups were unsure about.
//   2. STAGE — put the results into the same pending-edits map a typed cell goes into, which then goes through the normal
//      review → save → undo path. Matches stage one of two ways, chosen beside the button: FILL rewrites only the fields
//      the book has nothing in (year, description, cover, the usable half of a match), REPLACE rewrites what the match
//      disagrees about (title, authors, series, series index, year, description, the hardcover link) — the "(Polish)"
//      left in a title, a series spelled one way here and another on Hardcover. "Stage found ISBNs" only ever touches
//      books without one.
//
// Nothing here writes metadata by itself. A tool that wrote directly would be a tool nobody dares run on 4 800 books.
import { useEffect, useMemo, useState } from "react";
import { Button, FilterChips, Heading, Inline, Stack, Text } from "../../ui";
import {
  isbnFills,
  jobState,
  matchFills,
  matchReplaces,
  startJob,
  stopJob,
  writeMetadataFiles,
  type MetadataFileOutcome,
  type EditorBook,
  type EditorChanges,
  type EditorField,
  type EditorTool as ToolId,
  type JobState,
} from "./api/editor";

export interface HermesAbilities {
  /** A helper model is configured; without one the asks cannot run at all. */
  helper: boolean;
  isbn: boolean;
  match: boolean;
}

interface ToolDefinition {
  id: ToolId;
  label: string;
  hint: string;
  needs?: "isbn" | "match";
}

const TOOLS: ToolDefinition[] = [
  {
    id: "matches",
    label: "Find Hardcover matches",
    hint: "Looks each book up by ISBN, else by title. Slow — about a minute per sixty books — and safe to stop.",
  },
  {
    id: "isbn",
    label: "Find ISBNs",
    hint: "Reads each book for the ISBN printed in it. Nothing changes until you use what it finds.",
  },
  {
    id: "match-ask",
    label: "Ask Hermes about matches",
    hint: "For books the match search was unsure about. She may only pick one of Hardcover's own candidates, and only when confident.",
    needs: "match",
  },
  {
    id: "isbn-ask",
    label: "Ask Hermes about ISBNs",
    hint: "For books where the ISBN search was unsure or found none. She may only pick a number that is really in the book.",
    needs: "isbn",
  },
];

export function EditorTools({
  libraryId,
  books,
  selected,
  editable,
  hermes,
  onStage,
  refetch,
  open,
  pending,
  calibre,
}: {
  libraryId: string;
  books: EditorBook[];
  selected: string[];
  editable: readonly EditorField[];
  hermes: HermesAbilities;
  onStage: (changes: EditorChanges) => void;
  /** How many edits are staged but not saved. Writing files writes what is saved, so this has to be zero first. */
  pending: number;
  /** Calibre owns this library's folders and its own metadata.opf, so writing files there is not offered at all. */
  calibre: boolean;
  /** Owned by the screen: the trigger lives in the toolbar, the panel expands under it. */
  open: boolean;
  /** react-query's refetch — a stable identity, so the polling effect does not restart on every render. */
  refetch: () => Promise<unknown>;
}) {
  const [running, setRunning] = useState<ToolId | undefined>(undefined);
  const [job, setJob] = useState<JobState | undefined>(undefined);
  const [problem, setProblem] = useState<string | undefined>(undefined);
  // What the last job said when it finished. A job can end in under a second, and the progress line only exists while a
  // job is running, so without this the server's own message ("2 already have an ISBN") would never be read.
  const [summary, setSummary] = useState<string | undefined>(undefined);
  // Reading a book that already has an ISBN is a different question — "is the number in the metadata the one printed in
  // the file?" — and it costs a file read per book, so it is asked for rather than assumed.
  const [recheck, setRecheck] = useState(false);
  // Writing metadata.opf beside the books: what makes the work leave Mochil and land in Calibre's import.
  const [embed, setEmbed] = useState(false);
  const [overwriteSidecar, setOverwriteSidecar] = useState(false);
  const [writing, setWriting] = useState(false);
  const [writeOutcome, setWriteOutcome] = useState<MetadataFileOutcome | undefined>(undefined);
  const [writeProblem, setWriteProblem] = useState<string | undefined>(undefined);

  const available = TOOLS.filter((tool) => tool.needs === undefined || (hermes.helper && hermes[tool.needs]));
  const scope = selected.length > 0 ? selected : undefined;
  const scopeBooks = scope === undefined ? books : books.filter((book) => scope.includes(book.id));

  // Two ways to take a match, and the difference is the whole point: filling leaves the books that are already named
  // something alone, replacing is how "The Last Wish (Polish)" becomes "The Last Wish". Both stage into the same
  // pending map, so both get the same per-book diff, apply and undo.
  const [matchMode, setMatchMode] = useState<"fill" | "replace">("fill");
  const fillChanges = useMemo(() => matchFills(scopeBooks, editable), [scopeBooks, editable]);
  const replaceChanges = useMemo(() => matchReplaces(scopeBooks, editable), [scopeBooks, editable]);
  const isbnChanges = useMemo(() => isbnFills(scopeBooks, editable), [scopeBooks, editable]);
  const fillCount = Object.keys(fillChanges).length;
  const replaceCount = Object.keys(replaceChanges).length;
  const isbnCount = Object.keys(isbnChanges).length;
  // A Calibre library keeps its own title, authors and series (the server answers 409 for them), so offering to
  // replace them there would be offering a refusal.
  const canReplace = editable.includes("title");
  const matchChanges = matchMode === "replace" ? replaceChanges : fillChanges;
  const matchCount = matchMode === "replace" ? replaceCount : fillCount;

  // Re-attach to a job that is still running on the server (it survives the page being closed).
  useEffect(() => {
    let cancelled = false;
    void (async () => {
      for (const tool of available) {
        try {
          const state = await jobState(libraryId, tool.id);
          if (!cancelled && (state.status === "running" || state.status === "queued")) {
            setRunning(tool.id);
            setJob(state);
            return;
          }
        } catch {
          // A tool the server does not know about is simply not running.
        }
      }
    })();
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- availability is derived from hermes, not a dependency of attaching
  }, [libraryId]);

  // While a job runs, ask the server where it is, once a second.
  useEffect(() => {
    if (running === undefined) return;
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const tick = async () => {
      let state: JobState | undefined;
      try {
        state = await jobState(libraryId, running);
      } catch {
        state = undefined;
      }
      if (cancelled) return;
      if (state === undefined) {
        timer = setTimeout(tick, 2000);
        return;
      }
      setJob(state);
      if (state.status === "ready" || state.status === "failed" || state.status === "canceled" || state.status === "idle") {
        const label = TOOLS.find((tool) => tool.id === running)?.label ?? "The tool";
        // A stopped job's last message is the book it was in the middle of, which reads like it is still running.
        const stopped = state.status === "canceled";
        setSummary(
          stopped
            ? `Stopped after ${state.current} of ${state.total}. What was found is kept, and starting again carries on.`
            : state.error !== ""
              ? state.error
              : state.message !== ""
                ? state.message
                : `${label} finished.`,
        );
        setRunning(undefined);
        await refetch();
        return;
      }
      timer = setTimeout(tick, 1000);
    };
    timer = setTimeout(tick, 600);
    return () => {
      cancelled = true;
      if (timer !== undefined) clearTimeout(timer);
    };
  }, [running, libraryId, refetch]);

  async function start(tool: ToolId) {
    setProblem(undefined);
    setSummary(undefined);
    try {
      await startJob(libraryId, tool, selected, { recheck: tool === "isbn" && recheck });
      setRunning(tool);
      setJob(undefined);
    } catch (error) {
      setProblem(error instanceof Error ? error.message : "That could not be started.");
    }
  }

  async function stop() {
    if (running === undefined) return;
    try {
      await stopJob(libraryId, running);
    } catch (error) {
      setProblem(error instanceof Error ? error.message : "That could not be stopped.");
    }
  }

  async function writeFiles() {
    setWriteProblem(undefined);
    setWriteOutcome(undefined);
    setWriting(true);
    try {
      setWriteOutcome(await writeMetadataFiles(libraryId, selected, { embed, overwrite: overwriteSidecar }));
    } catch (error) {
      setWriteProblem(error instanceof Error ? error.message : "That could not be written.");
    } finally {
      setWriting(false);
    }
  }

  const scopeLabel = selected.length > 0 ? `${selected.length} selected` : "the whole library";

  // Closed with nothing to report: render nothing at all, rather than an empty row where a panel would be. Hooks are
  // all above this point, so the early return is safe.
  if (!open && running === undefined && problem === undefined && summary === undefined) return null;

  return (
    <Stack gap={8}>
      <Inline gap={8} align="center" wrap>
        {running !== undefined && (
          <Text size="11" muted>
            {TOOLS.find((tool) => tool.id === running)?.label ?? "Working"} · {job?.current ?? 0}
            {job !== undefined && job.total > 0 ? ` of ${job.total}` : ""}
            {job?.message !== undefined && job.message !== "" ? ` · ${job.message}` : ""}
          </Text>
        )}
        {running !== undefined && (
          <Button variant="secondary" onClick={() => void stop()}>
            Stop
          </Button>
        )}
        {running === undefined && summary !== undefined && <Text size="11" muted>{summary}</Text>}
        <div style={{ flex: 1 }} />
        {canReplace && (fillCount > 0 || replaceCount > 0) && (
          <FilterChips
            items={[
              { id: "fill", label: "Fill empty fields" },
              { id: "replace", label: "Replace fields" },
            ]}
            activeId={matchMode}
            onSelect={(id) => setMatchMode(id === "replace" ? "replace" : "fill")}
          />
        )}
        {matchCount > 0 && (
          <Button
            variant="secondary"
            onClick={() => onStage(matchChanges)}
            title={
              matchMode === "replace"
                ? "Rewrite every field the match disagrees with: title, authors, series, series position, year, description and the hardcover link. Names are compared loosely, the year and the blurb exactly. A field the match does not know is left alone. Nothing is written yet — you review the diff first."
                : "Stage the other fields of each match whose title and author agree: year, description, cover where the book has none. Nothing is written yet."
            }
          >
            {matchMode === "replace"
              ? `Stage ${matchCount} replacement${matchCount === 1 ? "" : "s"}`
              : `Stage ${matchCount} confident match${matchCount === 1 ? "" : "es"}`}
          </Button>
        )}
        {matchMode === "replace" && replaceCount === 0 && fillCount > 0 && (
          <Text size="11" muted>
            No match disagrees with a title, author, series, year or blurb.
          </Text>
        )}
        {isbnCount > 0 && (
          <Button variant="secondary" onClick={() => onStage(isbnChanges)} title="Stage the ISBN found inside each book file. Nothing is written yet.">
            Stage {isbnCount} found ISBN{isbnCount === 1 ? "" : "s"}
          </Button>
        )}
      </Inline>

      {open && (
        <div style={{ border: "1px solid var(--color-line)", borderRadius: "var(--radius-12)", padding: "var(--space-16)", background: "var(--color-surface)" }}>
          <Stack gap={12}>
            <Stack gap={4}>
              <Heading size="16">Look things up</Heading>
              <Text size="11" muted>
                These run on the server against {scopeLabel} and keep going if you close this page. Nothing is written
                until you stage the results and save.
              </Text>
            </Stack>
            <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))", gap: "var(--space-8)" }}>
              {available.map((tool) => (
                <button
                  key={tool.id}
                  type="button"
                  disabled={running !== undefined}
                  onClick={() => void start(tool.id)}
                  style={{
                    textAlign: "left",
                    padding: "8px 10px",
                    borderRadius: "var(--radius-10, 10px)",
                    border: "1px solid var(--color-line)",
                    background: running === tool.id ? "color-mix(in srgb, var(--color-accent) 12%, transparent)" : "transparent",
                    color: "var(--color-text)",
                    font: "inherit",
                    opacity: running !== undefined && running !== tool.id ? 0.5 : 1,
                    cursor: running !== undefined ? "default" : "pointer",
                  }}
                >
                  <div style={{ fontSize: "var(--font-size-12)" }}>{tool.label}</div>
                  <div style={{ fontSize: "10px", opacity: 0.6 }}>{tool.hint}</div>
                </button>
              ))}
            </div>
            <label style={{ display: "flex", alignItems: "center", gap: "var(--space-8)", fontSize: "var(--font-size-12)" }}>
              <input type="checkbox" checked={recheck} onChange={(event) => setRecheck(event.target.checked)} />
              <span>
                Also read books that already have an ISBN — the Found ISBN column then says whether it agrees, and
                books whose number differs get an “isbn_differs” badge.
              </span>
            </label>
            {available.length < TOOLS.length && (
              <Text size="11" muted>
                The two “Ask Hermes” tools are hidden because no helper model is configured, or that ability is switched
                off in Settings → Hermes.
              </Text>
            )}
            {problem !== undefined && <div style={{ fontSize: "var(--font-size-12)", color: "var(--color-error)" }}>{problem}</div>}
            {job !== undefined && job.error !== "" && <Text size="12">{job.error}</Text>}

            {/* The other half of "look it up here": making what was found visible to a program that is not Mochil. */}
            <div style={{ borderTop: "1px solid var(--color-line)", paddingTop: "var(--space-12)" }}>
              <Stack gap={8}>
                <Stack gap={4}>
                  <Heading size="16">Write metadata files</Heading>
                  {calibre ? (
                    <Text size="11" muted>
                      This library's folders and its own metadata.opf belong to Calibre, so writing them stays Calibre's
                      job. Use a library Mochil owns for the metadata, and add those folders to Calibre.
                    </Text>
                  ) : (
                    <Text size="11" muted>
                      Writes a metadata.opf beside each selected book, from the saved metadata — Calibre reads it when it
                      adds a folder, so the titles and series fixed here arrive there too. Nothing is written into a
                      library Mochil does not own.
                    </Text>
                  )}
                </Stack>
                {!calibre && (
                  <>
                    <label style={{ display: "flex", alignItems: "center", gap: "var(--space-8)", fontSize: "var(--font-size-12)" }}>
                      <input type="checkbox" checked={embed} onChange={(event) => setEmbed(event.target.checked)} />
                      <span>Write the fields into the EPUB as well, so the file carries them with no sidecar</span>
                    </label>
                    <label style={{ display: "flex", alignItems: "center", gap: "var(--space-8)", fontSize: "var(--font-size-12)" }}>
                      <input
                        type="checkbox"
                        checked={overwriteSidecar}
                        onChange={(event) => setOverwriteSidecar(event.target.checked)}
                      />
                      <span>Replace a metadata.opf that is already beside the book</span>
                    </label>
                    <Inline gap={8} align="center" wrap>
                      <Button
                        variant="secondary"
                        disabled={selected.length === 0 || selected.length > 100 || pending > 0 || writing}
                        onClick={() => void writeFiles()}
                      >
                        {writing ? "Writing…" : `Write metadata for ${selected.length} book${selected.length === 1 ? "" : "s"}`}
                      </Button>
                      {pending > 0 && (
                        <Text size="11" muted>
                          Save the pending changes first — this writes what is saved.
                        </Text>
                      )}
                      {pending === 0 && selected.length === 0 && <Text size="11" muted>Select the books to write.</Text>}
                      {selected.length > 100 && (
                        <Text size="11" muted>
                          Write 100 books at a time.
                        </Text>
                      )}
                    </Inline>
                    {writeProblem !== undefined && (
                      <div style={{ fontSize: "var(--font-size-12)", color: "var(--color-error)" }}>{writeProblem}</div>
                    )}
                    {writeOutcome !== undefined && (
                      <Stack gap={4}>
                        <Text size="11" muted>
                          {writeOutcome.summary.written} written
                          {writeOutcome.summary.exists > 0 ? `, ${writeOutcome.summary.exists} already there` : ""}
                          {writeOutcome.summary.failed > 0 ? `, ${writeOutcome.summary.failed} failed` : ""}
                        </Text>
                        {writeOutcome.results
                          .filter((entry) => entry.status === "failed")
                          .slice(0, 3)
                          .map((entry) => (
                            <Text key={entry.id} size="11" muted>
                              {entry.title}: {entry.message}
                            </Text>
                          ))}
                      </Stack>
                    )}
                  </>
                )}
              </Stack>
            </div>
          </Stack>
        </div>
      )}
    </Stack>
  );
}
