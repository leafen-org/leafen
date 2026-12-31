import { newId } from "@/lib/ids";
import { holdCutPaste, inCutsTurn, type CutLeft, type CutThing } from "@/lib/cutPastes";
import type { Session } from "@/types";
import { cutRowsPasted } from "./cutPagePaste";
import type { EditorBlockSpot, NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import type { PastedBlock } from "./markdownPaste";

// Databases and sub-pages among pasted blocks, which the server copies or,
// cut, brings back: at the paste's top and inside what it brings — a toggle,
// a callout, a column — alike. Looked for at the top alone, a database in a
// toggle was put in by the page with nothing it could name: it showed nowhere
// and was said nowhere, and cut, it stayed in the trash alone.

/** What a copied or cut database's block names in the clipboard: its block and page, and, cut, the workspace whose trash holds it. */
export const COPIED_DATABASE = "copiedDatabase";
/** A copied database block pastes as a copy made on the server, its rows with it. */
export function copiedDatabase(block: PastedBlock) {
  const source = (block.content as Record<string, unknown> | undefined)?.[COPIED_DATABASE] as
    { blockId?: unknown; pageId?: unknown; cut?: unknown; cutId?: unknown; workspaceId?: unknown } | undefined;
  if (typeof source?.blockId !== "string" || typeof source.pageId !== "string") return null;
  return { blockId: source.blockId, pageId: source.pageId,
    ...(source.cut === true && typeof source.workspaceId === "string" ? { cutFrom: source.workspaceId, ...(typeof source.cutId === "string" ? { cutId: source.cutId } : {}) } : {}) };
}
export const CUT_PAGE = "cutPage";
/** A sub-page's block cut names its page, which a paste brings back rather than links to. */
function cutPage(block: PastedBlock) {
  const pageId = (block.content as Record<string, unknown> | undefined)?.[CUT_PAGE];
  return block.type === "child_page" && typeof pageId === "string" ? pageId : null;
}
/** What a database's item cut says beside its page: it leaves its database as it is brought, by a move of its own (cutPagePaste.ts). */
const CUT_ITEM = "cutItem";
export const COPIED_PAGE = "copiedPage";
/** A sub-page's block copied names its page, which a paste copies rather than links to. */
function copiedPage(block: PastedBlock) {
  const pageId = (block.content as Record<string, unknown> | undefined)?.[COPIED_PAGE];
  return block.type === "child_page" && typeof pageId === "string" ? pageId : null;
}

/** The pages a paste brings copies of, in its order, where it brings nothing else: chosen rows' or cards', a sub-page's; null otherwise. */
export function copiedPagesAlone(pasted: readonly PastedBlock[]): string[] | null {
  const ids = pasted.map((block) => block.children?.length ? null : copiedPage(block));
  return ids.length && ids.every((id) => id !== null) ? ids : null;
}

/** Whether a pasted block is one the server makes or brings back: a copied or cut database or page. */
export function madeOnServer(block: PastedBlock) {
  return copiedDatabase(block) !== null || cutPage(block) !== null || copiedPage(block) !== null;
}

/**
 * The page a pasted block has the server make on its own once the block stands
 * on the page in its place (lib/pagesToCome.ts): a sub-page or a database's
 * item copied, or a sub-page cut, which comes back itself.
 */
export function pageToComeOf(block: PastedBlock): { pageId: string; moves: boolean } | null {
  const copied = copiedPage(block), cut = (block.content as Record<string, unknown> | undefined)?.[CUT_ITEM] === true ? null : cutPage(block);
  return copied ? { pageId: copied, moves: false } : cut ? { pageId: cut, moves: true } : null;
}

/** Whether a paste is nothing but a database's items cut. */
export const pastesCutItemsAlone = (pasted: readonly PastedBlock[]) => pasted.length > 0 && pasted.every((block) => !block.children?.length
  && cutPage(block) !== null && (block.content as Record<string, unknown>)[CUT_ITEM] === true);

/** A pasted block the server makes, among the `siblings` it was copied with, in the pasted block `holder`; null at the paste's top. */
export type ServerPasted = { block: PastedBlock; holder: PastedBlock | null; siblings: readonly PastedBlock[] };

/** Every block of a paste the server makes, however deep, in the paste's order. */
export function serverPasted(pasted: readonly PastedBlock[], holder: PastedBlock | null = null): ServerPasted[] {
  return pasted.flatMap((block) => madeOnServer(block) ? [{ block, holder, siblings: pasted }]
    : block.children?.length ? serverPasted(block.children, block) : []);
}

/** Whether a paste brings blocks the server makes or moves, at its top or inside what it brings: copied databases and pages, or cut ones. */
export const pastesServerBlocks = (pasted: readonly PastedBlock[]): boolean =>
  pasted.some((block) => madeOnServer(block) || !!block.children?.length && pastesServerBlocks(block.children));

const cutThing = ({ block }: ServerPasted): CutThing | null => {
  const database = copiedDatabase(block), page = cutPage(block);
  return database?.cutFrom ? { kind: "database", id: database.blockId, workspaceId: database.cutFrom, pageId: database.pageId, cut: database.cutId } : page ? { kind: "page", id: page } : null;
};

/** Whether a paste brings cut databases or pages, which move rather than come from somewhere still there. */
export const pastesCut = (pasted: readonly PastedBlock[]) => serverPasted(pasted).some((item) => cutThing(item) !== null);

/** Puts what a paste not taken at all was to bring out of the trash back where it was cut from; where it is then, null with nothing cut. */
export const putPastedCutsBack = (session: Session | null | undefined, pasted: readonly PastedBlock[]): Promise<CutLeft | null> =>
  holdCutPaste(session, serverPasted(pasted).flatMap((item) => cutThing(item) ?? [])).putBack();

const aborted = (error: unknown) => error instanceof DOMException && error.name === "AbortError";

/**
 * The requests a paste's copies of databases are asked under, named before
 * they are asked: those of one page by the first, others each its own.
 */
export function databaseCopyRequests(items: readonly ServerPasted[]): ReadonlyMap<ServerPasted, string> {
  const together = copiedTogether(items).map(({ item }) => item);
  return new Map(items.filter((item) => { const source = copiedDatabase(item.block); return source && !source.cutFrom && !together.slice(1).includes(item); })
    .map((item) => [item, newId()]));
}

/** The copied databases of one page, which are copied together (serverDatabaseCopies.ts); none where there are fewer than two. */
function copiedTogether(items: readonly ServerPasted[]) {
  const databases = items.flatMap((item) => { const source = copiedDatabase(item.block); return source && !source.cutFrom ? [{ item, source }] : []; });
  const ofOne = databases.filter(({ source }, index) => source.pageId === databases[0]!.source.pageId
    && databases.findIndex((other) => other.source.blockId === source.blockId) === index);
  return ofOne.length > 1 ? ofOne : [];
}

/**
 * Has the server copy the copied databases and sub-pages among pasted blocks,
 * and bring back the cut ones: the databases first, those of one page
 * together, then the pages, each naming the copies made before it, as what is
 * pasted together names each other's copies. Each goes where
 * `spot` says before the page reads it, so it first shows there, and
 * `arrived` hears of it once the page has it: null for a page that can't be
 * copied or come back, which pastes as a link to it. Starts none once
 * `wanted` says the paste is gone or its page was left. One refused stops
 * none after it. Cut database items it brought here are a step of the page's
 * history of their own once they all came (cutRowsPasted).
 *
 * What was cut and didn't come — refused, or its page left meanwhile — is put
 * back where it was cut from (cutPastes.ts), but for a paste taken back
 * (`undone`), which leaves it cut as before. Answers what went wrong: the
 * first refusal, and whether what was cut is back or still in the trash.
 * `copied` hears the job of each copy once it is on the page.
 */
export async function copyPastedDatabases(adapter: () => NativeEditorGraphAdapter, items: readonly ServerPasted[],
  spot: (item: ServerPasted, blockId: string | null) => EditorBlockSpot | null, arrived: (item: ServerPasted, blockId: string | null) => void,
  { wanted, undone, copied, requests }: { wanted: () => boolean; undone: () => boolean; copied: (jobId: string, items: readonly ServerPasted[]) => void;
    requests: ReadonlyMap<ServerPasted, string> }): Promise<{ refused: unknown; cut: "back" | "in the trash" | null }> {
  const cutRows = cutRowsPasted(adapter), cut = holdCutPaste(adapter().session, items.flatMap((item) => cutThing(item) ?? []));
  const beside: string[] = [], together = copiedTogether(items), came = new Set<ServerPasted>();
  let refused: unknown = null, asked = false;
  try {
    // Refused together, each is asked alone: one gone from its page stops none of the others.
    if (together.length && wanted()) { asked = true; await bringTogether().catch(() => undefined); }
    for (const item of [...items].sort((one, other) => Number(!!copiedPage(one.block)) - Number(!!copiedPage(other.block)))) {
      if (!wanted()) break;
      if (came.has(item)) continue;
      try { await bring(item); } catch (error) { if (!aborted(error)) refused ??= error; }
    }
  } finally { cutRows.settle(); }
  if (undone()) { cut.letGo(); return { refused, cut: null }; }
  return { refused, cut: await cut.putBack() };

  // The databases' copies are what the pages after them name; a page names none beside it.
  function madeCopy(jobId: string, from: readonly ServerPasted[]) {
    if (!from.some((item) => copiedPage(item.block))) beside.push(jobId);
    copied(jobId, from);
  }

  /** The page takes in what the server made a moment after it is read. */
  async function drawn(made: string | null) {
    for (let waited = 0; made && waited < 300 && !adapter().graph.blocks.some((candidate) => candidate.id === made); waited++) {
      await new Promise((resolve) => setTimeout(resolve, 10));
    }
  }

  async function bringTogether() {
    let copy = "";
    const sources = together.map(({ item, source }) => ({ ...source, carried: !!item.holder, requestId: requests.get(item) }));
    const made = await adapter().copyDatabaseBlocks(sources, (index, blockId) => spot(together[index]!.item, blockId), (jobId) => { copy = jobId; });
    for (const [index, { item }] of together.entries()) {
      if (!made[index]) continue;
      came.add(item);
      await drawn(made[index]!);
      arrived(item, made[index]!);
    }
    madeCopy(copy, together.map(({ item }) => item));
  }

  async function bring(item: ServerPasted) {
    const thing = cutThing(item);
    // Pressed twice at once, the second waits for the first, and brings a copy of what it brought.
    await (thing ? inCutsTurn(thing.id, () => bringOne(item, thing)) : bringOne(item, null));
  }

  async function bringOne(item: ServerPasted, thing: CutThing | null) {
    let taken = false, copy = "";
    if (!wanted()) return;
    try {
      const made = await madeOf(item, (blockId) => spot(item, blockId), { taken: () => { taken = true; }, copied: (jobId) => { copy = jobId; } });
      if (thing) cut.came(thing.id);
      await drawn(made);
      arrived(item, made);
      if (copy) madeCopy(copy, [item]);
      cutRows.arrived(thing?.kind === "page" ? made : null);
    } catch (error) {
      // The page left with its move on the server: it comes to this page's end.
      if (thing && taken && aborted(error)) cut.came(thing.id);
      throw error;
    }
  }

  // The request the databases copied together were refused under names that refusal; the first of them, alone now, is asked under one of its own.
  function requestOf(item: ServerPasted) {
    return asked && item === together[0]?.item ? undefined : requests.get(item);
  }

  function madeOf(item: ServerPasted, where: (blockId: string | null) => EditorBlockSpot | null,
    heard: { taken(): void; copied(jobId: string): void }): Promise<string | null> {
    const { block, holder } = item, page = cutPage(block), pageCopied = copiedPage(block), source = copiedDatabase(block);
    // A page not in the trash any more, or that can't be copied, pastes as a link to it.
    if (page) return adapter().moveCutPageBlock(page, where);
    if (pageCopied) {
      return adapter().copyPageBlock(pageCopied, where, heard.copied, { besideCopies: beside, carried: !!holder })
        .catch((error: unknown) => { if (aborted(error)) throw error; return null; });
    }
    if (!source) return Promise.resolve(null);
    // A database cut comes back itself, once; pasted again, it is copied.
    return source.cutFrom ? adapter().moveCutDatabaseBlock({ blockId: source.blockId, pageId: source.pageId, workspaceId: source.cutFrom, cut: source.cutId }, where, heard)
      : adapter().copyDatabaseBlocks([{ ...source, carried: !!holder, requestId: requestOf(item) }], (_index, blockId) => where(blockId), heard.copied).then(([made]) => made!);
  }
}
