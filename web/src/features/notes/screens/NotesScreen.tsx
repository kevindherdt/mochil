// features/notes/screens/NotesScreen.tsx — the real Notes body (plan docs/rewrite-progress.md §2.7). Was a pure
// stub (`<StubScreen title="Notes" />`) until this slice — the last one left in Phase 2's screen list.
//
// Scope, said plainly rather than left for someone to discover later: "Notes" in the mock-up's nav label and
// the plan's own checklist line ("wiki, vault, documents, editor") names four things. This slice ships the wiki
// half only — folders, pages, create/edit/save/delete, against the real, already-shipped `/api/wiki` CRUD API
// (internal/web/wiki_http.go) — because it is the one with an actual editor to build. Left out, each a real gap:
//   - Trash/restore/purge and page history/backlinks: `/api/wiki` already supports all of this
//     (`wiki_http.go`'s `history`/`backlinks`/`restore`/`purge`/`restore-version` routes); this slice's `remove`
//     is the plain soft-delete only, with no Trash view to see or recover what was deleted.
//   - "Vault"/"Documents": a different, read-only library kind with its own `/api/documents` API for browsing
//     files already imported into a library — that is a Library-screen concern (more BookCard/MediaGrid than
//     editor), not something this CRUD screen should grow a second, unrelated mode to cover.
// There was no mock-up to match for this screen (checked `docs/ui-overhaul-plan.md` and the mockups directory —
// only the nav label exists, no visual spec), so this is a plain, functional first pass in the app's existing
// primitive language, not a guess at a design nobody asked for.
import { useState } from "react";
import { Page, Stack, Inline, Text, Heading, Button, TextField, TextArea, Async } from "../../../ui";
import { useNotesPages, useNotesMutations } from "../useNotes";
import { messageFromError } from "../../settings/api/accounts";
import { getPage, type WikiPage } from "../api/wiki";

type Selection = { kind: "existing"; page: WikiPage } | { kind: "new" } | null;

function groupByFolder(pages: WikiPage[]): Map<string, WikiPage[]> {
  const groups = new Map<string, WikiPage[]>();
  for (const page of [...pages].sort((a, b) => b.updated_at.localeCompare(a.updated_at))) {
    const key = page.folder ?? "";
    const bucket = groups.get(key);
    if (bucket) bucket.push(page);
    else groups.set(key, [page]);
  }
  return groups;
}

export function NotesScreen() {
  const pagesQuery = useNotesPages();
  const mutations = useNotesMutations();
  const [selection, setSelection] = useState<Selection>(null);
  const [title, setTitle] = useState("");
  const [folder, setFolder] = useState("");
  const [content, setContent] = useState("");
  const [confirmingDelete, setConfirmingDelete] = useState(false);
  // The list (`GET /api/wiki`) answers with every page's content stripped — opening one for editing has to
  // re-fetch it by id first (api/wiki.ts's own header comment explains why), so there is a real gap between
  // "clicked" and "editor open" that needs its own loading/error state, not just the list query's.
  const [openingId, setOpeningId] = useState<string | null>(null);
  const [openError, setOpenError] = useState<string | null>(null);

  const openPage = (summary: WikiPage) => {
    setOpeningId(summary.id);
    setOpenError(null);
    getPage(summary.id)
      .then((page) => {
        setSelection({ kind: "existing", page });
        setTitle(page.title);
        setFolder(page.folder ?? "");
        setContent(page.content);
        setConfirmingDelete(false);
        mutations.reset();
      })
      .catch((error: unknown) => setOpenError(messageFromError(error)))
      .finally(() => setOpeningId(null));
  };

  const reopenSaved = (page: WikiPage) => {
    setSelection({ kind: "existing", page });
    setTitle(page.title);
    setFolder(page.folder ?? "");
    setContent(page.content);
    setConfirmingDelete(false);
  };

  const openNew = () => {
    setSelection({ kind: "new" });
    setTitle("");
    setFolder("");
    setContent("");
    setConfirmingDelete(false);
    mutations.reset();
  };

  const close = () => {
    setSelection(null);
    mutations.reset();
  };

  if (selection !== null) {
    const isNew = selection.kind === "new";
    return (
      <Page>
        <Stack gap={16}>
          <Inline justify="space-between" align="center">
            <Heading size="18">{isNew ? "New note" : "Edit note"}</Heading>
            <Button variant="secondary" onClick={close}>
              Back
            </Button>
          </Inline>
          <TextField label="Title" value={title} onChange={(event) => setTitle(event.target.value)} />
          <TextField label="Folder (optional)" value={folder} onChange={(event) => setFolder(event.target.value)} />
          <TextArea label="Content" rows={14} value={content} onChange={(event) => setContent(event.target.value)} />
          {mutations.error !== null && (
            <Text size="13" tone="error">
              {messageFromError(mutations.error)}
            </Text>
          )}
          <Inline gap={8}>
            <Button
              variant="primary"
              disabled={title.trim() === "" || mutations.isPending}
              onClick={() => {
                if (isNew) {
                  mutations.create({ title: title.trim(), folder: folder.trim(), content }, (page) => reopenSaved(page));
                } else if (selection.kind === "existing") {
                  const { page } = selection;
                  mutations.save(
                    { id: page.id, title: title.trim(), folder: folder.trim(), content, expectedRevision: page.revision },
                    close,
                  );
                }
              }}
            >
              Save
            </Button>
            {!isNew && selection.kind === "existing" && (
              <>
                {confirmingDelete ? (
                  <>
                    <Text size="13">Delete this note?</Text>
                    <Button variant="secondary" onClick={() => setConfirmingDelete(false)}>
                      Cancel
                    </Button>
                    <Button
                      variant="primary"
                      disabled={mutations.isPending}
                      onClick={() => mutations.remove({ id: selection.page.id, expectedRevision: selection.page.revision }, close)}
                    >
                      Confirm delete
                    </Button>
                  </>
                ) : (
                  <Button variant="secondary" onClick={() => setConfirmingDelete(true)}>
                    Delete
                  </Button>
                )}
              </>
            )}
          </Inline>
        </Stack>
      </Page>
    );
  }

  return (
    <Page>
      <Stack gap={16}>
        <Inline justify="space-between" align="center">
          <Heading size="18">Notes</Heading>
          <Button variant="primary" onClick={openNew}>
            New note
          </Button>
        </Inline>
        <Async
          query={pagesQuery}
          empty={(pages) => pages.length === 0}
          emptyMessage="No notes yet — start one with New note."
        >
          {(pages) => (
            <Stack gap={24}>
              {openError !== null && (
                <Text size="13" tone="error">
                  {openError}
                </Text>
              )}
              {[...groupByFolder(pages)].map(([folderName, folderPages]) => (
                <Stack key={folderName || "__root__"} gap={8}>
                  {folderName !== "" && (
                    <Text size="12" muted>
                      {folderName}
                    </Text>
                  )}
                  <Stack gap={4}>
                    {folderPages.map((page) => (
                      <button
                        key={page.id}
                        type="button"
                        disabled={openingId === page.id}
                        onClick={() => openPage(page)}
                        style={{ all: "unset", cursor: openingId === page.id ? "default" : "pointer" }}
                      >
                        <Stack gap={4}>
                          <Text size="14">{openingId === page.id ? `${page.title} — opening…` : page.title}</Text>
                          <Text size="12" muted>
                            {new Date(page.updated_at).toLocaleDateString()}
                          </Text>
                        </Stack>
                      </button>
                    ))}
                  </Stack>
                </Stack>
              ))}
            </Stack>
          )}
        </Async>
      </Stack>
    </Page>
  );
}
