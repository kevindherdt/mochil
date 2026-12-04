// features/notes/drafts.ts — the unsaved bodies of notes the reader moved away from.
//
// A note's typed body belongs to the note, not to the view. Switching notes used to replace whatever was in the
// editor, so a paragraph typed and then navigated away from was gone with no prompt and no undo. Bodies are kept
// here, keyed by the note they belong to, until a save credits them or the screen goes away.
//
// A note being written has no path yet, so it is keyed by the folder it would be created in. That is the finest
// grain the screen knows before the server assigns a path; two half-written notes in different folders stay
// separate, and two in the same folder share one draft, which is what typing into the same form twice means.

export type DraftScope = { kind: "existing"; path: string } | { kind: "new"; folder: string } | null;

function keyOf(scope: Exclude<DraftScope, null>): string {
  return scope.kind === "existing" ? scope.path : `new:${scope.folder}`;
}

export class Drafts {
  private readonly bodies = new Map<string, string>();

  /** Records a body as unsaved work for the scope that produced it. Nothing is stored for "no note open". */
  stash(scope: DraftScope, body: string): void {
    if (scope === null) return;
    this.bodies.set(keyOf(scope), body);
  }

  /** The unsaved body for this scope, if the reader left one behind. */
  read(scope: DraftScope): string | undefined {
    return scope === null ? undefined : this.bodies.get(keyOf(scope));
  }

  /** Called when the body is no longer unsaved — a successful save, or a create that consumed it. */
  clear(scope: DraftScope): void {
    if (scope === null) return;
    this.bodies.delete(keyOf(scope));
  }
}
