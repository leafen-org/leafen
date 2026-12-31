import type { GraphBlock } from "@/contentGraph";
import type { BlockMoveService } from "@/lib/blockMoveService";
import { noteServerCopiedWords } from "@/lib/serverCopiedWords";
import { editorBlockChildren } from "./editorGraphModel";
import { nativeEditorScope } from "./nativeEditorUndoScopes";
import { buttonsNameCopies } from "./pastedButtonSteps";

/**
 * Copies chosen blocks on their page, on the server, and gives their copies'
 * IDs in the blocks' order. The page's own blocks go as one copy, all of them
 * or, refused, none, in which what they name of each other is the copy's: a
 * button copied with the database it adds pages to adds them to the copy.
 * Each copied alone, its button went on adding them to the first database. A
 * page among them is copied after them by `copyPage`, as its menu copies it,
 * and names their copies by that copy's job; a button copied beside it names
 * the page's once both are here (buttonsNamePageCopies). Without it the
 * pages are left out (serverPageDuplicates.ts); `requestId` is what the
 * blocks' copy is asked under.
 */
export async function copyRootsOnServer(service: BlockMoveService, roots: readonly GraphBlock[],
  { pageId, signal, withoutContent, requestId, isPage, copyPage }: {
    pageId: string; signal: AbortSignal; withoutContent?: boolean; requestId?: string;
    isPage: (index: number) => boolean; copyPage: ((index: number, besideCopies: readonly string[]) => Promise<string>) | null;
  }): Promise<(string | undefined)[]> {
  const copies: (string | undefined)[] = Array.from(roots, () => undefined), beside: string[] = [], own = [...roots.keys()].filter((index) => !isPage(index)), [first, ...rest] = own;
  if (first !== undefined) {
    const made = await service.copy({ blockId: roots[first]!.id, followingBlockIds: rest.map((index) => roots[index]!.id),
      destinationPageId: pageId, sourcePageId: pageId, signal, withoutContent, requestId });
    beside.push(made.jobId);
    const ids = made.targetBlockIds ?? [made.targetBlockId];
    own.forEach((index, at) => { copies[index] = ids[at]!; });
  }
  if (copyPage) for (const index of roots.keys()) if (isPage(index)) copies[index] = await copyPage(index, beside);
  return copies;
}

/**
 * The buttons among blocks copied with pages, `jobIds` the pages' copies, open
 * and work on those copies: a part of the step the copies are, whose ⌘Z takes
 * the buttons away named either way.
 */
export function buttonsNamePageCopies(scope: string, jobIds: readonly string[], copies: readonly string[]) {
  const history = nativeEditorScope(scope), adapter = history?.adapter;
  if (!adapter || !jobIds.length) return;
  const { blocks } = adapter().graph, inside = new Set(copies), wanted = () => nativeEditorScope(scope) === history && !adapter().readOnly;
  for (let more = true; more;) {
    more = false;
    for (const block of blocks) if (block.parentId && inside.has(block.parentId) && !inside.has(block.id)) { inside.add(block.id); more = true; }
  }
  void buttonsNameCopies(adapter, jobIds, blocks.filter((block) => block.type === "button" && inside.has(block.id)).map((block) => block.id),
    { wanted, write: (change) => change(), put: (block, content) => adapter().fillBlock?.(block, content) }).catch(() => undefined);
}

/** Tells the page's history the words the copies came with, those inside them too, once they are here (lib/serverCopiedWords.ts). */
export function noteCopiedRootsWords(scope: string, roots: readonly GraphBlock[], copies: readonly string[]) {
  // As the page has them now: read anew, it is another editor's.
  const page = nativeEditorScope(scope)?.adapter?.(), document = page?.collaborationDocument, graph = page?.graph;
  if (!document || !graph) return;
  const pairs: { sourceId: string; copyId: string }[] = [];
  const pair = (sourceId: string, copyId: string) => {
    pairs.push({ sourceId, copyId });
    const inside = editorBlockChildren(graph, sourceId), copied = editorBlockChildren(graph, copyId);
    if (inside.length === copied.length) inside.forEach((block, index) => { if (block.type === copied[index]!.type) pair(block.id, copied[index]!.id); });
  };
  roots.forEach((root, index) => { if (copies[index]) pair(root.id, copies[index]!); });
  noteServerCopiedWords(document, pairs);
}
