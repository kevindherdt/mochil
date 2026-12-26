import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { JellyfinSettingsScreen } from "../../src/features/settings/screens/JellyfinSettingsScreen";
import {
  addJellyfinConnection,
  cancelJellyfinQuickConnect,
  fetchJellyfinConnections,
  fetchJellyfinQuickConnectStatus,
  refreshJellyfinConnection,
  removeJellyfinConnection,
  renameJellyfinConnection,
  startJellyfinQuickConnect,
} from "../../src/features/settings/api/jellyfin";

// jsdom has no ResizeObserver; PillRow (the tab picker) only uses it to measure overflow.
if (typeof (globalThis as { ResizeObserver?: unknown }).ResizeObserver === "undefined") {
  class ResizeObserverStub {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
  (globalThis as { ResizeObserver?: unknown }).ResizeObserver = ResizeObserverStub;
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function emptyResponse(status = 204): Response {
  return new Response(null, { status });
}

const connection = (overrides: Record<string, unknown> = {}) => ({
  id: "connection-0000000001",
  name: "Home",
  server_url: "http://jellyfin.local:8096",
  jellyfin_user_name: "Alice",
  status: "connected",
  unsupported_view_count: 0,
  created_at: "2026-12-21T10:00:00Z",
  last_verified_at: "2026-12-21T10:00:00Z",
  ...overrides,
});

function renderScreen(client = new QueryClient({ defaultOptions: { queries: { retry: false } } })) {
  const view = render(
    <QueryClientProvider client={client}>
      <JellyfinSettingsScreen />
    </QueryClientProvider>,
  );
  return { ...view, client };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("jellyfin settings API", () => {
  it("reads summaries and sends the documented request shapes", async () => {
    const calls: { url: string; method: string; body?: unknown }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        const method = init.method ?? "GET";
        const body = init.body === undefined ? undefined : (JSON.parse(String(init.body)) as unknown);
        calls.push({ url, method, body });
        if (url === "/api/jellyfin/connections" && method === "GET") {
          return jsonResponse({ items: [connection()] });
        }
        if (url === "/api/jellyfin/connections" && method === "POST") {
          return jsonResponse(connection({ name: "Den" }), 201);
        }
        if (url === "/api/jellyfin/connections/connection-0000000001" && method === "PATCH") {
          return jsonResponse(connection({ name: "Den" }));
        }
        if (url === "/api/jellyfin/connections/connection-0000000001/refresh" && method === "POST") {
          return jsonResponse(connection());
        }
        if (url === "/api/jellyfin/connections/connection-0000000001" && method === "DELETE") {
          return emptyResponse();
        }
        return new Response("not found", { status: 404 });
      }),
    );

    expect(await fetchJellyfinConnections()).toEqual([connection()]);
    await addJellyfinConnection({ serverUrl: "http://jellyfin.local:8096", username: "alice", password: "secret" });
    await renameJellyfinConnection("connection-0000000001", "Den");
    await refreshJellyfinConnection("connection-0000000001");
    await removeJellyfinConnection("connection-0000000001");

    expect(calls).toEqual([
      { url: "/api/jellyfin/connections", method: "GET" },
      {
        url: "/api/jellyfin/connections",
        method: "POST",
        body: { server_url: "http://jellyfin.local:8096", username: "alice", password: "secret" },
      },
      { url: "/api/jellyfin/connections/connection-0000000001", method: "PATCH", body: { name: "Den" } },
      { url: "/api/jellyfin/connections/connection-0000000001/refresh", method: "POST" },
      { url: "/api/jellyfin/connections/connection-0000000001", method: "DELETE" },
    ]);
  });

  it("starts, polls and cancels Quick Connect with the documented request shapes", async () => {
    const calls: { url: string; method: string; body?: unknown }[] = [];
    const quickConnect = {
      pending_id: "pending-123",
      code: "627 384",
      status: "pending",
      expires_at: "2026-12-21T10:03:00Z",
    };
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        const method = init.method ?? "GET";
        const body = init.body === undefined ? undefined : (JSON.parse(String(init.body)) as unknown);
        calls.push({ url, method, body });
        if (url === "/api/jellyfin/connections/quick-connect" && method === "POST") {
          return jsonResponse(quickConnect, 201);
        }
        if (url === "/api/jellyfin/connections/quick-connect/pending-123" && method === "GET") {
          return jsonResponse({
            ...quickConnect,
            status: "authorized",
            connection_id: "connection-0000000001",
          });
        }
        if (url === "/api/jellyfin/connections/quick-connect/pending-123" && method === "DELETE") {
          return emptyResponse();
        }
        return new Response("not found", { status: 404 });
      }),
    );

    expect(
      await startJellyfinQuickConnect({ serverUrl: "http://jellyfin.local:8096", connectionId: "connection-0000000001" }),
    ).toEqual(quickConnect);
    expect(await fetchJellyfinQuickConnectStatus("pending-123")).toMatchObject({
      status: "authorized",
      connection_id: "connection-0000000001",
    });
    await cancelJellyfinQuickConnect("pending-123");

    expect(calls).toEqual([
      {
        url: "/api/jellyfin/connections/quick-connect",
        method: "POST",
        body: { server_url: "http://jellyfin.local:8096", connection_id: "connection-0000000001" },
      },
      { url: "/api/jellyfin/connections/quick-connect/pending-123", method: "GET" },
      { url: "/api/jellyfin/connections/quick-connect/pending-123", method: "DELETE" },
    ]);
  });
});

describe("JellyfinSettingsScreen", () => {
  it("says Video is switched off and links to Modules when the video module is off", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url === "/api/jellyfin/connections") {
          return jsonResponse({ items: [connection()] });
        }
        if (url === "/api/modules") {
          return jsonResponse([
            {
              id: "video",
              name: "Video",
              description: "Movies, TV and anime with streaming, subtitles and resume.",
              kinds: ["movies", "tv", "anime"],
              enabled: false,
              default_on: false,
            },
          ]);
        }
        return new Response("not found", { status: 404 });
      }),
    );

    renderScreen();
    await screen.findByText("Home");
    expect(await screen.findByText("Video is switched off")).toBeTruthy();
    const link = screen.getByRole("link", { name: "Modules" });
    expect(link.getAttribute("href")).toBe("/settings/modules");
  });

  it("keeps the Jellyfin video libraries offerable when Video is running", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url === "/api/jellyfin/connections") {
          return jsonResponse({ items: [connection()] });
        }
        if (url === "/api/modules") {
          return jsonResponse([
            {
              id: "video",
              name: "Video",
              description: "Movies, TV and anime with streaming, subtitles and resume.",
              kinds: ["movies", "tv", "anime"],
              enabled: true,
              default_on: false,
            },
          ]);
        }
        return new Response("not found", { status: 404 });
      }),
    );

    renderScreen();
    await screen.findByText("Home");
    await waitFor(() => expect(screen.queryByText("Video is switched off")).toBeNull());
  });

  it("lists connections with the server status labels", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({
          items: [
            connection({ id: "one", name: "Living room", status: "connected", jellyfin_user_name: "Alice" }),
            connection({
              id: "two",
              name: "Attic",
              server_url: "http://attic.local:8096",
              status: "reauth",
              jellyfin_user_name: "Bob",
              unsupported_view_count: 2,
            }),
            connection({ id: "three", name: "Cabin", server_url: "http://cabin.local:8096", status: "unreachable" }),
          ],
        }),
      ),
    );

    renderScreen();
    await screen.findByText("Living room");
    expect(screen.getByText("Attic")).toBeTruthy();
    expect(screen.getByText("Cabin")).toBeTruthy();
    expect(screen.getByText("Connected")).toBeTruthy();
    expect(screen.getByText("Sign-in needed")).toBeTruthy();
    expect(screen.getByText("Unreachable")).toBeTruthy();
    expect(screen.getByText("Jellyfin user: Bob")).toBeTruthy();
    expect(screen.getByText("2 libraries not supported yet.")).toBeTruthy();
    expect(
      screen.getByText(
        "Your Jellyfin sign-in expired. Sign in again to keep using this server; its libraries stay in place.",
      ),
    ).toBeTruthy();
    expect(
      screen.getByText(
        "Could not reach this Jellyfin server. Check that it is running and that the address is right, then refresh the libraries.",
      ),
    ).toBeTruthy();
  });

  it("uses singular copy for one unsupported library and keeps the refresh libraries action", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse({ items: [connection({ unsupported_view_count: 1 })] })),
    );
    renderScreen();
    await screen.findByText("Home");
    expect(screen.getByText("1 library is not supported yet.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Refresh libraries" })).toBeTruthy();
  });

  it("adds a server, clears the form and invalidates the library query", async () => {
    let current: ReturnType<typeof connection>[] = [];
    const calls: { url: string; method: string; body?: unknown }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        const method = init.method ?? "GET";
        const body = init.body === undefined ? undefined : (JSON.parse(String(init.body)) as unknown);
        calls.push({ url, method, body });
        if (url === "/api/jellyfin/connections" && method === "GET") {
          return jsonResponse({ items: current });
        }
        if (url === "/api/jellyfin/connections" && method === "POST") {
          current = [connection({ id: "added", name: "New server" })];
          return jsonResponse(current[0], 201);
        }
        return new Response("not found", { status: 404 });
      }),
    );

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const invalidate = vi.spyOn(client, "invalidateQueries");
    renderScreen(client);
    await screen.findByText("No Jellyfin servers are connected yet.");

    fireEvent.click(screen.getByRole("button", { name: "Add server" }));
    fireEvent.click(screen.getByRole("tab", { name: "Password" }));
    fireEvent.change(screen.getByLabelText("Server URL"), { target: { value: "http://jellyfin.local:8096" } });
    fireEvent.change(screen.getByLabelText("Username"), { target: { value: "alice" } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "secret" } });
    fireEvent.click(screen.getByRole("button", { name: "Connect" }));

    await screen.findByText("New server");
    expect(calls.find((call) => call.method === "POST")).toEqual({
      url: "/api/jellyfin/connections",
      method: "POST",
      body: { server_url: "http://jellyfin.local:8096", username: "alice", password: "secret" },
    });
    expect(screen.queryByLabelText("Server URL")).toBeNull();
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["settings", "jellyfin"] });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["library", "libraries"] });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["settings", "modules"] });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["modules"] });
  });

  it("refreshes /api/modules after adding a connection so the video banner clears when video turns on", async () => {
    let current: ReturnType<typeof connection>[] = [];
    let videoEnabled = false;
    let moduleFetches = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        const method = init.method ?? "GET";
        if (url === "/api/jellyfin/connections" && method === "GET") {
          return jsonResponse({ items: current });
        }
        if (url === "/api/jellyfin/connections" && method === "POST") {
          current = [connection({ id: "added", name: "New server" })];
          videoEnabled = true;
          return jsonResponse(current[0], 201);
        }
        if (url === "/api/modules") {
          moduleFetches++;
          return jsonResponse([
            {
              id: "video",
              name: "Video",
              description: "Movies, TV and anime with streaming, subtitles and resume.",
              kinds: ["movies", "tv", "anime"],
              enabled: videoEnabled,
              default_on: false,
            },
          ]);
        }
        return new Response("not found", { status: 404 });
      }),
    );

    renderScreen();
    await screen.findByText("No Jellyfin servers are connected yet.");
    expect(screen.queryByText("Video is switched off")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Add server" }));
    fireEvent.click(screen.getByRole("tab", { name: "Password" }));
    fireEvent.change(screen.getByLabelText("Server URL"), { target: { value: "http://jellyfin.local:8096" } });
    fireEvent.change(screen.getByLabelText("Username"), { target: { value: "alice" } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "secret" } });
    fireEvent.click(screen.getByRole("button", { name: "Connect" }));

    await screen.findByText("New server");
    await waitFor(() => expect(moduleFetches).toBeGreaterThanOrEqual(2));
    await waitFor(() => expect(screen.queryByText("Video is switched off")).toBeNull());
  });

  it("refreshes /api/modules after removing the last connection", async () => {
    let current: ReturnType<typeof connection>[] = [connection({ id: "only", name: "Home" })];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        const method = init.method ?? "GET";
        if (url === "/api/jellyfin/connections" && method === "GET") {
          return jsonResponse({ items: current });
        }
        if (url === "/api/jellyfin/connections/only" && method === "DELETE") {
          current = [];
          return emptyResponse();
        }
        if (url === "/api/modules") {
          return jsonResponse([
            {
              id: "video",
              name: "Video",
              description: "Movies, TV and anime with streaming, subtitles and resume.",
              kinds: ["movies", "tv", "anime"],
              enabled: false,
              default_on: false,
            },
          ]);
        }
        return new Response("not found", { status: 404 });
      }),
    );

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const invalidate = vi.spyOn(client, "invalidateQueries");
    renderScreen(client);
    await screen.findByText("Home");
    fireEvent.click(screen.getByRole("button", { name: "Remove Home" }));
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(screen.getByText("No Jellyfin servers are connected yet.")).toBeTruthy());
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["settings", "modules"] });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["modules"] });
  });

  it("does not warn that Video is switched off when there are no Jellyfin connections", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url === "/api/jellyfin/connections") {
          return jsonResponse({ items: [] });
        }
        if (url === "/api/modules") {
          return jsonResponse([
            {
              id: "video",
              name: "Video",
              description: "Movies, TV and anime with streaming, subtitles and resume.",
              kinds: ["movies", "tv", "anime"],
              enabled: false,
              default_on: false,
            },
          ]);
        }
        return new Response("not found", { status: 404 });
      }),
    );

    renderScreen();
    await screen.findByText("No Jellyfin servers are connected yet.");
    await waitFor(() => expect(screen.queryByText("Video is switched off")).toBeNull());
  });

  it("shows the server's message when credentials are rejected or the server is unreachable", async () => {
    let failWith = "Jellyfin rejected that username or password.";
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        if (url === "/api/jellyfin/connections" && (init.method ?? "GET") === "GET") {
          return jsonResponse({ items: [] });
        }
        if (url === "/api/jellyfin/connections" && init.method === "POST") {
          return jsonResponse({ code: "jellyfin_reauth", error: failWith }, 502);
        }
        return new Response("not found", { status: 404 });
      }),
    );

    renderScreen();
    await screen.findByText("No Jellyfin servers are connected yet.");
    fireEvent.click(screen.getByRole("button", { name: "Add server" }));
    fireEvent.click(screen.getByRole("tab", { name: "Password" }));
    fireEvent.change(screen.getByLabelText("Server URL"), { target: { value: "http://jellyfin.local:8096" } });
    fireEvent.change(screen.getByLabelText("Username"), { target: { value: "alice" } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "wrong" } });
    fireEvent.click(screen.getByRole("button", { name: "Connect" }));
    await screen.findByText("Jellyfin rejected that username or password.");
    expect(screen.getByLabelText("Server URL")).toBeTruthy();

    failWith = "Could not reach that Jellyfin server.";
    fireEvent.click(screen.getByRole("button", { name: "Connect" }));
    await screen.findByText("Could not reach that Jellyfin server.");
  });

  it("renames, refreshes with a status change and removes a connection", async () => {
    let current = connection({ id: "id1", name: "Home", status: "connected" });
    let list: (typeof current)[] = [current];
    const calls: { url: string; method: string; body?: unknown }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        const method = init.method ?? "GET";
        const body = init.body === undefined ? undefined : (JSON.parse(String(init.body)) as unknown);
        calls.push({ url, method, body });
        if (url === "/api/jellyfin/connections" && method === "GET") {
          return jsonResponse({ items: list });
        }
        if (url === "/api/jellyfin/connections/id1" && method === "PATCH") {
          current = { ...current, name: (body as { name: string }).name };
          list = [current];
          return jsonResponse(current);
        }
        if (url === "/api/jellyfin/connections/id1/refresh" && method === "POST") {
          current = { ...current, status: "reauth" };
          list = [current];
          return jsonResponse({ code: "jellyfin_reauth", error: "Jellyfin sign-in expired — sign in again in Settings" }, 502);
        }
        if (url === "/api/jellyfin/connections/id1" && method === "DELETE") {
          list = [];
          return emptyResponse();
        }
        return new Response("not found", { status: 404 });
      }),
    );

    renderScreen();
    await screen.findByText("Home");
    fireEvent.click(screen.getByRole("button", { name: "Rename Home" }));
    fireEvent.change(screen.getByLabelText("Name for Home"), { target: { value: "Den" } });
    fireEvent.click(screen.getByRole("button", { name: "Save name" }));
    await screen.findByText("Den");
    expect(calls.find((call) => call.method === "PATCH")).toEqual({
      url: "/api/jellyfin/connections/id1",
      method: "PATCH",
      body: { name: "Den" },
    });

    fireEvent.click(screen.getByRole("button", { name: "Refresh libraries" }));
    await screen.findByText("Sign-in needed");
    expect(calls.some((call) => call.url === "/api/jellyfin/connections/id1/refresh" && call.method === "POST")).toBe(true);
    expect(screen.getByText("Jellyfin sign-in expired — sign in again in Settings")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Remove Den" }));
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(screen.getByText("No Jellyfin servers are connected yet.")).toBeTruthy());
    expect(calls.some((call) => call.url === "/api/jellyfin/connections/id1" && call.method === "DELETE")).toBe(true);
  });

  it(
    "pairs with Quick Connect: shows the grouped code, polls and lists the connection",
    async () => {
      const expiresAt = new Date(Date.now() + 180_000).toISOString();
      let list: ReturnType<typeof connection>[] = [];
      let statusPolls = 0;
      const calls: { url: string; method: string; body?: unknown }[] = [];
      vi.stubGlobal(
        "fetch",
        vi.fn(async (url: string, init: RequestInit = {}) => {
          const method = init.method ?? "GET";
          const body = init.body === undefined ? undefined : (JSON.parse(String(init.body)) as unknown);
          calls.push({ url, method, body });
          if (url === "/api/jellyfin/connections" && method === "GET") {
            return jsonResponse({ items: list });
          }
          if (url === "/api/jellyfin/connections/quick-connect" && method === "POST") {
            return jsonResponse(
              { pending_id: "pending-1", code: "627 384", status: "pending", expires_at: expiresAt },
              201,
            );
          }
          if (url === "/api/jellyfin/connections/quick-connect/pending-1" && method === "GET") {
            statusPolls++;
            if (statusPolls < 2) {
              return jsonResponse({
                pending_id: "pending-1",
                code: "627 384",
                status: "pending",
                expires_at: expiresAt,
              });
            }
            list = [connection({ id: "conn-qc-1", name: "Quick server", status: "connected", jellyfin_user_name: "Alice" })];
            return jsonResponse({
              pending_id: "pending-1",
              code: "627 384",
              status: "authorized",
              connection_id: "conn-qc-1",
              expires_at: expiresAt,
            });
          }
          return new Response("not found", { status: 404 });
        }),
      );

      const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
      const invalidate = vi.spyOn(client, "invalidateQueries");
      renderScreen(client);
      await screen.findByText("No Jellyfin servers are connected yet.");

      fireEvent.click(screen.getByRole("button", { name: "Add server" }));
      expect(screen.getByRole("tab", { name: "Quick Connect (recommended)" }).getAttribute("aria-selected")).toBe("true");
      expect(screen.queryByLabelText("Password")).toBeNull();
      fireEvent.change(screen.getByLabelText("Server URL"), { target: { value: "http://jellyfin.local:8096" } });
      fireEvent.click(screen.getByRole("button", { name: "Start Quick Connect" }));

      await screen.findByText("627 384");
      expect(screen.getByText(/Expires in \d:\d\d/)).toBeTruthy();
      expect(calls.find((call) => call.url === "/api/jellyfin/connections/quick-connect")).toEqual({
        url: "/api/jellyfin/connections/quick-connect",
        method: "POST",
        body: { server_url: "http://jellyfin.local:8096" },
      });

      await waitFor(() => expect(screen.queryByLabelText("Server URL")).toBeNull(), { timeout: 5000 });
      await screen.findByText("Quick server");
      expect(screen.getByText("Connected")).toBeTruthy();
      expect(statusPolls).toBeGreaterThanOrEqual(2);
      expect(invalidate).toHaveBeenCalledWith({ queryKey: ["settings", "jellyfin"] });
      expect(invalidate).toHaveBeenCalledWith({ queryKey: ["library", "libraries"] });
      expect(invalidate).toHaveBeenCalledWith({ queryKey: ["settings", "modules"] });
      expect(invalidate).toHaveBeenCalledWith({ queryKey: ["modules"] });
      expect(calls.some((call) => call.method === "POST" && JSON.stringify(call.body).includes("password"))).toBe(false);
    },
    10_000,
  );

  it("cancels a pending Quick Connect code and returns to Start", async () => {
    const expiresAt = new Date(Date.now() + 180_000).toISOString();
    const calls: { url: string; method: string }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        const method = init.method ?? "GET";
        calls.push({ url, method });
        if (url === "/api/jellyfin/connections" && method === "GET") {
          return jsonResponse({ items: [] });
        }
        if (url === "/api/jellyfin/connections/quick-connect" && method === "POST") {
          return jsonResponse(
            { pending_id: "pending-cancel", code: "627 384", status: "pending", expires_at: expiresAt },
            201,
          );
        }
        if (url === "/api/jellyfin/connections/quick-connect/pending-cancel" && method === "DELETE") {
          return emptyResponse();
        }
        if (url === "/api/jellyfin/connections/quick-connect/pending-cancel" && method === "GET") {
          return jsonResponse({
            pending_id: "pending-cancel",
            code: "627 384",
            status: "pending",
            expires_at: expiresAt,
          });
        }
        return new Response("not found", { status: 404 });
      }),
    );

    renderScreen();
    await screen.findByText("No Jellyfin servers are connected yet.");
    fireEvent.click(screen.getByRole("button", { name: "Add server" }));
    fireEvent.change(screen.getByLabelText("Server URL"), { target: { value: "http://jellyfin.local:8096" } });
    fireEvent.click(screen.getByRole("button", { name: "Start Quick Connect" }));
    await screen.findByText("627 384");

    fireEvent.click(screen.getByRole("button", { name: "Cancel Quick Connect" }));
    await waitFor(() => expect(screen.queryByText("627 384")).toBeNull());
    expect(screen.getByRole("button", { name: "Start Quick Connect" })).toBeTruthy();
    expect(calls.some((call) => call.url === "/api/jellyfin/connections/quick-connect/pending-cancel" && call.method === "DELETE")).toBe(true);
  });

  it(
    "shows an expired Quick Connect code and offers to start again",
    async () => {
      const expiresAt = new Date(Date.now() + 180_000).toISOString();
      vi.stubGlobal(
        "fetch",
        vi.fn(async (url: string, init: RequestInit = {}) => {
          const method = init.method ?? "GET";
          if (url === "/api/jellyfin/connections" && method === "GET") {
            return jsonResponse({ items: [] });
          }
          if (url === "/api/jellyfin/connections/quick-connect" && method === "POST") {
            return jsonResponse(
              { pending_id: "pending-expired", code: "111 222", status: "pending", expires_at: expiresAt },
              201,
            );
          }
          if (url === "/api/jellyfin/connections/quick-connect/pending-expired" && method === "GET") {
            return jsonResponse({
              pending_id: "pending-expired",
              code: "111 222",
              status: "expired",
              expires_at: expiresAt,
            });
          }
          return new Response("not found", { status: 404 });
        }),
      );

      renderScreen();
      await screen.findByText("No Jellyfin servers are connected yet.");
      fireEvent.click(screen.getByRole("button", { name: "Add server" }));
      fireEvent.change(screen.getByLabelText("Server URL"), { target: { value: "http://jellyfin.local:8096" } });
      fireEvent.click(screen.getByRole("button", { name: "Start Quick Connect" }));
      await screen.findByText("111 222");

      await screen.findByText("That code expired. Start Quick Connect again or use your password.", undefined, {
        timeout: 4000,
      });
      expect(screen.getByRole("button", { name: "Start Quick Connect" })).toBeTruthy();
    },
    10_000,
  );

  it(
    "shows a failed Quick Connect poll with the server's message",
    async () => {
      const expiresAt = new Date(Date.now() + 180_000).toISOString();
      vi.stubGlobal(
        "fetch",
        vi.fn(async (url: string, init: RequestInit = {}) => {
          const method = init.method ?? "GET";
          if (url === "/api/jellyfin/connections" && method === "GET") {
            return jsonResponse({ items: [] });
          }
          if (url === "/api/jellyfin/connections/quick-connect" && method === "POST") {
            return jsonResponse(
              { pending_id: "pending-failed", code: "333 444", status: "pending", expires_at: expiresAt },
              201,
            );
          }
          if (url === "/api/jellyfin/connections/quick-connect/pending-failed" && method === "GET") {
            return jsonResponse({
              pending_id: "pending-failed",
              code: "333 444",
              status: "failed",
              expires_at: expiresAt,
              error: "Jellyfin did not accept that pairing. Start Quick Connect again.",
            });
          }
          return new Response("not found", { status: 404 });
        }),
      );

      renderScreen();
      await screen.findByText("No Jellyfin servers are connected yet.");
      fireEvent.click(screen.getByRole("button", { name: "Add server" }));
      fireEvent.change(screen.getByLabelText("Server URL"), { target: { value: "http://jellyfin.local:8096" } });
      fireEvent.click(screen.getByRole("button", { name: "Start Quick Connect" }));
      await screen.findByText("333 444");

      await screen.findByText("Jellyfin did not accept that pairing. Start Quick Connect again.", undefined, {
        timeout: 4000,
      });
      expect(screen.getByRole("button", { name: "Start Quick Connect" })).toBeTruthy();
    },
    10_000,
  );

  it("says Quick Connect is disabled and falls back to the password tab", async () => {
    let list: ReturnType<typeof connection>[] = [];
    const calls: { url: string; method: string; body?: unknown }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        const method = init.method ?? "GET";
        const body = init.body === undefined ? undefined : (JSON.parse(String(init.body)) as unknown);
        calls.push({ url, method, body });
        if (url === "/api/jellyfin/connections" && method === "GET") {
          return jsonResponse({ items: list });
        }
        if (url === "/api/jellyfin/connections/quick-connect" && method === "POST") {
          return jsonResponse(
            {
              code: "jellyfin_quick_connect_disabled",
              error:
                "Quick Connect is disabled on this server. Sign in with your Jellyfin username and password instead.",
            },
            502,
          );
        }
        if (url === "/api/jellyfin/connections" && method === "POST") {
          list = [connection({ id: "conn-password", name: "Fallback server", status: "connected" })];
          return jsonResponse(list[0], 201);
        }
        return new Response("not found", { status: 404 });
      }),
    );

    renderScreen();
    await screen.findByText("No Jellyfin servers are connected yet.");
    fireEvent.click(screen.getByRole("button", { name: "Add server" }));
    fireEvent.change(screen.getByLabelText("Server URL"), { target: { value: "http://jellyfin.local:8096" } });
    fireEvent.click(screen.getByRole("button", { name: "Start Quick Connect" }));

    await screen.findByText(
      "Quick Connect is disabled on this server. Sign in with your Jellyfin username and password instead.",
    );
    expect(screen.getByRole("tab", { name: "Password" }).getAttribute("aria-selected")).toBe("true");
    fireEvent.change(screen.getByLabelText("Username"), { target: { value: "alice" } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "secret" } });
    fireEvent.click(screen.getByRole("button", { name: "Connect" }));

    await screen.findByText("Fallback server");
    expect(calls.find((call) => call.url === "/api/jellyfin/connections" && call.method === "POST")).toEqual({
      url: "/api/jellyfin/connections",
      method: "POST",
      body: { server_url: "http://jellyfin.local:8096", username: "alice", password: "secret" },
    });
  });

  it("offers Sign in again on a reauth row through Quick Connect or password", async () => {
    const expiresAt = new Date(Date.now() + 180_000).toISOString();
    let list = [connection({ id: "id1", name: "Home", status: "reauth", jellyfin_user_name: "Alice" })];
    const calls: { url: string; method: string; body?: unknown }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init: RequestInit = {}) => {
        const method = init.method ?? "GET";
        const body = init.body === undefined ? undefined : (JSON.parse(String(init.body)) as unknown);
        calls.push({ url, method, body });
        if (url === "/api/jellyfin/connections" && method === "GET") {
          return jsonResponse({ items: list });
        }
        if (url === "/api/jellyfin/connections/quick-connect" && method === "POST") {
          return jsonResponse(
            { pending_id: "pending-reauth", code: "555 666", status: "pending", expires_at: expiresAt },
            201,
          );
        }
        if (url === "/api/jellyfin/connections/quick-connect/pending-reauth" && method === "DELETE") {
          return emptyResponse();
        }
        if (url === "/api/jellyfin/connections/quick-connect/pending-reauth" && method === "GET") {
          return jsonResponse({
            pending_id: "pending-reauth",
            code: "555 666",
            status: "pending",
            expires_at: expiresAt,
          });
        }
        if (url === "/api/jellyfin/connections" && method === "POST") {
          list = [connection({ id: "id1", name: "Home", status: "connected", jellyfin_user_name: "Alice" })];
          return jsonResponse(list[0], 201);
        }
        return new Response("not found", { status: 404 });
      }),
    );

    renderScreen();
    await screen.findByText("Home");
    expect(screen.getByText("Sign-in needed")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Sign in again" }));
    expect(screen.getByRole("heading", { name: "Sign in again" })).toBeTruthy();
    expect(screen.queryByLabelText("Server URL")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Start Quick Connect" }));
    await screen.findByText("555 666");
    expect(calls.find((call) => call.url === "/api/jellyfin/connections/quick-connect")).toEqual({
      url: "/api/jellyfin/connections/quick-connect",
      method: "POST",
      body: { server_url: "http://jellyfin.local:8096", connection_id: "id1" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Cancel Quick Connect" }));
    await waitFor(() => expect(screen.queryByText("555 666")).toBeNull());

    fireEvent.click(screen.getByRole("tab", { name: "Password" }));
    fireEvent.change(screen.getByLabelText("Username"), { target: { value: "alice" } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "secret" } });
    fireEvent.click(screen.getByRole("button", { name: "Connect" }));
    await screen.findByText("Connected");
    expect(calls.find((call) => call.url === "/api/jellyfin/connections" && call.method === "POST")).toEqual({
      url: "/api/jellyfin/connections",
      method: "POST",
      body: { server_url: "http://jellyfin.local:8096", username: "alice", password: "secret" },
    });
    expect(screen.queryByLabelText("Username")).toBeNull();
  }, 10_000);
});
