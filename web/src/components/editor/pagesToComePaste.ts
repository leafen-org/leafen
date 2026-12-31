import type { ContentGraph, GraphPageToCome } from "@/contentGraph";
import { newId } from "@/lib/ids";
import { followPagesToCome } from "@/lib/pagesToCome";
import { serverMakesPagesToCome } from "@/lib/runtimeConfigService";
import { pageDuplicationBounds } from "@/pageDuplicationWire.generated";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import type { PastedBlock } from "./markdownPaste";
import { blockStandingForPage } from "./pageBlock";
import { pastedButtons, pastedWithin } from "./pastedButtonSteps";
import { pageToComeOf, type ServerPasted } from "./serverPastedBlocks";

/** What each pasted block to be a page says of the page it asks for, by the blocks put in. */
export type PastedToCome = ReadonlyMap<PastedBlock, (placed: ReadonlyMap<PastedBlock, string>) => GraphPageToCome>;

/**
 * The sub-pages among a paste's blocks, which go in with its lines, each a
 * block the server turns into its page (lib/pagesToCome.ts): a copy names the
 * copies of the databases pasted with it by their `requests`, and is named by
 * the buttons pasted with it and what it is in one block with. None on a
 * server that leaves them to the page.
 */
export function pagesLeftToServer(adapter: NativeEditorGraphAdapter, blocks: readonly PastedBlock[], items: readonly ServerPasted[],
  requests: ReadonlyMap<ServerPasted, string>) {
  const batchId = newId(), { session, graphSync, pageId } = adapter;
  const toCome = new Map<PastedBlock, (placed: ReadonlyMap<PastedBlock, string>) => GraphPageToCome>();
  if (session && graphSync && serverMakesPagesToCome()) {
    const beside = [...requests.values()].slice(0, pageDuplicationBounds.besideCopies), buttons = pastedButtons(blocks);
    const rootOf = new Map(blocks.flatMap((root) => pastedWithin([root]).map((block) => [block, root] as const)));
    for (const { block, holder } of items) {
      const page = pageToComeOf(block);
      if (!page) continue;
      if (page.moves) { toCome.set(block, () => ({ batchId, moves: true })); continue; }
      const naming = holder ? [...buttons, rootOf.get(block)!] : buttons;
      toCome.set(block, (placed) => {
        const namedIn = naming.flatMap((one) => placed.get(one) ?? []);
        return { batchId, ...(holder ? { keepsName: true } : {}), ...(beside.length ? { besideRequestIds: beside } : {}), ...(namedIn.length ? { namedIn } : {}) };
      });
    }
  }
  return {
    toCome: toCome as PastedToCome,
    /** Follows them to their end, saying what couldn't come. */
    follow: () => toCome.size && session && graphSync ? followPagesToCome(session, pageId, batchId, graphSync.flush()).then(({ all }) => all) : Promise.resolve(true),
  };
}

/** Has the blocks put in for sub-pages cut be the pages' own, which took their places once they came. */
export function followCutPlaces(graph: ContentGraph, toCome: PastedToCome, placed: Map<PastedBlock, string>) {
  let standing: ReadonlySet<string> | null = null;
  for (const block of toCome.keys()) {
    const page = pageToComeOf(block), id = placed.get(block);
    if (!page?.moves || !id) continue;
    standing ??= new Set(graph.blocks.map((one) => one.id));
    const came = standing.has(id) ? undefined : blockStandingForPage(graph, page.pageId);
    if (came) placed.set(block, came.id);
  }
}
