// features/notes/NoteTree.tsx — the vault's folder tree, and the place every row action starts.
//
// Why this exists rather than the flat "one section per folder path" list the first cut rendered: a real Obsidian
// vault is deep (nested folders several levels down) and every folder rendered as the
// own always-open section turned 48 notes into a screen nobody could scan — Kevin: "can use the folder and a bit
// better sorting of the files so its actually properly viewable".
//
// Rules this follows, all of them about being scannable on a phone:
//   - folders before notes at every level, both alphabetical (case-insensitive, numeric-aware so "2026-11-07"
//     sorts before "2026-11-10" instead of after "2026-11-1")
//   - every folder starts closed, so the first screen is the vault's shape — a handful of rows — not its contents
//   - a folder row carries its note count, including notes in sub-folders, so a closed folder still says how much
//     is inside it
//   - opening one folder never moves the others
//   - searching flattens to matching notes: a tree that hides its matches behind collapsed folders is worse than
//     no tree at all
//
// And, since Kevin asked for the actions Obsidian has: right-click (or the "…" button, which is the only way to
// reach it on a phone) opens rename / new / delete for that row, and rows drag onto folders to move. The tree never
// writes anything itself — every action is a callback the screen turns into one vault request, so an error surfaces
// in the screen's own error strip next to what the reader was looking at.
//
// 24 Dec 2026 direction: no inline borders, fills or shadows. Inline renaming uses the shared TextField, search
// results use the shared MediaList, and rows keep a visible keyboard focus ring and a 44px touch target.
import { useState, type DragEvent, type ReactNode } from "react";
import { Card, Icon, IconButton, Inline, MediaList, Stack, Text, TextField } from "../../ui";
import {
  canDrop,
  countNotes,
  noteName,
  ROW_DRAG_TYPE,
  type NoteRowTarget,
  type VaultTreeNode,
} from "./tree";
import type { VaultPage } from "./api/vault";

interface NoteTreeProps {
  root: VaultTreeNode;
  onOpen: (page: VaultPage) => void;
  openingId: string | null;
  /** Path of the note currently open, so its folder opens itself and the open note is visible in the tree. */
  revealPath?: string | undefined;
  /** Id of the note currently open, so its row can be marked. */
  activeId?: string | undefined;
  /** Rename, move and delete are writes: a read-only vault share browses without offering them. */
  canEdit: boolean;
  /** The inline field commits its new name here; renaming is started from the row's context menu. */
  onRenameCommit: (target: NoteRowTarget, name: string) => void;
  onMove: (target: NoteRowTarget, folder: string) => void;
  /** A row asked for its context menu, in client coordinates. The screen owns the menu itself: it must not be
   *  clipped by the sidebar's own scroll box, and the actions it offers are the screen's business. */
  onMenu: (target: NoteRowTarget, x: number, y: number) => void;
  /** Path of the row being renamed in place, if any. The parent owns it so it can match the mutation's result. */
  renaming?: string | undefined;
  onRenameCancel: () => void;
}

const rowButton = {
  all: "unset",
  cursor: "pointer",
  boxSizing: "border-box",
  width: "100%",
} as const;

/** The visible focus ring every custom row keeps (its CSS can only live here because law L2 keeps screens out of
 *  CSS modules, and these rows carry drag/drop behaviour no shared row primitive offers). */
function focusRing(focused: boolean) {
  return focused
    ? { outline: "var(--chrome-ring) solid var(--color-accent)", outlineOffset: "var(--chrome-ring-offset-inset)" }
    : {};
}

/** The inline name field. Enter commits, Escape and blur cancel — a rename that slipped in by tapping away is the
 *  bug people remember, so an empty or unchanged name is simply a cancel. */
function RenameField({
  value,
  onCommit,
  onCancel,
}: {
  value: string;
  onCommit: (name: string) => void;
  onCancel: () => void;
}) {
  const [done, setDone] = useState(false);
  const finish = (name: string) => {
    if (done) return;
    setDone(true);
    if (name.trim() === "" || name === value) onCancel();
    else onCommit(name);
  };
  return (
    <TextField
      hideLabel
      label="New name"
      defaultValue={value}
      autoFocus
      onFocus={(event) => event.currentTarget.select()}
      onKeyDown={(event) => {
        if (event.key === "Enter") {
          event.preventDefault();
          finish(event.currentTarget.value);
        }
        if (event.key === "Escape") {
          event.preventDefault();
          onCancel();
        }
      }}
      onBlur={(event) => finish(event.currentTarget.value)}
      onClick={(event) => event.stopPropagation()}
    />
  );
}

export function NoteTree({
  root,
  onOpen,
  openingId,
  revealPath,
  activeId,
  canEdit,
  onRenameCommit,
  onMove,
  onMenu,
  renaming,
  onRenameCancel,
}: NoteTreeProps) {
  const [open, setOpen] = useState<Set<string>>(new Set());
  // Folders the reader closed by hand. The open note's own folder chain is expanded by derivation, not by an effect —
  // an effect that calls setState on every path change re-renders the whole tree for something that is pure arithmetic,
  // and lint (react-hooks/set-state-in-effect) is right to refuse it.
  const [closed, setClosed] = useState<Set<string>>(new Set());
  const [dragging, setDragging] = useState<NoteRowTarget | null>(null);
  const [dropFolder, setDropFolder] = useState<string | null>(null);
  const [focused, setFocused] = useState<string | null>(null);

  const ancestorsOf = (path: string | undefined) => {
    const set = new Set<string>();
    if (path === undefined || path === "") return set;
    let cut = path.lastIndexOf("/");
    while (cut !== -1) {
      set.add(path.slice(0, cut));
      cut = path.slice(0, cut).lastIndexOf("/");
    }
    return set;
  };
  const revealed = ancestorsOf(revealPath);
  // A row being renamed has to be visible for its field to have somewhere to render: a name field inside a closed
  // folder is an input nobody can type into, and the reader is left wondering why Rename "did nothing".
  const renamingTo = ancestorsOf(renaming);

  const isExpanded = (path: string) =>
    renamingTo.has(path) ? true : revealed.has(path) ? !closed.has(path) : open.has(path);
  const toggle = (path: string) => {
    if (isExpanded(path)) {
      setOpen((current) => {
        const next = new Set(current);
        next.delete(path);
        return next;
      });
      if (revealed.has(path)) setClosed((current) => new Set(current).add(path));
      return;
    }
    setOpen((current) => new Set(current).add(path));
    setClosed((current) => {
      if (!current.has(path)) return current;
      const next = new Set(current);
      next.delete(path);
      return next;
    });
  };
  const expand = (path: string) => {
    setOpen((current) => new Set(current).add(path));
    setClosed((current) => {
      if (!current.has(path)) return current;
      const next = new Set(current);
      next.delete(path);
      return next;
    });
  };

  const startDrag = (event: DragEvent<HTMLElement>, target: NoteRowTarget) => {
    if (!canEdit) return;
    setDragging(target);
    event.dataTransfer.setData(ROW_DRAG_TYPE, JSON.stringify({ kind: target.kind }));
    event.dataTransfer.effectAllowed = "move";
  };

  const dragOver = (event: DragEvent<HTMLElement>, folder: string) => {
    if (dragging === null || !canDrop(dragging, folder)) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = "move";
    setDropFolder(folder);
  };

  const drop = (event: DragEvent<HTMLElement>, folder: string) => {
    if (dragging === null || !canDrop(dragging, folder)) return;
    event.preventDefault();
    event.stopPropagation();
    onMove(dragging, folder);
    setDragging(null);
    setDropFolder(null);
    if (folder !== "") expand(folder);
  };

  const endDrag = () => {
    setDragging(null);
    setDropFolder(null);
  };

  const rowShell = (folder: string, dimmed: boolean) => ({
    display: "flex",
    alignItems: "center",
    gap: "var(--space-4)",
    outline: dropFolder === folder && dragging !== null ? "1px dashed var(--color-accent)" : "none",
    outlineOffset: "-2px",
    opacity: dimmed ? 0.45 : 1,
  });

  const moreButton = (target: NoteRowTarget, label: string) => (
    <IconButton
      icon="more"
      label={`Actions for ${label}`}
      size="inline"
      compact
      onClick={(event) => {
        const rect = event.currentTarget.getBoundingClientRect();
        onMenu(target, rect.right - 8, rect.bottom + 4);
      }}
    />
  );

  const rows: ReactNode[] = [];
  const walk = (node: VaultTreeNode, depth: number) => {
    for (const folder of node.folders) {
      const expanded = isExpanded(folder.path);
      const target: NoteRowTarget = { kind: "folder", path: folder.path };
      const folderKey = `folder-button:${folder.path}`;
      rows.push(
        <div
          key={`folder:${folder.path}`}
          role="treeitem"
          aria-expanded={expanded}
          draggable={canEdit}
          onDragStart={(event) => startDrag(event, target)}
          onDragEnd={endDrag}
          onDragOver={(event) => dragOver(event, folder.path)}
          onDragLeave={() => setDropFolder((current) => (current === folder.path ? null : current))}
          onDrop={(event) => drop(event, folder.path)}
          onContextMenu={(event) => {
            if (!canEdit) return;
            event.preventDefault();
            onMenu(target, event.clientX, event.clientY);
          }}
          style={rowShell(folder.path, dragging !== null && !canDrop(dragging, folder.path))}
        >
          {renaming === folder.path ? (
            <Inline gap={4} align="center" wrap>
              <span style={{ display: "inline-flex", paddingLeft: `calc(var(--space-8) * ${depth})` }}>
                {expanded ? <Icon name="expanded" size="inline" /> : <Icon name="disclosure" size="inline" />}
              </span>
              <div style={{ flex: 1, minWidth: 0 }}>
                <RenameField value={folder.name} onCommit={(next) => onRenameCommit(target, next)} onCancel={onRenameCancel} />
              </div>
              <Text as="span" size="11" muted>
                {countNotes(folder)}
              </Text>
            </Inline>
          ) : (
            <>
              <button
                type="button"
                aria-expanded={expanded}
                aria-label={`${folder.name} folder`}
                onClick={() => toggle(folder.path)}
                onFocus={() => setFocused(folderKey)}
                onBlur={() => setFocused(null)}
                style={{
                  ...rowButton,
                  ...focusRing(focused === folderKey),
                  display: "flex",
                  alignItems: "center",
                  gap: "var(--space-8)",
                  flex: 1,
                  minWidth: 0,
                  minHeight: "var(--chrome-touch-min)",
                  padding: "var(--space-12) 0",
                  paddingLeft: `calc(var(--space-8) * ${depth})`,
                }}
              >
                {expanded ? <Icon name="expanded" size="inline" /> : <Icon name="disclosure" size="inline" />}
                <Text as="span" size="14">
                  {folder.name}
                </Text>
                <span style={{ marginLeft: "auto", display: "inline-flex" }}>
                  <Text as="span" size="11" muted>
                    {countNotes(folder)}
                  </Text>
                </span>
              </button>
              {canEdit ? moreButton(target, folder.name) : null}
            </>
          )}
        </div>,
      );
      if (expanded) walk(folder, depth + 1);
    }
    for (const note of node.notes) {
      const opening = openingId === note.id;
      const active = activeId === note.id;
      const target: NoteRowTarget = { kind: "note", page: note };
      const name = noteName(note);
      const noteKey = `note-button:${note.id}`;
      rows.push(
        <div
          key={`note:${note.id}`}
          role="treeitem"
          aria-current={active ? "true" : undefined}
          draggable={canEdit}
          onDragStart={(event) => startDrag(event, target)}
          onDragEnd={endDrag}
          onContextMenu={(event) => {
            if (!canEdit) return;
            event.preventDefault();
            onMenu(target, event.clientX, event.clientY);
          }}
          style={{
            display: "flex",
            alignItems: "center",
            gap: "var(--space-4)",
            opacity: dragging !== null && dragging.kind === "note" && dragging.page.id === note.id ? 0.4 : 1,
          }}
        >
          {renaming === note.path ? (
            <div style={{ flex: 1, minWidth: 0, padding: "var(--space-8) 0", paddingLeft: `calc(var(--space-8) * ${depth})` }}>
              <RenameField value={name} onCommit={(next) => onRenameCommit(target, next)} onCancel={onRenameCancel} />
            </div>
          ) : (
            <button
              type="button"
              disabled={opening}
              onClick={() => onOpen(note)}
              onFocus={() => setFocused(noteKey)}
              onBlur={() => setFocused(null)}
              style={{
                ...rowButton,
                ...focusRing(focused === noteKey),
                cursor: opening ? "default" : "pointer",
                display: "block",
                flex: 1,
                minWidth: 0,
                minHeight: "var(--chrome-touch-min)",
                padding: "var(--space-8)",
                paddingLeft: `calc(var(--space-8) * ${depth} + var(--space-24))`,
                color: active ? "var(--color-accent)" : "var(--color-text)",
              }}
            >
              <Stack gap={4}>
                <Text size="14">{opening ? `${name} — opening…` : name}</Text>
                <Text size="11" muted>
                  {new Date(note.modified).toLocaleDateString()} · {Math.max(1, Math.round(note.size / 1024))} kB
                </Text>
              </Stack>
            </button>
          )}
          {canEdit ? moreButton(target, name) : null}
        </div>,
      );
    }
  };
  walk(root, 0);

  return (
    <div role="tree" aria-label="Vault">
      {dragging === null ? null : (
        <div
          onDragOver={(event) => dragOver(event, "")}
          onDragLeave={() => setDropFolder((current) => (current === "" ? null : current))}
          onDrop={(event) => drop(event, "")}
          style={{
            marginBottom: "var(--space-8)",
            outline: dropFolder === "" ? "1px dashed var(--color-accent)" : "none",
            outlineOffset: "-1px",
            opacity: dragging.kind === "folder" && !canDrop(dragging, "") ? 0.4 : 1,
          }}
        >
          <Card>
            <Text size="11" muted>
              Drop here to move to the vault root
            </Text>
          </Card>
        </div>
      )}
      {rows}
    </div>
  );
}

/** Search results: a flat, path-labelled list drawn with the shared media rows. Deliberately not a filtered tree —
 *  see this file's header. */
export function NoteSearchResults({ notes, onOpen, openingId }: { notes: VaultPage[]; onOpen: (page: VaultPage) => void; openingId: string | null }) {
  return (
    <MediaList
      items={notes.map((note) => ({
        id: note.id,
        title: openingId === note.id ? `${noteName(note)} — opening…` : noteName(note),
        subtitle: note.path,
        coverUrl: "",
        leadingIcon: "note",
        onClick: () => onOpen(note),
      }))}
    />
  );
}
