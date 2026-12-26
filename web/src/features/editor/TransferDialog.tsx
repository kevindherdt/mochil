// features/editor/TransferDialog.tsx — move or copy the selected books into another library.
//
// Two steps, because the first one can refuse: the server checks every book and says which would be blocked and why
// (usually a file of the same name already there). Nothing is written until the second step, and a finished transfer
// comes back with an undo token.
//
// A transfer moves files on disk, so pending edits must be saved first — a book that moves takes its saved changes with
// it, and an unsaved edit would be left pointing at a book that is no longer in this library.
//
// 24 Dec 2026: Modal, SelectField and FilterChips replace the hand-drawn overlay, select and pill buttons.
import { useState } from "react";
import { Button, FilterChips, IconButton, Inline, SelectField, Stack, Text } from "../../ui";
import { Modal } from "../../ui/Modal";
import { applyTransfer, previewTransfer, type TransferPreview, type TransferTarget } from "./api/editor";

export function TransferDialog({
  libraryId,
  ids,
  targets,
  blocked,
  onClose,
  onDone,
}: {
  libraryId: string;
  ids: string[];
  targets: TransferTarget[];
  /** Why the transfer cannot start at all (unsaved edits, no other library), or "" when it can. */
  blocked: string;
  onClose: () => void;
  onDone: (message: string) => void;
}) {
  const [to, setTo] = useState(targets[0]?.id ?? "");
  const [mode, setMode] = useState<"move" | "copy">("copy");
  const [preview, setPreview] = useState<TransferPreview | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | undefined>(undefined);

  async function check() {
    if (to === "") return;
    setBusy(true);
    setProblem(undefined);
    try {
      const result = await previewTransfer(libraryId, to, ids, mode);
      setPreview(result);
      if (result.blocked > 0) {
        setProblem(`${result.blocked} of ${result.ready + result.blocked} cannot go: they are listed below with the reason.`);
      }
    } catch (error) {
      setProblem(error instanceof Error ? error.message : "That could not be checked.");
    } finally {
      setBusy(false);
    }
  }

  async function run() {
    if (to === "" || preview === undefined) return;
    setBusy(true);
    setProblem(undefined);
    try {
      const result = await applyTransfer(libraryId, to, ids, mode);
      onDone(
        `${mode === "move" ? "Moved" : "Copied"} ${ids.length} ${ids.length === 1 ? "book" : "books"} to “${preview.to}”.` +
          (result.rescan.length > 0 ? " The libraries are being rescanned." : ""),
      );
    } catch (error) {
      setProblem(error instanceof Error ? error.message : "That could not be done.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      onClose={onClose}
      title={`${mode === "move" ? "Move" : "Copy"} ${ids.length} ${ids.length === 1 ? "book" : "books"}`}
      description="Each book keeps its folder and file name in the other library."
      size="md"
    >
      <Stack gap={16}>
        {blocked !== "" ? (
          <Stack gap={12}>
            <Text size="12">{blocked}</Text>
            <Inline gap={8}>
              <IconButton icon="close" label="Close" tooltip="Close" variant="filled" onClick={onClose} />
            </Inline>
          </Stack>
        ) : (
          <>
            <SelectField
              label="To library"
              value={to}
              onChange={(event) => {
                setTo(event.target.value);
                setPreview(undefined);
              }}
            >
              {targets.map((target) => (
                <option key={target.id} value={target.id}>
                  {target.name}
                </option>
              ))}
            </SelectField>

            <FilterChips
              label="What to do with the original"
              items={[
                { id: "copy", label: "Leave the original" },
                { id: "move", label: "Take with me" },
              ]}
              activeId={mode}
              onSelect={(id) => {
                setMode(id === "move" ? "move" : "copy");
                setPreview(undefined);
              }}
            />

            {preview !== undefined && (
              <Stack gap={8}>
                <Text size="12">
                  {preview.ready} ready · {preview.blocked} blocked
                </Text>
                {preview.books.filter((book) => book.reason !== "").slice(0, 8).map((book) => (
                  <Text key={book.id} size="11" muted>
                    {book.title} — {book.reason}
                  </Text>
                ))}
              </Stack>
            )}

            {problem !== undefined && (
              <Text size="12" tone="error">
                {problem}
              </Text>
            )}

            <Inline gap={8} wrap>
              <Button variant="secondary" disabled={busy} onClick={() => void check()}>
                Check first
              </Button>
              <Button
                variant="primary"
                disabled={busy || preview === undefined || preview.ready === 0}
                onClick={() => void run()}
              >
                {mode === "move" ? "Move them" : "Copy them"}
              </Button>
              <Button variant="secondary" disabled={busy} onClick={onClose}>
                Cancel
              </Button>
            </Inline>
          </>
        )}
      </Stack>
    </Modal>
  );
}
