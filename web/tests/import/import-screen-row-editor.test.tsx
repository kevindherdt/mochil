import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ImportScreen } from "../../src/features/import/screens/ImportScreen";

const json = (body: unknown) =>
  new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("ImportScreen row editor", () => {
  it("resets the author and volume text fields when Undo my edits is pressed", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        if (url === "/api/libraries") {
          return json([{ id: "light-novels", name: "Light Novels", kind: "books", count: 0 }]);
        }
        if (url.startsWith("/api/metadata/editor/import?")) {
          return json({
            enabled: true,
            incoming_directory: "/incoming",
            managed_directory: "/managed",
            managed_library: { id: "light-novels", name: "Light Novels" },
            destinations: [{ id: "light-novels", name: "Light Novels" }],
            items: [
              {
                source_path: "drop/a.epub",
                status: "new",
                proposal: {
                  title: "Dune",
                  authors: ["Frank Herbert"],
                  series: "Dune",
                  series_index: 1,
                  conflicts: [],
                  evidence: [],
                },
                copied: false,
                suggested_target: "Frank Herbert/Dune/Dune.epub",
                destination: "light-novels",
              },
            ],
            scanned: 1,
          });
        }
        if (url === "/api/metadata/editor/import-names") {
          return json({ items: [{ source_path: "drop/a.epub", target: "Someone/Dune/Dune.epub" }] });
        }
        void init;
        return json({});
      }),
    );

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <ImportScreen />
      </QueryClientProvider>,
    );

    const correct = await screen.findByRole("button", { name: "Correct Dune" });
    fireEvent.click(correct);
    const author = screen.getByLabelText("Author") as HTMLInputElement;
    const volume = screen.getByLabelText("Volume") as HTMLInputElement;
    expect(author.value).toBe("Frank Herbert");
    expect(volume.value).toBe("1");

    fireEvent.change(author, { target: { value: "Someone Else" } });
    fireEvent.change(volume, { target: { value: "9" } });
    expect(author.value).toBe("Someone Else");
    expect(volume.value).toBe("9");

    fireEvent.click(screen.getByRole("button", { name: "Undo my edits" }));
    expect((screen.getByLabelText("Author") as HTMLInputElement).value).toBe("Frank Herbert");
    expect((screen.getByLabelText("Volume") as HTMLInputElement).value).toBe("1");
  });
});
