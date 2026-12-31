import type { Node } from "@tiptap/pm/model";
import { newId } from "@/lib/ids";

/** A copy's occurrence ID is stable; its text ID still names the original. */
export function nativeTiptapInstance(node: Node | null) {
  const { id, sourceId } = node?.attrs ?? {};
  return typeof id === "string" && typeof sourceId === "string" && id.endsWith(`/${sourceId}`)
    ? id.slice(0, -sourceId.length) : "";
}

/** A new block's attributes, by a new ID or one it had (a cut block back on its page, cutBlocksBack.ts). */
export function newNativeTiptapAttrs(kind: string, props: Record<string, unknown> = {}, instance = "", id = newId()) {
  return { id: instance + id, sourceId: instance ? id : null, kind, props };
}

/**
 * Says a transaction's new blocks each carry an id of their own already (a
 * paste's, made by newNativeTiptapAttrs, with no line split): the editor's id
 * keeper (UniqueID, nativeTiptapSchema.ts) leaves it alone. It looks every new
 * block up again from the document's start, and 30,000 lines pasted took 3.4 s
 * there at half speed (2026-12-07).
 */
export const blocksWithOwnIdsMeta = "leafen-native-blocks-with-own-ids";
