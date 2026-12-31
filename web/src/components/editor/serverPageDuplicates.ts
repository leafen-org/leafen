import type { ContentGraph, GraphBlock, GraphOperation, GraphPageToCome } from "@/contentGraph";
import { newId } from "@/lib/ids";
import { followPagesToCome } from "@/lib/pagesToCome";
import { serverMakesPagesToCome } from "@/lib/runtimeConfigService";
import type { Session } from "@/types";
import { editorDescendantIds } from "./editorBlockIndex";
import type { EditorGraphSync } from "./editorRuntimeTypes";
import type { PastedBlock } from "./markdownPaste";
import { planPastedBlocks } from "./pastedBlocksPlan";
import { placeServerDuplicates } from "./serverDuplicatePlaces";

/**
 * The places of the copies of the pages among `roots`, put in at once: each
 * after the copy before it among its parent's, the first after the last
 * chosen there. `copies` holds the copies already there, by the roots' order,
 * and takes the pages' in.
 */
function placePageDuplicates(graph: ContentGraph, roots: readonly GraphBlock[], copies: (string | undefined)[], asked: (index: number) => GraphPageToCome | null) {
  let now = graph;
  const operations: GraphOperation[] = [], follows = new Map(roots.map((root) => [root.parentId, root.id]));
  for (let index = 0; index < roots.length; index++) {
    const { parentId } = roots[index]!, run: { index: number; block: PastedBlock; asks: GraphPageToCome }[] = [];
    // Those next to one another go in as one.
    for (let next = index; next < roots.length && roots[next]!.parentId === parentId; next++) {
      const asks = asked(next);
      if (!asks) break;
      run.push({ index: next, asks, block: { type: "child_page", content: { childPageId: roots[next]!.id } as PastedBlock["content"] } });
    }
    if (run.length) {
      const plan = planPastedBlocks(now, follows.get(parentId)!, run.map(({ block }) => block), { toCome: new Map(run.map(({ block, asks }) => [block, () => asks])) });
      now = plan.graph;
      operations.push(...plan.operations);
      run.forEach((one, at) => { copies[one.index] = plan.ids[at]!; });
      index += run.length - 1;
    }
    if (copies[index]) follows.set(parentId, copies[index]!);
  }
  return { graph: now, operations };
}

/** Whether the buttons among blocks, or inside them, are to name the pages copied beside them. */
function holdsButtons(graph: ContentGraph, roots: readonly GraphBlock[]) {
  const inside = editorDescendantIds(graph, roots.map((root) => root.id));
  return graph.blocks.some((block) => block.type === "button" && inside.has(block.id));
}

/**
 * Leaves the copies of the pages among chosen blocks to the server as they
 * are duplicated (lib/pagesToCome.ts): several, which the page asked for one
 * after another before — left meanwhile, it had the first of them alone.
 * Null for one page, asked for at the press and shown in the list at once,
 * and on a server that leaves them to the page. The pages' places go in at
 * the press, but for buttons copied with them, which name the pages' copies
 * by their own, made first. Refused, the blocks beside them take the pages'
 * places back with them.
 */
export function leavePageDuplicates({ roots, session, sync, pageId, graph, put, isPage, withoutContent }: {
  roots: readonly GraphBlock[]; session: Session; sync: EditorGraphSync; pageId: string; graph: () => ContentGraph;
  put: (next: ContentGraph, operations: readonly GraphOperation[]) => boolean;
  isPage: (index: number) => boolean; withoutContent: (index: number) => boolean;
}) {
  const own = roots.filter((_root, index) => !isPage(index)), batchId = newId(), requestId = own.length ? newId() : undefined;
  if (roots.length - own.length < 2 || !serverMakesPagesToCome()) return null;
  const copies: (string | undefined)[] = Array.from(roots, () => undefined), standing = new Set<string>();
  const leave = (namedIn: readonly string[]) => {
    const placed = placePageDuplicates(graph(), roots, copies, (index) => isPage(index) ? { batchId,
      ...(requestId ? { besideRequestIds: [requestId] } : {}), ...(namedIn.length ? { namedIn: [...namedIn] } : {}),
      ...(withoutContent(index) ? { withoutContent: true } : {}) } : null);
    if (!put(placed.graph, placed.operations)) throw new Error("The pages' places could not be put on the page.");
    copies.forEach((copy, index) => { if (copy && isPage(index)) standing.add(copy); });
    void followPagesToCome(session, pageId, batchId, sync.flush());
  };
  return {
    /** Nothing but pages: the copies' places are all there is to wait for. */
    alone: !own.length,
    /** The copies of them all in the blocks' order, the other blocks' made by `copyOwn` and put `inOrder` among the pages'. */
    async beside(copyOwn: (requestId?: string) => Promise<(string | undefined)[]>, inOrder: boolean): Promise<string[]> {
      const named = holdsButtons(graph(), own);
      if (!named) leave([]);
      if (own.length) {
        const made = await copyOwn(requestId).catch((error: unknown) => {
          if (standing.size && !(error instanceof DOMException && error.name === "AbortError")) {
            put({ ...graph(), blocks: graph().blocks.filter((block) => !standing.has(block.id)) },
              [...standing].map((blockId): GraphOperation => ({ kind: "deleteBlock", deletion: { blockId } })));
          }
          throw error;
        });
        made.forEach((copy, index) => { copies[index] ??= copy; });
        if (standing.size) await sync.flush();
        if (inOrder || named) await placeServerDuplicates(sync, roots, copies, standing);
        if (named) {
          await sync.reread();
          leave(made.flatMap((copy) => copy ?? []));
        }
      }
      return copies as string[];
    },
  };
}
