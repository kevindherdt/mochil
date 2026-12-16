import { afterEach, describe, expect, it, vi } from "vitest";

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

afterEach(() => {
  localStorage.clear();
  vi.unstubAllGlobals();
  vi.resetModules();
  vi.restoreAllMocks();
});

describe("taskDismissals overlapping requests", () => {
  it("rolls back only the books a failed dismissal added, keeping another call's success", async () => {
    const first = deferred<Response>();
    const second = deferred<Response>();
    vi.stubGlobal(
      "fetch",
      vi.fn(async (_url: string, init: RequestInit = {}) => {
        const body = JSON.parse(String(init.body)) as { books: string[] };
        return body.books[0] === "a" ? first.promise : second.promise;
      }),
    );
    const { dismissBooks, dismissedFor } = await import("../../src/features/editor/taskDismissals");

    const failed = dismissBooks("lib", "isbn", ["a"]);
    const succeeded = dismissBooks("lib", "isbn", ["b"]);
    second.resolve(new Response(null, { status: 204 }));
    await succeeded;
    first.reject(new Error("refused"));
    await expect(failed).rejects.toThrow("refused");

    expect(dismissedFor("lib", "isbn")).toEqual(["b"]);
  });

  it("rolls a failed restore back into the current cache instead of a stale snapshot", async () => {
    const restore = deferred<Response>();
    vi.stubGlobal(
      "fetch",
      vi.fn(async (_url: string, init: RequestInit = {}) => {
        if (init.method === "DELETE") return restore.promise;
        return new Response(null, { status: 204 });
      }),
    );
    localStorage.setItem("mochil-editor-task-dismissed", JSON.stringify({ lib: { isbn: ["a"] } }));
    const { dismissBooks, dismissedFor, restoreDismissals } = await import("../../src/features/editor/taskDismissals");

    const rollback = restoreDismissals("lib", "isbn");
    await dismissBooks("lib", "isbn", ["b"]);
    restore.reject(new Error("refused"));
    await expect(rollback).rejects.toThrow("refused");

    expect(dismissedFor("lib", "isbn").sort()).toEqual(["a", "b"]);
  });
});
