// features/notes/screens/NotesScreen.tsx — the real Notes body (plan docs/rewrite-progress.md §2.7).
//
// **This screen was pointed at the wrong backend in its first cut.** It used `/api/wiki` (a server-side wiki
// store that starts empty and holds nothing from Obsidian), which is why Kevin saw "No notes yet" while his vault
// sat there with 48 items — the vault is a *library* of kind `vault`, served by `/api/documents` +
// `/api/vaults/.../pages`. Both were called "wiki" in the code; they are unrelated. `api/vault.ts` carries the
// full endpoint notes.
//
// What it is now: his real Obsidian vault, read and written in place.
//   - every folder and markdown note in the vault, as a collapsible tree, searchable by path
//   - open → edit → save, with the server's file revision round-tripped (a note edited in Obsidian or on another
//     device while it is open here refuses the save instead of overwriting, and says so)
//   - new note into any folder, new folder anywhere, rename and move any row (drag a row onto a folder, or onto the
//     "vault root" drop zone), all through the vault's own filesystem through the writer
//   - delete = move a note *or a whole folder* into the vault's own hidden `.trash`, recoverable in Obsidian
//   - the notes sidebar is draggable on desktop and its width is remembered, because a vault with names like
//     a long note title needs more than 300px and one with short names needs less
//
// Still left out, and worth naming rather than pretending otherwise: Obsidian's wikilinks/tags/properties/
// backlinks/graph (the legacy app renders all of these and has `/api/documents/<lib>/backlinks|tags|properties|
// graph` behind it), image attachments in notes, and a rendered markdown preview — this is a plain-text editor,
// which is what Obsidian's own source mode is. Non-markdown files in the vault (images, PDFs) are listed nowhere
// and untouched here: `api/vault.ts`'s `listEntries` filters to entries the server minted a `text_url` for.
//
// A move does not rewrite the `[[wikilinks]]` that pointed at the old path. Obsidian only rewrites those when *it*
// performs the rename; the server's move is a filesystem rename, so a moved note is reachable only through its new
// path until a link is edited. Better to say so here than to let it surprise someone mid-vault-reorganise.
import { useEffect, useMemo, useRef, useState } from "react";
import { Check, FilePlus, FolderPlus, Pencil, Trash2 } from "lucide-react";
import {
  Page,
  Stack,
  Inline,
  Text,
  Heading,
  Button,
  TextField,
  TextArea,
  SearchField,
  Async,
  EmptyState,
  IconButton,
  ContextMenu,
  type ContextMenuItem,
} from "../../../ui";
import { useVaultEntries, useVaultLibrary, useNotesMutations, loadPage } from "../useNotes";
import { messageFromError } from "../../settings/api/accounts";
import { NoteTree, NoteSearchResults } from "../NoteTree";
import {
  buildTree,
  canMoveFolder,
  cleanName,
  countNotes,
  findFolder,
  folderOf,
  isInside,
  joinPath,
  noteName,
  renamedPath,
  type NoteRowTarget,
} from "../tree";
import { Markdown } from "../markdown";
import { isVaultPage, type VaultEntry, type VaultPage } from "../api/vault";
import { useShellVariant } from "../../../shell/ShellVariant";
import { Drafts, type DraftScope } from "../drafts";

type Selection = { kind: "existing"; page: VaultPage; folder: string; name: string } | { kind: "new"; folder: string } | null;

const WIDTH_KEY = "mochil.notes.sidebarWidth";
const MIN_WIDTH = 220;
const MAX_WIDTH = 560;

/** A note being written has no path yet, so its draft is keyed by the folder it would be created in. */
function rememberedWidth(): number {
  if (typeof localStorage === "undefined") return 300;
  const saved = Number(localStorage.getItem(WIDTH_KEY));
  return Number.isFinite(saved) && saved >= MIN_WIDTH && saved <= MAX_WIDTH ? saved : 300;
}

export function NotesScreen() {
  const library = useVaultLibrary();
  // No vault library configured at all is a real, explainable state, not an error: Settings → Libraries is where
  // one gets added, and pointing there beats an empty screen with no explanation. Split out from the body so every
  // hook and handler below knows its library is a string instead of re-proving it at each call site.
  if (library === undefined) {
    return (
      <Page>
        <Stack gap={16}>
          <Heading level={1}>Notes</Heading>
          <EmptyState message="No vault library is set up on this server. Add one in Settings → Libraries — a folder of markdown files, which is what an Obsidian vault is." />
        </Stack>
      </Page>
    );
  }
  return <NotesScreenBody library={library} />;
}

function NotesScreenBody({ library }: { library: string }) {
  const entriesQuery = useVaultEntries(library);
  const mutations = useNotesMutations();
  const variant = useShellVariant();
  const [selection, setSelection] = useState<Selection>(null);
  const [content, setContent] = useState("");
  const [revision, setRevision] = useState("");
  const [dirty, setDirty] = useState(false);
  // A note's typed body belongs to the note, not to the view: leaving it and coming back must not discard it.
  // Drafts live per path for the life of the screen and are cleared by a successful save.
  const drafts = useRef(new Drafts());
  // Only the newest open may write into the editor. Without this, a slow note opened first lands last and replaces
  // whatever was opened — and typed — after it.
  const openTicket = useRef(0);
  // A mutation's completion handler captured the selection of the render that started it; the note that is open
  // when it finishes is the one a stale capture gets wrong.
  const liveSelection = useRef<Selection>(null);
  useEffect(() => {
    liveSelection.current = selection;
  }, [selection]);
  const [search, setSearch] = useState("");
  // The entry list carries metadata only, so opening a note fetches its body — a real gap between click and
  // editor that needs its own state.
  const [openingId, setOpeningId] = useState<string | null>(null);
  const [openError, setOpenError] = useState<string | null>(null);
  const [confirmingDelete, setConfirmingDelete] = useState(false);
  const [writable, setWritable] = useState(true);
  // Obsidian opens notes in read mode and edits on demand; so does this. Read mode is the default because most
  // visits are reading, and it is the only mode that can render images and wikilinks at all.
  const [editing, setEditing] = useState(false);
  const [newFolder, setNewFolder] = useState("");
  const [newName, setNewName] = useState("");
  // Row work that is not about the open note: which row has its name field open, which folder is about to be
  // trashed (with what it would take along), and which folder is getting a new sub-folder typed into it.
  const [renaming, setRenaming] = useState<string | undefined>(undefined);
  const [pendingDelete, setPendingDelete] = useState<
    { kind: "note"; page: VaultPage } | { kind: "folder"; path: string; notes: number } | null
  >(null);
  const [creatingFolder, setCreatingFolder] = useState<{ parent: string; name: string } | null>(null);
  // A row's context menu: which row, and where the click landed. Rendered by the screen rather than the tree so
  // the sidebar's own scroll box cannot clip it, and so every choice it offers is a call the screen can make.
  const [menu, setMenu] = useState<{ x: number; y: number; target: NoteRowTarget } | null>(null);
  const body = useRef<HTMLDivElement | null>(null);
  const [sidebarWidth, setSidebarWidth] = useState(rememberedWidth);
  const [resize, setResize] = useState<{ startX: number; startWidth: number } | null>(null);

  const entries: VaultEntry[] = useMemo(() => entriesQuery.data ?? [], [entriesQuery.data]);
  // Assets (images, PDFs) are in the list too — only markdown is a note.
  const pages = useMemo(() => entries.filter(isVaultPage), [entries]);
  const folderPaths = useMemo(
    () => (entriesQuery.data ?? []).flatMap((entry) => ("kind" in entry && entry.kind === "folder" ? [entry.path] : [])),
    [entriesQuery.data],
  );
  const tree = useMemo(() => buildTree(folderPaths, pages), [folderPaths, pages]);
  const folders = useMemo(() => {
    const set = new Set<string>([""]);
    for (const page of pages) {
      const folder = folderOf(page.path);
      set.add(folder);
      // Offer every ancestor too, so a note can be filed in Agent/default without typing the whole path.
      let cut = folder.lastIndexOf("/");
      while (cut !== -1) {
        set.add(folder.slice(0, cut));
        cut = folder.slice(0, cut).lastIndexOf("/");
      }
    }
    return [...set].sort();
  }, [pages]);

  const visible = search.trim() === "" ? pages : pages.filter((page) => page.path.toLowerCase().includes(search.trim().toLowerCase()));

  // Dragging the divider is a window-level gesture: the pointer leaves the 10px handle immediately, and a handle
  // that only listens on itself stops following the pointer the moment the reader moves faster than the redraw.
  useEffect(() => {
    if (resize === null) return;
    const onMove = (event: PointerEvent) => {
      const next = Math.min(MAX_WIDTH, Math.max(MIN_WIDTH, resize.startWidth + event.clientX - resize.startX));
      setSidebarWidth(next);
      localStorage.setItem(WIDTH_KEY, String(Math.round(next)));
    };
    const onUp = () => setResize(null);
    window.addEventListener("pointermove", onMove);
    window.addEventListener("pointerup", onUp);
    return () => {
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("pointerup", onUp);
    };
  }, [resize]);

  /** Keeps an unsaved body when the reader moves elsewhere, so returning to that note restores it. */
  const draftScope = (open: Selection): DraftScope =>
    open?.kind === "existing" ? { kind: "existing", path: open.page.path } : open?.kind === "new" ? { kind: "new", folder: open.folder } : null;

  const stashDraft = () => {
    if (dirty) drafts.current.stash(draftScope(selection), content);
  };

  const openPage = (page: VaultPage) => {
    stashDraft();
    const ticket = openTicket.current + 1;
    openTicket.current = ticket;
    setOpeningId(page.id);
    setOpenError(null);
    // An armed delete for some other row must not survive a visit to a note: one click on it would otherwise
    // trash something the reader has since forgotten about.
    setPendingDelete(null);
    loadPage(page.text_url)
      .then((text) => {
        if (openTicket.current !== ticket) return; // a newer open won; this response is stale
        const draft = drafts.current.read({ kind: "existing", path: page.path });
        setSelection({ kind: "existing", page, folder: folderOf(page.path), name: noteName(page) });
        setContent(draft ?? text.content);
        setRevision(text.editRevision);
        setWritable(text.writable);
        setDirty(draft !== undefined);
        setEditing(draft !== undefined);
        setConfirmingDelete(false);
        setRenaming(undefined);
        mutations.reset();
      })
      .catch((error: unknown) => {
        if (openTicket.current === ticket) setOpenError(messageFromError(error));
      })
      .finally(() => {
        if (openTicket.current === ticket) setOpeningId(null);
      });
  };

  const openNew = (folder = "") => {
    stashDraft();
    openTicket.current += 1; // a note still loading must not land on the new one
    const draft = drafts.current.read({ kind: "new", folder });
    setOpeningId(null);
    setOpenError(null);
    setPendingDelete(null);
    setSelection({ kind: "new", folder });
    setNewFolder(folder);
    setNewName("");
    setContent(draft ?? "");
    setDirty(draft !== undefined);
    setEditing(true);
    setConfirmingDelete(false);
    setRenaming(undefined);
    mutations.reset();
  };

  const close = () => {
    stashDraft();
    closeWithoutStash();
  };

  /** Leaves the reader without touching drafts — for the paths that have already deleted the one that mattered. */
  const closeWithoutStash = () => {
    openTicket.current += 1;
    setOpeningId(null);
    setSelection(null);
    setRenaming(undefined);
    mutations.reset();
  };

  /** A row whose file or folder no longer exists at the path the reader is looking at has to stop being "open". */
  const closeIfTouched = (path: string) => {
    const open = liveSelection.current;
    if (open?.kind === "existing" && isInside(open.page.path, path)) close();
  };

  const commitRename = (target: NoteRowTarget, name: string) => {
    setRenaming(undefined);
    const from = target.kind === "note" ? target.page.path : target.path;
    const path = renamedPath(from, name, target.kind === "note");
    if (path === undefined) return;
    if (target.kind === "note") {
      mutations.moveRow({ library, page: target.page, path }, () => closeIfTouched(from));
      return;
    }
    mutations.moveFolderRow({ library, from, path }, () => closeIfTouched(from));
  };

  const moveRow = (target: NoteRowTarget, folder: string) => {
    if (target.kind === "note") {
      const name = target.page.path.split("/").pop() ?? target.page.path;
      const path = joinPath(folder, name);
      if (path === target.page.path) return;
      mutations.moveRow({ library, page: target.page, path }, () => closeIfTouched(target.page.path));
      return;
    }
    if (!canMoveFolder(target.path, folder)) return;
    const name = target.path.split("/").pop() ?? target.path;
    const path = joinPath(folder, name);
    mutations.moveFolderRow({ library, from: target.path, path }, () => closeIfTouched(target.path));
  };

  // Nothing in the vault is deleted on one click, whether it is a note or a folder: the menu only arms a
  // confirmation strip in the sidebar that names what would go and how much of it. Both land in the vault's own
  // .trash, so the answer is "undoable", not "gone" — but the habit of a second look is what keeps it that way.
  const deleteRow = (target: NoteRowTarget) => {
    if (target.kind === "note") {
      setPendingDelete({ kind: "note", page: target.page });
      return;
    }
    const node = findFolder(tree, target.path);
    setPendingDelete({ kind: "folder", path: target.path, notes: node === undefined ? 0 : countNotes(node) });
  };

  const confirmDelete = () => {
    if (pendingDelete === null) return;
    const target = pendingDelete;
    setPendingDelete(null);
    if (target.kind === "note") {
      mutations.removeRow({ library, page: target.page }, () => closeIfTouched(target.page.path));
      return;
    }
    mutations.removeFolder({ library, path: target.path }, () => closeIfTouched(target.path));
  };

  /** What a row's context menu offers. "Here" means inside this folder, or beside this note. */
  const menuRequest = (chosen: { x: number; y: number; target: NoteRowTarget }) => {
    const items: ContextMenuItem[] = [
      { id: "new-note", label: "New note here", icon: <FilePlus size={14} aria-hidden="true" /> },
      { id: "new-folder", label: "New folder here", icon: <FolderPlus size={14} aria-hidden="true" /> },
      { id: "rename", label: "Rename", section: "This row", icon: <Pencil size={14} aria-hidden="true" /> },
      {
        id: "delete",
        label: chosen.target.kind === "note" ? "Delete note" : "Delete folder",
        danger: true,
        icon: <Trash2 size={14} aria-hidden="true" />,
      },
    ];
    return {
      x: chosen.x,
      y: chosen.y,
      title: chosen.target.kind === "note" ? noteName(chosen.target.page) : chosen.target.path,
      items,
    };
  };

  const runMenu = (id: string, target: NoteRowTarget) => {
    setMenu(null);
    const folder = target.kind === "folder" ? target.path : folderOf(target.page.path);
    if (id === "new-note") openNew(folder);
    if (id === "new-folder") setCreatingFolder({ parent: folder, name: "" });
    if (id === "rename") setRenaming(target.kind === "note" ? target.page.path : target.path);
    if (id === "delete") deleteRow(target);
  };

  const createFolder = () => {
    if (creatingFolder === null) return;
    const name = cleanName(creatingFolder.name);
    if (name === "") return;
    mutations.addFolder({ library, path: joinPath(creatingFolder.parent, name) }, () => setCreatingFolder(null));
  };

  const save = () => {
    if (selection === null) return;
    if (selection.kind === "new") {
      const folder = newFolder.trim().replace(/^\/+|\/+$/g, "");
      const name = cleanName(newName);
      if (name === "") return;
      mutations.create({ library, path: joinPath(folder, `${name}.md`), content }, () => {
        drafts.current.clear({ kind: "new", folder });
        closeWithoutStash();
      });
      return;
    }
    mutations.save({ library, itemId: selection.page.id, content, revision }, (next) => {
      drafts.current.clear({ kind: "existing", path: selection.page.path });
      setRevision(next);
      setDirty(false);
    });
  };

  const canSave = selection !== null && (selection.kind === "new" ? newName.trim() !== "" : dirty);
  const reader = selection === null ? null : (() => {
    const isNew = selection.kind === "new";
    const heading = isNew ? "New note" : noteName(selection.page);
    const location = isNew ? (newFolder === "" ? "Vault root" : newFolder) : folderOf(selection.page.path) || "Vault root";
    return (
      <Stack gap={16}>
        {/* Sticky, because a long note scrolls for screens and the actions must not scroll away with it. */}
        <div style={{ position: "sticky", top: 0, zIndex: 2, background: "var(--color-bg)", paddingBottom: "var(--space-8)" }}>
          <Inline justify="space-between" align="center">
            <Stack gap={4}>
              <Heading>{heading}</Heading>
              <Text size="12" muted>
                {location}
                {dirty && !isNew ? " · unsaved changes" : ""}
              </Text>
            </Stack>
            {/* One action cluster, in the order the reader needs them: keep the work, then change the mode, then
                destroy. Delete used to sit alone under the body, screens away from Edit and next to the Save button
                it must never be mistaken for. */}
            <Inline gap={8}>
              {canSave && (
                <Button disabled={mutations.isPending || !writable} onClick={save}>
                  {isNew ? "Create" : "Save"}
                </Button>
              )}
              {!isNew && writable && (
                // A pencil rather than the words "Edit"/"Done": it is the one control in this cluster whose meaning
                // is universal, and it sits beside a Delete icon, so a text button made the row read as two styles.
                // The label still changes with the state for anyone not using the glyph.
                <IconButton
                  icon={editing ? Check : Pencil}
                  label={editing ? "Finish editing" : "Edit note"}
                  active={editing}
                  onClick={() => setEditing((current) => !current)}
                />
              )}
              {!isNew && writable && (
                <IconButton
                  icon={Trash2}
                  label={confirmingDelete ? "Cancel delete" : "Delete note"}
                  active={confirmingDelete}
                  onClick={() => setConfirmingDelete((current) => !current)}
                />
              )}
              {variant !== "desktop" && (
                <Button variant="secondary" onClick={close}>
                  Back
                </Button>
              )}
            </Inline>
          </Inline>
          {confirmingDelete && selection.kind === "existing" && (
            <Inline gap={8} align="center">
              <Text size="13">Move this note to the vault's .trash?</Text>
              <Button variant="secondary" onClick={() => setConfirmingDelete(false)}>
                Cancel
              </Button>
              <Button
                disabled={mutations.isPending}
                onClick={() => mutations.remove({ library, itemId: selection.page.id, revision }, close)}
              >
                Move to trash
              </Button>
            </Inline>
          )}
        </div>

        {isNew && (
          <>
            <TextField label="Title" value={newName} onChange={(event) => setNewName(event.target.value)} />
            <TextField
              label="Folder (blank for the vault root)"
              value={newFolder}
              onChange={(event) => setNewFolder(event.target.value)}
              list="notes-folders"
            />
            <datalist id="notes-folders">
              {folders.map((folder) => (
                <option key={folder || "__root__"} value={folder} />
              ))}
            </datalist>
          </>
        )}

        {editing ? (
          <TextArea
            label="Markdown"
            rows={20}
            value={content}
            readOnly={!writable}
            onChange={(event) => {
              setContent(event.target.value);
              setDirty(true);
            }}
          />
        ) : (
          // Any unbroken token (a JWT, a path, a hash) is allowed to break mid-word inside a note: the alternative is
          // a paragraph that pushes the whole screen sideways, which is what a note full of keys did.
          <div style={{ overflowWrap: "anywhere", maxWidth: "100%" }}>
            {content.trim() === "" ? (
              <Text size="13" muted>
                This note is empty{writable ? " — press Edit to start writing." : "."}
              </Text>
            ) : (
              <Markdown
                source={content}
                context={{
                  noteFolder: folderOf(selection.kind === "existing" ? selection.page.path : ""),
                  entries,
                  onOpenNote: openPage,
                }}
              />
            )}
          </div>
        )}

        {!writable && (
          <Text size="13" tone="error">
            This vault is read-only for your account, so notes open but cannot be changed here.
          </Text>
        )}

        {mutations.error !== null && (
          <Text size="13" tone="error">
            {messageFromError(mutations.error)}
          </Text>
        )}

        {!isNew && (
          <Text size="11" muted>
            Saving writes straight into the vault folder, so Obsidian picks the change up on its next sync. A note
            edited somewhere else while it is open here is refused rather than overwritten.
          </Text>
        )}
      </Stack>
    );
  })();

  const explorer = (
    <Stack gap={12}>
      <Inline justify="space-between" align="center">
        <Heading level={1}>Notes</Heading>
        <Inline gap={4}>
          <IconButton
            icon={FolderPlus}
            label="New folder"
            active={creatingFolder !== null}
            onClick={() => setCreatingFolder(creatingFolder === null ? { parent: "", name: "" } : null)}
          />
          <Button variant="primary" onClick={() => openNew()}>
            New note
          </Button>
        </Inline>
      </Inline>
      <SearchField value={search} onChange={setSearch} placeholder="Search notes" />
      {creatingFolder !== null && (
        <Stack gap={8}>
          <TextField
            label={creatingFolder.parent === "" ? "New folder in the vault root" : `New folder in ${creatingFolder.parent}`}
            value={creatingFolder.name}
            onChange={(event) => setCreatingFolder({ ...creatingFolder, name: event.target.value })}
          />
          <Inline gap={8}>
            <Button disabled={mutations.isPending || cleanName(creatingFolder.name) === ""} onClick={createFolder}>
              Create folder
            </Button>
            <Button variant="secondary" onClick={() => setCreatingFolder(null)}>
              Cancel
            </Button>
          </Inline>
        </Stack>
      )}
      {pendingDelete === null ? null : (
        <Stack gap={8}>
          <Text size="13">
            {pendingDelete.kind === "note"
              ? `Move “${noteName(pendingDelete.page)}” to the vault's .trash?`
              : `Move “${pendingDelete.path}” and its ${pendingDelete.notes} note${pendingDelete.notes === 1 ? "" : "s"} to the vault's .trash?`}
          </Text>
          <Inline gap={8}>
            <Button disabled={mutations.isPending} onClick={confirmDelete}>
              Move to trash
            </Button>
            <Button variant="secondary" onClick={() => setPendingDelete(null)}>
              Cancel
            </Button>
          </Inline>
        </Stack>
      )}
      {/* Row actions happen with the reader empty more often than not, so a failed rename/move/delete has to be
          reportable from the sidebar too — the reader's copy of this message is not on screen at that moment. */}
      {mutations.error !== null && (
        <Text size="13" tone="error">
          {messageFromError(mutations.error)}
        </Text>
      )}
      <Async
        query={entriesQuery}
        empty={() => pages.length === 0}
        emptyMessage="This vault has no markdown notes yet — start one with New note."
      >
        {() => (
          <Stack gap={16}>
            {search.trim() !== "" ? (
              visible.length === 0 ? (
                <Text size="13" muted>
                  No notes match “{search.trim()}”.
                </Text>
              ) : (
                <NoteSearchResults notes={visible} onOpen={openPage} openingId={openingId} />
              )
            ) : (
              <NoteTree
                root={tree}
                onOpen={openPage}
                openingId={openingId}
                revealPath={selection?.kind === "existing" ? selection.page.path : undefined}
                activeId={selection?.kind === "existing" ? selection.page.id : undefined}
                canEdit={writable}
                onRenameCommit={commitRename}
                onRenameCancel={() => setRenaming(undefined)}
                onMove={moveRow}
                onMenu={(target, x, y) => setMenu({ target, x, y })}
                renaming={renaming}
              />
            )}
          </Stack>
        )}
      </Async>
    </Stack>
  );

  // Desktop: the vault's folders stay beside the note, the way they do in the app that owns the vault. Opening a note no
  // longer costs the list, so there is nothing to go "back" to. A phone keeps the one-column flow — a tree next to a
  // note is two columns of nothing.
  const page =
    variant === "desktop" ? (
      <Page wide>
        <div style={{ display: "flex", alignItems: "flex-start" }}>
          <div
            style={{
              width: sidebarWidth,
              flexShrink: 0,
              position: "sticky",
              top: 0,
              maxHeight: "calc(var(--vvh, 100vh) - 140px)",
              overflowY: "auto",
              paddingRight: "var(--space-8)",
            }}
          >
            {explorer}
          </div>
          {/* The divider is the handle. 10px is wide enough to grab without a hit-target the width of a border. */}
          <div
            role="separator"
            aria-orientation="vertical"
            aria-label="Resize the notes sidebar"
            onPointerDown={(event) => {
              event.preventDefault();
              setResize({ startX: event.clientX, startWidth: sidebarWidth });
            }}
            style={{
              width: 10,
              flexShrink: 0,
              alignSelf: "stretch",
              cursor: "col-resize",
              borderLeft: "1px solid var(--color-line)",
              marginRight: "var(--space-16)",
              background: resize === null ? "transparent" : "var(--color-wash)",
            }}
          />
          <div style={{ flex: 1, minWidth: 0 }}>
            {reader ?? <EmptyState message="Pick a note on the left, or start a new one." />}
          </div>
        </div>
      </Page>
    ) : (
      <Page>{reader ?? explorer}</Page>
    );

  return (
    <div ref={body} style={{ position: "relative" }}>
      {/* A failed open has to be visible in every layout. Rendered inside the explorer it disappears exactly when a
          note is already open on a phone, which is when a dead wikilink or a 404 tap most often lands. */}
      {openError !== null && (
        <Text size="13" tone="error">
          {openError}
        </Text>
      )}
      {page}
      {menu === null ? null : (
        <ContextMenu
          container={body}
          request={menuRequest(menu)}
          onClose={() => setMenu(null)}
          onSelect={(id) => runMenu(id, menu.target)}
        />
      )}
    </div>
  );
}
