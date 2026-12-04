// features/notes/tree.ts — the vault tree's pure logic, kept out of NoteTree.tsx so that file exports components
// only (eslint's react-refresh/only-export-components rule: a module mixing components and helpers can't be
// hot-reloaded safely). buildTree is ordinary data shaping, so it is also the part worth unit-testing later.
import type { VaultPage } from "./api/vault";

export interface VaultTreeNode {
  /** Folder name, "" for the vault root. */
  name: string;
  /** Vault-relative path, "" for the root. */
  path: string;
  folders: VaultTreeNode[];
  notes: VaultPage[];
}

const collate = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });

/** What a row in the tree can be. Rows carry it, so an action never has to look the row up again by path. */
export type NoteRowTarget = { kind: "note"; page: VaultPage } | { kind: "folder"; path: string };

/** The drag payload of a vault row. A private type on purpose: dropping a file from the desktop onto the tree must
 *  not look like a vault move, because there is no endpoint that would accept it. */
export const ROW_DRAG_TYPE = "application/x-mochil-vault-row";

/** Every vault path a note could be dropped into from the folder it sits in now. */
export function canDrop(target: NoteRowTarget, folder: string): boolean {
  if (target.kind === "folder") return canMoveFolder(target.path, folder);
  return folderOf(target.page.path) !== folder;
}

/** The file's name without `.md` — what Obsidian calls the note's title. */
export function noteName(page: VaultPage): string {
  const base = page.path.slice(page.path.lastIndexOf("/") + 1);
  return base.replace(/\.md$/i, "");
}

/** Builds the tree from the flat `tree=1` listing. Folder rows carry their full path, so no guessing is needed. */
export function buildTree(folderPaths: string[], notes: VaultPage[]): VaultTreeNode {
  const root: VaultTreeNode = { name: "", path: "", folders: [], notes: [] };
  const byPath = new Map<string, VaultTreeNode>([["", root]]);

  const ensure = (path: string): VaultTreeNode => {
    const existing = byPath.get(path);
    if (existing !== undefined) return existing;
    const cut = path.lastIndexOf("/");
    const parentPath = cut === -1 ? "" : path.slice(0, cut);
    const node: VaultTreeNode = { name: cut === -1 ? path : path.slice(cut + 1), path, folders: [], notes: [] };
    byPath.set(path, node);
    ensure(parentPath).folders.push(node);
    return node;
  };

  for (const folder of folderPaths) {
    if (folder !== "") ensure(folder);
  }
  for (const note of notes) {
    const cut = note.path.lastIndexOf("/");
    ensure(cut === -1 ? "" : note.path.slice(0, cut)).notes.push(note);
  }

  const sort = (node: VaultTreeNode) => {
    node.folders.sort((a, b) => collate.compare(a.name, b.name));
    node.notes.sort((a, b) => collate.compare(noteName(a), noteName(b)));
    node.folders.forEach(sort);
  };
  sort(root);
  return root;
}

/** Notes in this folder and every folder under it — the count a collapsed row shows. */
export function countNotes(node: VaultTreeNode): number {
  return node.notes.length + node.folders.reduce((total, child) => total + countNotes(child), 0);
}

/** The node for a folder path, so a row action can count what a delete would take with it. */
export function findFolder(root: VaultTreeNode, path: string): VaultTreeNode | undefined {
  if (path === "") return root;
  for (const folder of root.folders) {
    if (folder.path === path) return folder;
    if (isInside(path, folder.path)) {
      const found = findFolder(folder, path);
      if (found !== undefined) return found;
    }
  }
  return undefined;
}

/** The folder a vault path sits in; "" for anything at the top level. */
export function folderOf(path: string): string {
  const cut = path.lastIndexOf("/");
  return cut === -1 ? "" : path.slice(0, cut);
}

/** One folder inside another (or the vault root when `folder` is ""). */
export function joinPath(folder: string, name: string): string {
  return folder === "" ? name : `${folder}/${name}`;
}

/** The folder one level up; "" for a top-level folder. */
export function parentFolder(folder: string): string {
  return folder === "" ? "" : folderOf(folder);
}

/**
 * True when `path` is `ancestor` itself or sits somewhere under it. This is the guard that stops a folder being
 * dropped into one of its own children, which would detach both halves from the vault.
 */
export function isInside(path: string, ancestor: string): boolean {
  if (ancestor === "") return true;
  return path === ancestor || path.startsWith(`${ancestor}/`);
}

/** A folder may move to any folder that is not itself or beneath it. */
export function canMoveFolder(from: string, into: string): boolean {
  return from !== "" && !isInside(into, from);
}

/**
 * The name the user typed as a vault name: slashes would silently create (or climb into) a folder, so they become
 * dashes, and `.md` is not part of a title — Obsidian hides the extension and so does the tree.
 */
export function cleanName(raw: string): string {
  return raw.trim().replace(/[/\\]/g, "-").replace(/\.md$/i, "").trim();
}

/** The path a rename produces: same folder, new name. A note keeps its `.md`. */
export function renamedPath(path: string, name: string, isNote: boolean): string | undefined {
  const cleaned = cleanName(name);
  if (cleaned === "") return undefined;
  const next = joinPath(folderOf(path), isNote ? `${cleaned}.md` : cleaned);
  return next === path ? undefined : next;
}
