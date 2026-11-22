// features/notes/useNotes.ts — Notes' data and mutations (plan docs/rewrite-progress.md §2.7), same one-query/
// several-mutations shape as settings/useAccounts.ts. Folders and pages are two separate queries because a page
// create needs the folder list to exist even before any page does (an empty wiki still has an empty folder
// list, never a 404), and the two change independently (a folder can be created without a page in it yet).
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { AsyncQueryLike } from "../../ui";
import { createFolder, createPage, deletePage, listFolders, listPages, updatePage, type WikiPage } from "./api/wiki";

const PAGES_KEY = ["notes", "pages"] as const;
const FOLDERS_KEY = ["notes", "folders"] as const;

export function useNotesPages(): AsyncQueryLike<WikiPage[]> {
  const query = useQuery({ queryKey: PAGES_KEY, queryFn: listPages });
  return {
    data: query.data,
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: () => void query.refetch(),
  };
}

export function useNotesFolders(): string[] {
  const query = useQuery({ queryKey: FOLDERS_KEY, queryFn: listFolders, staleTime: 30_000 });
  return query.data ?? [];
}

interface Mutations {
  create: (input: { title: string; folder: string; content: string }, onDone?: (page: WikiPage) => void) => void;
  save: (input: { id: string; title: string; folder: string; content: string; expectedRevision: number }, onDone?: () => void) => void;
  remove: (input: { id: string; expectedRevision: number }, onDone?: () => void) => void;
  createFolder: (folder: string) => void;
  isPending: boolean;
  error: unknown;
  reset: () => void;
}

export function useNotesMutations(): Mutations {
  const queryClient = useQueryClient();
  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: PAGES_KEY });
    void queryClient.invalidateQueries({ queryKey: FOLDERS_KEY });
  };

  const create = useMutation({
    mutationFn: (input: { title: string; folder: string; content: string }) => createPage(input.title, input.folder, input.content),
    onSuccess: invalidate,
  });
  const save = useMutation({
    mutationFn: (input: { id: string; title: string; folder: string; content: string; expectedRevision: number }) =>
      updatePage(input.id, input.title, input.folder, input.content, input.expectedRevision),
    onSuccess: invalidate,
  });
  const remove = useMutation({
    mutationFn: (input: { id: string; expectedRevision: number }) => deletePage(input.id, input.expectedRevision),
    onSuccess: invalidate,
  });
  const addFolder = useMutation({ mutationFn: createFolder, onSuccess: invalidate });

  const errors = [create.error, save.error, remove.error, addFolder.error].filter(
    (error) => error !== null && error !== undefined,
  );

  return {
    create: (input, onDone) => create.mutate(input, { onSuccess: (page) => onDone?.(page) }),
    save: (input, onDone) => save.mutate(input, { onSuccess: () => onDone?.() }),
    remove: (input, onDone) => remove.mutate(input, { onSuccess: () => onDone?.() }),
    createFolder: (folder) => addFolder.mutate(folder),
    isPending: create.isPending || save.isPending || remove.isPending || addFolder.isPending,
    error: errors[0] ?? null,
    reset: () => {
      create.reset();
      save.reset();
      remove.reset();
      addFolder.reset();
    },
  };
}
