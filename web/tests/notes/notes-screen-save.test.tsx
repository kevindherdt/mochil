import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { NotesScreen } from "../../src/features/notes/screens/NotesScreen";

const json = (body: unknown) =>
  new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });

const note = (id: string, path: string, title: string) => ({
  id,
  library_id: "vault",
  path,
  title,
  format: "md",
  size: 1024,
  modified: "2026-11-25T10:00:00Z",
  revision: `list-${id}`,
  text_url: `/text/${id}`,
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("NotesScreen saving", () => {
  it("does not let a slow save of note A clear note B's dirty state or replace its revision", async () => {
    let resolveA: ((response: Response) => void) | undefined;
    const saveA = new Promise<Response>((resolve) => {
      resolveA = resolve;
    });
    const saves: { itemId: string; body: { revision: string; content: string } }[] = [];
    let documentReads = 0;

    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        const method = init.method ?? "GET";
        if (url === "/api/libraries") {
          return json([{ id: "vault", name: "Vault", kind: "vault", count: 2 }]);
        }
        if (url.startsWith("/api/documents?")) {
          documentReads += 1;
          return json([note("a1", "A.md", "A"), note("b2", "B.md", "B")]);
        }
        if (url === "/text/a1") return json({ content: "A text", edit_revision: "rev-A", writable: true });
        if (url === "/text/b2") return json({ content: "B text", edit_revision: "rev-B", writable: true });
        if (method === "PUT") {
          const itemId = url.split("/").pop() ?? "";
          const body = JSON.parse(String(init.body)) as { revision: string; content: string };
          saves.push({ itemId, body });
          if (itemId === "a1") return saveA;
          return json({ revision: "rev-B2" });
        }
        return json({});
      }),
    );

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <NotesScreen />
      </QueryClientProvider>,
    );

    const openA = await screen.findByRole("button", { name: /^A\b/ });
    fireEvent.click(openA);
    await screen.findByRole("button", { name: "Edit note" });
    fireEvent.click(screen.getByRole("button", { name: "Edit note" }));
    fireEvent.change(screen.getByLabelText("Markdown"), { target: { value: "A edited" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(saves.some((save) => save.itemId === "a1")).toBe(true));

    // Move to note B while A's save is still in flight, and type in it.
    fireEvent.click(screen.getByRole("button", { name: "Back" }));
    const openB = await screen.findByRole("button", { name: /^B\b/ });
    fireEvent.click(openB);
    await screen.findByRole("button", { name: "Edit note" });
    fireEvent.click(screen.getByRole("button", { name: "Edit note" }));
    const editorB = screen.getByLabelText("Markdown") as HTMLTextAreaElement;
    expect(editorB.value).toBe("B text");
    fireEvent.change(editorB, { target: { value: "B edited" } });

    // A's save finishes now, while B is the open note.
    const readsBefore = documentReads;
    resolveA?.(json({ revision: "rev-A2" }));
    await waitFor(() => expect(documentReads).toBeGreaterThan(readsBefore));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(screen.getByText(/unsaved changes/)).toBeTruthy();

    // B still has its own revision and is still dirty, so its Save is still offered and carries rev-B.
    const saveB = screen.getByRole("button", { name: "Save" });
    expect(saveB).toBeTruthy();
    fireEvent.click(saveB);
    await waitFor(() => expect(saves.some((save) => save.itemId === "b2")).toBe(true));
    expect(saves.find((save) => save.itemId === "b2")?.body.revision).toBe("rev-B");
  });
});
