// features/editor/CollectionsDialog.tsx — put the selected books into a collection, or take them out.
//
// Collections are per person, not per library file: this only changes Mochil's own record of who belongs where, and it
// takes effect immediately (there is no pending-edit stage for membership — the collections endpoint is the write).
// A smart collection is a saved rule, so books cannot be pushed into it by hand; it is offered for *filtering* only.
//
// 24 Dec 2026: the dialog shell and selects are shared ui/ primitives (Modal, SelectField), so no feature-owned
// bordered box or inline surface remains here.
import { useState } from "react";
import { Button, Inline, SelectField, Stack, Text, TextField } from "../../ui";
import { Modal } from "../../ui/Modal";
import { setCollectionMembers, type EditorCollection } from "./api/editor";

export function CollectionsDialog({
  libraryId,
  ids,
  collections,
  onClose,
  onDone,
}: {
  libraryId: string;
  ids: string[];
  collections: EditorCollection[];
  onClose: () => void;
  onDone: (message: string) => void;
}) {
  const manual = collections.filter((collection) => !collection.smart);
  const [chosen, setChosen] = useState<string>(manual[0]?.id ?? "");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | undefined>(undefined);

  const usingNew = chosen === "";

  async function save(remove: boolean) {
    setBusy(true);
    setProblem(undefined);
    try {
      if (usingNew && name.trim() === "") {
        setProblem("Pick a collection, or type a name to make one.");
        return;
      }
      await setCollectionMembers(libraryId, usingNew ? { name: name.trim() } : { id: chosen }, ids, remove);
      const label = usingNew ? name.trim() : (manual.find((entry) => entry.id === chosen)?.name ?? "the collection");
      onDone(
        `${ids.length} ${ids.length === 1 ? "book" : "books"} ${remove ? "taken out of" : "put in"} “${label}”.`,
      );
    } catch (error) {
      setProblem(error instanceof Error ? error.message : "That could not be saved.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      onClose={onClose}
      title="Collections"
      description={`${ids.length} ${ids.length === 1 ? "book" : "books"} selected.`}
      size="sm"
    >
      <Stack gap={16}>
        {manual.length > 0 && (
          <SelectField label="Collection" value={chosen} onChange={(event) => setChosen(event.target.value)}>
            {manual.map((collection) => (
              <option key={collection.id} value={collection.id}>
                {collection.name} ({collection.count})
              </option>
            ))}
            <option value="">— a new collection —</option>
          </SelectField>
        )}

        {(usingNew || manual.length === 0) && (
          <TextField label="Name for the new collection" value={name} onChange={(event) => setName(event.target.value)} />
        )}

        {problem !== undefined && (
          <Text size="12" tone="error">
            {problem}
          </Text>
        )}

        <Inline gap={8} wrap>
          <Button variant="primary" disabled={busy} onClick={() => void save(false)}>
            Add to collection
          </Button>
          <Button variant="secondary" disabled={busy || usingNew} onClick={() => void save(true)}>
            Remove from it
          </Button>
          <Button variant="secondary" disabled={busy} onClick={onClose}>
            Cancel
          </Button>
        </Inline>
      </Stack>
    </Modal>
  );
}
