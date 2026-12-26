import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { CopyPanel } from "../../src/features/import/screens/CopyPanel";

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

function mount(entries: Parameters<typeof CopyPanel>[0]["entries"], metadata: Parameters<typeof CopyPanel>[0]["metadata"] = {}) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const onCopied = vi.fn();
  const view = render(
    <QueryClientProvider client={client}>
      <CopyPanel entries={entries} metadata={metadata} onCopied={onCopied} />
    </QueryClientProvider>,
  );
  return { ...view, client, onCopied };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("CopyPanel", () => {
  it("plans only the ready entries from a mixed preview", async () => {
    const calls: { url: string; method: string; body?: unknown }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        const method = init.method ?? "GET";
        const body = init.body === undefined ? undefined : JSON.parse(String(init.body));
        calls.push({ url, method, body });
        if (url.includes("/managed-ingest/preview")) {
          return json({
            ready: false,
            conflicts: 1,
            entries: [
              { source_path: "incoming/a.epub", target_path: "A/a.epub", ready: true, issues: [] },
              {
                source_path: "incoming/b.epub",
                target_path: "B/b.epub",
                ready: false,
                issues: [{ code: "target_exists", message: "that name is taken" }],
              },
            ],
          });
        }
        if (url.includes("/managed-ingest/plan")) {
          return json({ id: "tx-1", state: "planned", entries: [] }, 201);
        }
        if (url.includes("/execute")) {
          return json({ id: "tx-1", state: "copying", entries: [] }, 201);
        }
        return json({ id: "tx-1", state: "copying", entries: [] });
      }),
    );

    mount(
      [
        { source: "incoming/a.epub", target: "A/a.epub" },
        { source: "incoming/b.epub", target: "B/b.epub" },
      ],
    );

    screen.getByRole("button", { name: "Review 2" }).click();
    await screen.findByText("1 ready, 1 with a problem.");
    screen.getByRole("button", { name: "Copy 1 book" }).click();

    await waitFor(() => expect(calls.some((call) => call.url.includes("/managed-ingest/plan"))).toBe(true));
    const plan = calls.find((call) => call.url.includes("/managed-ingest/plan"));
    expect(plan?.body).toEqual({
      entries: [{ source_path: "incoming/a.epub", target_path: "A/a.epub" }],
    });
  });

  it("keeps the post-copy metadata actions after the copyable row list becomes empty", async () => {
    const calls: { url: string; method: string; body?: unknown }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        const method = init.method ?? "GET";
        const body = init.body === undefined ? undefined : JSON.parse(String(init.body));
        calls.push({ url, method, body });
        if (url.includes("/managed-ingest/preview")) {
          return json({
            ready: true,
            conflicts: 0,
            entries: [{ source_path: "incoming/a.epub", target_path: "A/a.epub", ready: true, issues: [] }],
          });
        }
        if (url.includes("/managed-ingest/plan")) {
          return json({ id: "tx-2", state: "planned", entries: [] }, 201);
        }
        if (url.includes("/execute")) {
          return json({ id: "tx-2", state: "copying", entries: [] }, 201);
        }
        if (url.includes("/managed-ingest/sidecars")) {
          return json({ results: [{ target_path: "A/a.epub", sidecar: "A/a.opf", status: "written" }] });
        }
        return json({ id: "tx-2", state: "committed", entries: [] });
      }),
    );

    const metadata = {
      "incoming/a.epub": { title: "Dune", authors: ["Frank Herbert"], series: "Dune", seriesIndex: 1 },
    };
    const view = mount([{ source: "incoming/a.epub", target: "A/a.epub" }], metadata);

    screen.getByRole("button", { name: "Review 1" }).click();
    await screen.findByText("1 ready, 0 with a problem.");
    screen.getByRole("button", { name: "Copy 1 book" }).click();

    const writeButton = await screen.findByRole("button", { name: "Sidecar: write metadata.opf beside the copied books" });
    const embedButton = screen.getByRole("button", { name: "Embed the metadata into the copied EPUBs" });
    expect(writeButton).toBeTruthy();
    expect(embedButton).toBeTruthy();

    // The refetched page no longer has copyable rows, so the screen passes empty entries and metadata.
    view.rerender(
      <QueryClientProvider client={view.client}>
        <CopyPanel entries={[]} metadata={{}} onCopied={view.onCopied} />
      </QueryClientProvider>,
    );
    expect(screen.getByRole("button", { name: "Sidecar: write metadata.opf beside the copied books" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Embed the metadata into the copied EPUBs" })).toBeTruthy();

    screen.getByRole("button", { name: "Sidecar: write metadata.opf beside the copied books" }).click();
    await waitFor(() => expect(calls.some((call) => call.url.includes("/managed-ingest/sidecars"))).toBe(true));
    const sidecar = calls.find((call) => call.url.includes("/managed-ingest/sidecars"));
    expect(sidecar?.body).toEqual({
      entries: [
        {
          target_path: "A/a.epub",
          metadata: { title: "Dune", authors: ["Frank Herbert"], series: "Dune", series_index: 1 },
        },
      ],
    });
  });
});
