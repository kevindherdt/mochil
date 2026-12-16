// features/editor/taskDismissals.ts — which books each tool has been told to stop offering.
//
// Dismissal used to be one per-book list per library, and that is exactly what made the tools look broken: putting a
// found ISBN aside also hid that book's Hardcover match, so the next run read as "the match search ignored it". The
// answer is now per tool, and this module is where those sets live between the two places that write them — the Tasks
// panel (Discard rest / Restore) and the review panel (discarding one book).
//
// The server is the truth for which books were dismissed; it returns their ids per task so another browser or a
// cleared localStorage still excludes them. This module is the optimistic cache that makes a just-pressed action
// answer immediately, and it lives in localStorage only for that. "*" means "the whole run" and is allowed only as a
// transient optimistic marker for a Discard-rest that has not refetched the server's ids yet.
import { useSyncExternalStore } from "react";
import { dismissTask, restoreTask } from "./api/editor";

const KEY = "mochil-editor-task-dismissed";
/** The old per-library book list. It hid a book from *every* tool at once — the bug this replaces — so it is dropped
 *  rather than migrated: carrying it over would carry the bug over with it. */
const LEGACY_KEY = "mochil-editor-dismissed";
/** One entry meaning "the whole run", for a Discard rest that did not enumerate its books. */
const EVERYTHING = "*";

/** library id → tool id → book ids ("*" = all of them, transient only). */
type ByLibrary = Record<string, Record<string, string[]>>;

const EMPTY: Record<string, string[]> = {};

/** Concrete book ids only: "*" is a display marker, never an exclusion input. */
function concrete(ids: string[] | undefined): string[] {
  return (ids ?? []).filter((id) => id !== "" && id !== EVERYTHING);
}

/** What goes in localStorage never contains the transient "*" marker: a reload gets the server's ids instead. */
function persisted(all: ByLibrary): ByLibrary {
  const out: ByLibrary = {};
  for (const [libraryId, tools] of Object.entries(all)) {
    const kept: Record<string, string[]> = {};
    for (const [tool, ids] of Object.entries(tools)) {
      const books = concrete(ids);
      if (books.length > 0) kept[tool] = books;
    }
    if (Object.keys(kept).length > 0) out[libraryId] = kept;
  }
  return out;
}

function read(): ByLibrary {
  try {
    localStorage.removeItem(LEGACY_KEY);
    const raw = localStorage.getItem(KEY);
    if (raw === null) return {};
    const parsed: unknown = JSON.parse(raw);
    return typeof parsed === "object" && parsed !== null ? persisted(parsed as ByLibrary) : {};
  } catch {
    // Private mode, or a value from a build that wrote something else: start empty rather than refuse to edit.
    return {};
  }
}

let cache: ByLibrary = read();
const listeners = new Set<() => void>();
/** Dismissal/restore requests under way per library and tool, so a concurrent fetch cannot overwrite the optimistic
 *  answer before the request itself completes. */
const inFlight = new Map<string, number>();
/** Monotonic per-library/tool version bumped whenever a local dismissal or restore starts or finishes. A fetch
 *  captures these when it starts, so an answer to a request that overlapped a write cannot overwrite newer local
 *  state even when it arrives after the write completed. */
const generations = new Map<string, number>();

function flightKey(libraryId: string, tool: string): string {
  return `${libraryId}\u0000${tool}`;
}

function bumpGeneration(libraryId: string, tool: string): void {
  const key = flightKey(libraryId, tool);
  generations.set(key, (generations.get(key) ?? 0) + 1);
}

function generationOf(libraryId: string, tool: string): number {
  return generations.get(flightKey(libraryId, tool)) ?? 0;
}

/** Snapshot of the current generation for every touched tool in a library, taken before a tasks fetch starts. */
export function dismissalGenerations(libraryId: string): Record<string, number> {
  const prefix = `${libraryId}\u0000`;
  const out: Record<string, number> = {};
  for (const [key, generation] of generations) {
    if (key.startsWith(prefix)) out[key.slice(prefix.length)] = generation;
  }
  return out;
}

function beginFlight(libraryId: string, tool: string): void {
  const key = flightKey(libraryId, tool);
  inFlight.set(key, (inFlight.get(key) ?? 0) + 1);
  bumpGeneration(libraryId, tool);
}

function endFlight(libraryId: string, tool: string): void {
  const key = flightKey(libraryId, tool);
  const remaining = (inFlight.get(key) ?? 0) - 1;
  if (remaining > 0) inFlight.set(key, remaining);
  else inFlight.delete(key);
  bumpGeneration(libraryId, tool);
}

function isInFlight(libraryId: string, tool: string): boolean {
  return (inFlight.get(flightKey(libraryId, tool)) ?? 0) > 0;
}

function publish(next: ByLibrary): void {
  cache = next;
  try {
    localStorage.setItem(KEY, JSON.stringify(persisted(next)));
  } catch {
    // Private mode: the answers hold for this session and are asked for again next time.
  }
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function setTool(current: ByLibrary, libraryId: string, tool: string, books: string[]): ByLibrary {
  const forLibrary = { ...(current[libraryId] ?? {}) };
  const unique = [...new Set(books.filter((id) => id !== ""))];
  if (unique.length === 0) delete forLibrary[tool];
  else forLibrary[tool] = unique;
  const next = { ...current };
  if (Object.keys(forLibrary).length === 0) delete next[libraryId];
  else next[libraryId] = forLibrary;
  return next;
}

function withBooks(current: ByLibrary, libraryId: string, tool: string, books: string[]): ByLibrary {
  const before = current[libraryId]?.[tool] ?? [];
  // Already "everything": there is nothing left to add, and adding one book must not read as a narrower answer.
  if (before.includes(EVERYTHING)) return current;
  const added = books.length === 0 ? [EVERYTHING] : books;
  return setTool(current, libraryId, tool, [...before, ...added]);
}

/** The dismissal sets for one library, as a hook so a component re-renders when another one dismisses something. */
export function useTaskDismissals(libraryId: string | undefined): Record<string, string[]> {
  const all = useSyncExternalStore(subscribe, () => cache);
  return libraryId === undefined ? EMPTY : (all[libraryId] ?? EMPTY);
}

/** The concrete books one tool has been told to stop offering. The transient "*" marker is left out on purpose. */
export function dismissedFor(libraryId: string | undefined, tool: string): string[] {
  if (libraryId === undefined) return [];
  return concrete(cache[libraryId]?.[tool]);
}

/** True only while a Discard-rest is in flight locally; after the refetch the server's ids take over. */
export function isFullyDismissed(libraryId: string | undefined, tool: string): boolean {
  if (libraryId === undefined) return false;
  return (cache[libraryId]?.[tool] ?? []).includes(EVERYTHING);
}

/** Replace a tool's local ids with what the server now holds (after a refetch or Discard rest). */
export function replaceDismissals(libraryId: string, tool: string, books: string[]): void {
  publish(setTool(cache, libraryId, tool, concrete(books)));
}

function sameToolIds(left: Record<string, string[]> | undefined, right: Record<string, string[]> | undefined): boolean {
  const a = left ?? {};
  const b = right ?? {};
  const keys = Object.keys(a);
  if (keys.length !== Object.keys(b).length) return false;
  return keys.every((tool) => {
    const leftIds = a[tool] ?? [];
    const rightIds = b[tool] ?? [];
    return leftIds.length === rightIds.length && leftIds.every((id, index) => id === rightIds[index]);
  });
}

/** Reconcile local ids with a fresh server answer. A tool with a dismissal/restore request in flight, or whose
 *  generation changed since the fetch started, keeps its local ids; every other tool takes the server's list,
 *  including an empty one. */
export function reconcileDismissals(
  libraryId: string,
  tasks: readonly { tool: string; dismissedBooks: string[] }[],
  startGenerations?: Record<string, number>,
): void {
  const stale = (tool: string): boolean => {
    if (isInFlight(libraryId, tool)) return true;
    return startGenerations !== undefined && generationOf(libraryId, tool) !== (startGenerations[tool] ?? 0);
  };
  let next = cache;
  const listed = new Set<string>();
  for (const task of tasks) {
    listed.add(task.tool);
    if (stale(task.tool)) continue;
    next = setTool(next, libraryId, task.tool, concrete(task.dismissedBooks));
  }
  // The tasks endpoint always lists every tool; anything else with local ids is stale.
  for (const tool of Object.keys(cache[libraryId] ?? {})) {
    if (listed.has(tool) || stale(tool)) continue;
    next = setTool(next, libraryId, tool, []);
  }
  if (sameToolIds(cache[libraryId], next[libraryId])) return;
  publish(next);
}

/** Put books aside for one tool and tell the server. No books means the whole run, which the server reads the same
 *  way. The local set moves first so the row answers immediately; a refused request removes only what this call
 *  added, leaving a concurrent call's successful dismissal alone. */
export async function dismissBooks(libraryId: string, tool: string, books: string[]): Promise<void> {
  const before = cache[libraryId]?.[tool] ?? [];
  const added = before.includes(EVERYTHING)
    ? []
    : (books.length === 0 ? [EVERYTHING] : books).filter((id) => !before.includes(id));
  beginFlight(libraryId, tool);
  try {
    publish(withBooks(cache, libraryId, tool, books));
    await dismissTask(libraryId, tool, books);
  } catch (error) {
    if (added.length > 0) {
      const remove = new Set(added);
      const current = cache[libraryId]?.[tool] ?? [];
      publish(setTool(cache, libraryId, tool, current.filter((id) => !remove.has(id))));
    }
    throw error;
  } finally {
    endFlight(libraryId, tool);
  }
}

/** Bring back everything one tool had put aside — that tool only. */
export async function restoreDismissals(libraryId: string, tool: string): Promise<void> {
  const removed = cache[libraryId]?.[tool] ?? [];
  beginFlight(libraryId, tool);
  try {
    publish(setTool(cache, libraryId, tool, []));
    await restoreTask(libraryId, tool);
  } catch (error) {
    if (removed.length > 0) {
      const current = cache[libraryId]?.[tool] ?? [];
      publish(setTool(cache, libraryId, tool, [...new Set([...current, ...removed])]));
    }
    throw error;
  } finally {
    endFlight(libraryId, tool);
  }
}
