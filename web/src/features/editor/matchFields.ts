// Which fields a Hardcover match is allowed to write, remembered per library.
//
// A match carries a title, an author list, a series, a position, a year and a blurb, and "take the match" used to mean
// all of them. Sometimes the point is the blurb and the series name is the one thing that must not move — so the fields
// are a choice, stored next to the column layout, and staging filters on it. Nothing here writes: it narrows what a
// review can offer, and the review still shows every change before it is saved.
import { useCallback, useSyncExternalStore } from "react";
import type { EditorField } from "./api/editor";

/** The fields a match can carry. Publisher, language, tags and the sort keys are not among them. */
export const MATCH_WRITABLE: readonly EditorField[] = [
  "title",
  "authors",
  "series",
  "series_index",
  "published",
  "description",
  "identifiers",
];

const KEY = "mochil-editor-match-fields";

type Stored = Record<string, EditorField[]>;

let cache: Stored | undefined;
/** Stable snapshots per library, so a read does not look like a change. */
const resolved = new Map<string, EditorField[]>();
const listeners = new Set<() => void>();

function read(): Stored {
  if (cache !== undefined) return cache;
  cache = {};
  try {
    const raw = window.localStorage.getItem(KEY);
    if (raw !== null) {
      const parsed: unknown = JSON.parse(raw);
      if (parsed !== null && typeof parsed === "object") {
        for (const [library, fields] of Object.entries(parsed as Record<string, unknown>)) {
          if (Array.isArray(fields)) {
            cache[library] = fields.filter((field): field is EditorField =>
              MATCH_WRITABLE.includes(field as EditorField),
            );
          }
        }
      }
    }
  } catch {
    // A corrupt or unavailable store is not worth an error: the default is every field, which is what the tool did
    // before this choice existed.
    cache = {};
  }
  return cache;
}

function emit(): void {
  for (const listener of listeners) listener();
}

/** The fields this library's matches may write. Absent means all of them, i.e. the behaviour before the choice. */
export function matchFieldsFor(libraryId: string | undefined): EditorField[] {
  // The same array every time: useSyncExternalStore compares by identity, and handing back a fresh copy on each read
  // is an endless re-render — it threw "Maximum update depth exceeded" the first time this was written.
  const key = libraryId ?? "*";
  const known = resolved.get(key);
  if (known !== undefined) return known;
  const stored = libraryId === undefined ? undefined : read()[libraryId];
  const value = stored ?? [...MATCH_WRITABLE];
  resolved.set(key, value);
  return value;
}

export function setMatchFieldsFor(libraryId: string, fields: EditorField[]): void {
  const next = { ...read(), [libraryId]: fields.filter((field) => MATCH_WRITABLE.includes(field)) };
  cache = next;
  resolved.delete(libraryId);
  try {
    window.localStorage.setItem(KEY, JSON.stringify(next));
  } catch {
    // Storage full or blocked: the in-memory choice still holds for this session.
  }
  emit();
}

export function useMatchFields(libraryId: string | undefined): [EditorField[], (fields: EditorField[]) => void] {
  const subscribe = useCallback((listener: () => void) => {
    listeners.add(listener);
    return () => listeners.delete(listener);
  }, []);
  const snapshot = useSyncExternalStore(
    subscribe,
    () => matchFieldsFor(libraryId),
    () => matchFieldsFor(libraryId),
  );
  const update = useCallback(
    (fields: EditorField[]) => {
      if (libraryId !== undefined) setMatchFieldsFor(libraryId, fields);
    },
    [libraryId],
  );
  return [snapshot, update];
}
