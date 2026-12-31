import type { ContentGraph } from "@/contentGraph";
import { setBlockRichTexts } from "@/lib/collaborativeText";
import { editorBlockChildren } from "./editorGraphModel";
import type { EditorBlockSpot, NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import type { PastedBlock } from "./markdownPaste";
import { planPastedBlocks } from "./pastedBlocksPlan";
import type { PastedToCome } from "./pagesToComePaste";
import { pastedHere } from "./cutBlocksBack";
import { madeOnServer, type ServerPasted } from "./serverPastedBlocks";

/** Where a paste goes: after `afterId`, above all there (`first`), or in place of the empty line `replacing`, which `lead` is before. */
export type PastePlace = EditorBlockSpot & { replacing: string | null; lead: string | null; first: boolean };

export function pastePlace(adapter: NativeEditorGraphAdapter, afterId: string | null, replacing: boolean, first = false): PastePlace {
  const parentId = afterId ? adapter.graph.blocks.find((block) => block.id === afterId)?.parentId ?? null : null;
  const siblings = editorBlockChildren(adapter.graph, parentId);
  const index = siblings.findIndex((block) => block.id === afterId);
  return { parentId, afterId, replacing: replacing ? afterId : null, lead: replacing && index > 0 ? siblings[index - 1].id : null, first };
}

/** The block put in for each pasted block, those inside others too. */
export type PastedPlaced = ReadonlyMap<PastedBlock, string>;

/**
 * Puts pasted blocks after a block, or last on the page without one, as one
 * change, their words written as one (planPastedBlocks). Returns the blocks
 * put in.
 */
export function pasteBlocksAfter(adapter: NativeEditorGraphAdapter, afterId: string | null, pasted: readonly PastedBlock[]) {
  return putIn(adapter, afterId, pastedHere(pasted, adapter))?.ids ?? [];
}

/**
 * Puts in at once, in their order, the pasted blocks the page makes itself and
 * those the server turns into their pages (`toCome`), leaving out what comes
 * later in its place between and inside them (pastedSpot). Returns by pasted
 * block the block put in for it.
 */
export function placePastedLines(adapter: NativeEditorGraphAdapter, place: PastePlace, pasted: readonly PastedBlock[], toCome: PastedToCome): Map<PastedBlock, string> {
  return putIn(adapter, place.afterId, pasted, { first: place.first, later: (block) => madeOnServer(block) && !toCome.has(block), toCome })?.placed ?? new Map();
}

function putIn(adapter: NativeEditorGraphAdapter, afterId: string | null, pasted: readonly PastedBlock[], options?: Parameters<typeof planPastedBlocks>[3]) {
  const document = adapter.collaborationDocument;
  if (!document || pasted.length === 0) return null;
  const plan = planPastedBlocks(adapter.graph, afterId, pasted, options);
  if (!plan.ids.length || !adapter.changeLayout(() => ({ graph: plan.graph, operations: plan.operations }))) return null;
  setBlockRichTexts(document, plan.texts);
  return plan;
}

/** Blocks the server has made for a paste, the page not having read them yet: each one's ID and what it is in. */
export type PastedComing = ReadonlyMap<PastedBlock, { id: string; parentId: string | null }>;

/**
 * Where a pasted block the server makes goes: after the nearest pasted block
 * before it still there or `coming`, first in the block it was in, or, that
 * one gone too, where the paste went.
 */
export function pastedSpot(adapter: NativeEditorGraphAdapter, place: PastePlace, placed: PastedPlaced, coming: PastedComing,
  { block: pasted, holder, siblings }: ServerPasted): EditorBlockSpot {
  const blocks = new Map(adapter.graph.blocks.map((block) => [block.id, block]));
  for (let before = siblings.indexOf(pasted) - 1; before >= 0; before--) {
    const block = blocks.get(placed.get(siblings[before]!) ?? ""), next = coming.get(siblings[before]!);
    if (block || next) return { parentId: (block ?? next)!.parentId, afterId: (block ?? next)!.id };
  }
  const inside = holder && blocks.get(placed.get(holder) ?? "");
  if (inside) return { parentId: inside.id, afterId: null };
  if (place.afterId && blocks.has(place.afterId)) return { parentId: place.parentId, afterId: place.afterId };
  return { parentId: place.parentId, afterId: place.lead && blocks.has(place.lead) ? place.lead : null };
}

/** Whether a block stands in its spot. */
export function standsAt(graph: ContentGraph, blockId: string, spot: EditorBlockSpot) {
  const siblings = editorBlockChildren(graph, spot.parentId);
  const index = siblings.findIndex((block) => block.id === blockId);
  return index >= 0 && (spot.afterId === null ? index === 0 : siblings[index - 1]?.id === spot.afterId);
}
