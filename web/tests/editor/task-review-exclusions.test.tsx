import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { EditorTools } from "../../src/features/editor/EditorTools";
import { dismissBooks } from "../../src/features/editor/taskDismissals";
import type { EditorBook, EditorChanges } from "../../src/features/editor/api/editor";

function books(): EditorBook[] {
  return [
    { id: "b1", title: "Dune", authors: ["Frank Herbert"], identifiers: "", isbnFound: "9780441013593", issues: [], tags: [], collections: [], custom: {} },
    { id: "b2", title: "Dune Messiah", authors: ["Frank Herbert"], identifiers: "", isbnFound: "9780593098240", issues: [], tags: [], collections: [], custom: {} },
  ] as unknown as EditorBook[];
}

const json = (body: unknown) =>
  new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });

interface FakeState {
  found: string[];
  dismissed: string[];
}

function server(state: FakeState) {
  const calls: { url: string; method: string; body?: unknown }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init: RequestInit = {}) => {
      const method = init.method ?? "GET";
      const body = init.body === undefined ? undefined : JSON.parse(String(init.body));
      calls.push({ url, method, body });
      if (url.startsWith("/api/metadata/editor/tasks")) {
        const tool = /\/tasks\/([^/]+)\/dismiss/.exec(url)?.[1] ?? "";
        if (method === "POST" && tool !== "") {
          const requested = (body as { books: string[] }).books;
          const next = requested.length === 0 ? state.found : requested;
          state.dismissed = [...new Set([...state.dismissed, ...next])];
          return new Response(null, { status: 204 });
        }
        if (method === "DELETE" && tool !== "") {
          state.dismissed = [];
          return new Response(null, { status: 204 });
        }
        return json({
          tasks: [
            {
              tool: "isbn",
              title: "Find ISBNs",
              state: "finished",
              found: state.found.length,
              dismissed: state.dismissed.length,
              dismissed_books: state.dismissed,
              ran_at: "2026-12-15T10:00:00Z",
            },
          ],
        });
      }
      if (url.startsWith("/api/metadata/editor/isbn")) {
        if (method === "POST") return new Response(null, { status: 202 });
        return json({ status: "idle" });
      }
      return json({ status: "idle" });
    }),
  );
  return { calls };
}

function mount(libraryId: string, onReviewTask = vi.fn<(tool: string, title: string, changes: EditorChanges) => void>()) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <EditorTools
        libraryId={libraryId}
        books={books()}
        selected={[]}
        editable={["identifiers"]}
        hermes={{ helper: false, isbn: false, match: false }}
        onReviewTask={onReviewTask}
        pending={0}
        calibre={false}
        open
        refetch={async () => {}}
      />
    </QueryClientProvider>,
  );
  return { onReviewTask };
}

async function openTasksAndReview(): Promise<() => void> {
  fireEvent.click(screen.getByRole("button", { name: "Tasks" }));
  const review = (await screen.findByRole("button", { name: "Review Find ISBNs" })) as HTMLButtonElement;
  return () => fireEvent.click(review);
}

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("task review exclusions", () => {
  it("Discard rest leaves nothing staged for Review", async () => {
    const fake = server({ found: ["b1", "b2"], dismissed: [] });
    const { onReviewTask } = mount("lib-discard-rest");
    fireEvent.click(screen.getByRole("button", { name: "Tasks" }));
    await screen.findByRole("button", { name: "Review Find ISBNs" });
    expect(screen.getByRole("button", { name: "Review Find ISBNs" }).textContent).toBe("Review 2");
    fireEvent.click(screen.getByRole("button", { name: "Discard the rest of Find ISBNs" }));
    await waitFor(() => expect(fake.calls.some((call) => call.method === "POST")).toBe(true));
    await waitFor(() => {
      const review = screen.getByRole("button", { name: "Review Find ISBNs" }) as HTMLButtonElement;
      expect(review.disabled).toBe(true);
    });
    const review = screen.getByRole("button", { name: "Review Find ISBNs" }) as HTMLButtonElement;
    fireEvent.click(review);
    expect(onReviewTask).not.toHaveBeenCalled();
    // After the refetch the server's ids are the truth, so the transient "*" marker is not left behind.
    expect(localStorage.getItem("mochil-editor-task-dismissed") ?? "").not.toContain('"*"');
  });

  it("discarding one book in the review panel keeps it out of the next Review", async () => {
    server({ found: ["b1", "b2"], dismissed: [] });
    const { onReviewTask } = mount("lib-one-book");
    await dismissBooks("lib-one-book", "isbn", ["b1"]);
    const clickReview = await openTasksAndReview();
    clickReview();
    await waitFor(() => expect(onReviewTask).toHaveBeenCalledTimes(1));
    const changes = onReviewTask.mock.calls[0]?.[2] ?? {};
    expect(changes.b1).toBeUndefined();
    expect(changes.b2).toEqual({ identifiers: "isbn:9780593098240" });
  });

  it("excludes server-held dismissed books even with an empty localStorage", async () => {
    server({ found: ["b1", "b2"], dismissed: ["b1"] });
    const { onReviewTask } = mount("lib-server-only");
    const clickReview = await openTasksAndReview();
    clickReview();
    await waitFor(() => expect(onReviewTask).toHaveBeenCalledTimes(1));
    const changes = onReviewTask.mock.calls[0]?.[2] ?? {};
    expect(changes.b1).toBeUndefined();
    expect(changes.b2).toEqual({ identifiers: "isbn:9780593098240" });
  });

  it("keeps dismissed books excluded after the tool is re-run", async () => {
    const fake = server({ found: ["b1", "b2"], dismissed: ["b1"] });
    const { onReviewTask } = mount("lib-rerun");
    fireEvent.click(screen.getByRole("button", { name: "Tasks" }));
    const rerun = await screen.findByRole("button", { name: "Run Find ISBNs again" });
    fireEvent.click(rerun);
    await waitFor(() =>
      expect(fake.calls.some((call) => call.method === "POST" && call.url.startsWith("/api/metadata/editor/isbn"))).toBe(true),
    );
    const review = (await screen.findByRole("button", { name: "Review Find ISBNs" })) as HTMLButtonElement;
    fireEvent.click(review);
    await waitFor(() => expect(onReviewTask).toHaveBeenCalledTimes(1));
    const changes = onReviewTask.mock.calls[0]?.[2] ?? {};
    expect(changes.b1).toBeUndefined();
    expect(changes.b2).toEqual({ identifiers: "isbn:9780593098240" });
  });

  it("does not turn a fully dismissed tidy review into a whole-library tidy request", async () => {
    const calls: { url: string; method: string; body?: unknown }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        const method = init.method ?? "GET";
        const body = init.body === undefined ? undefined : JSON.parse(String(init.body));
        calls.push({ url, method, body });
        if (url.startsWith("/api/metadata/editor/tasks")) {
          return json({
            tasks: [
              {
                tool: "tidy",
                title: "Clean up titles",
                state: "idle",
                found: 0,
                dismissed: 0,
                dismissed_books: ["b1", "b2"],
                ran_at: "",
              },
            ],
          });
        }
        if (url === "/api/metadata/editor/tidy") {
          return json({ changes: { b1: { title: "Wrong" } }, groups: [], books: 1, unsure: 0 });
        }
        return json({ status: "idle" });
      }),
    );
    const { onReviewTask } = mount("lib-tidy-all-dismissed");
    fireEvent.click(screen.getByRole("button", { name: "Tasks" }));
    const review = (await screen.findByRole("button", { name: "Review Clean up titles" })) as HTMLButtonElement;
    fireEvent.click(review);
    await waitFor(() => expect(onReviewTask).toHaveBeenCalledTimes(1));
    expect(calls.some((call) => call.url === "/api/metadata/editor/tidy")).toBe(false);
    expect(onReviewTask.mock.calls[0]?.[2]).toEqual({});
  });
});
