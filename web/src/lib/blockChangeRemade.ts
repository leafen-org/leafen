import { compareGraphOrder, emptyContentGraph, graphOperationSubject, type ContentGraph, type GraphBlock, type GraphMutationReceipt, type GraphOperation } from "@/contentGraph";
import { graphTextBlockTypes } from "@/contentGraphWire.generated";
import { collectContentGraphStructure } from "@/lib/authenticatedContentGraph";
import { blockChangeTextOf, type BlockChangeText } from "@/lib/blockChangeText";
import { blocksStanding, type BlocksStanding } from "@/lib/blocksStanding";
import { sendContentGraphChangeNow } from "@/lib/contentGraphSend";
import { blockContentsOver } from "@/lib/blockContentsOver";
import { refusedForChangedContent, refusedForWhatItNames } from "@/lib/graphMadeAgain";
import { newId } from "@/lib/ids";
import { keptChangeRoutes } from "@/lib/keptChangeRoutes";
import { wordsIntoNewLine } from "@/lib/lineWordsLeft";
import type { NativeGraphMutation } from "@/lib/nativePageLaneEntries";
import type { Session } from "@/types";

// A page's block change the server refused for naming what the page doesn't
// hold — a block another page holds, one a change refused before it was to
// make, or a sub-page's block moved away as the line after it was made — is
// made again, as the page shows it, placed among what the server holds:
// refused alone, what it made was never made, and every change after it that
// names those blocks was refused in turn, the page read again without them
// and what was typed in them gone (2026-11-30, NAS condition, CPU x4: a new
// page's first line made after another page's line, 3 of 6).

type Placed = { parentId: string | null; afterId: string | null };

const drawnBy = new Set<(pageId: string) => ContentGraph | null>();

/** Lets a change made again go where the page shows it while an editor draws the page; answers the release. */
export function showDrawnGraph(drawn: (pageId: string) => ContentGraph | null) {
  drawnBy.add(drawn);
  return () => void drawnBy.delete(drawn);
}

function drawnGraph(pageId: string) {
  for (const drawn of drawnBy) {
    const graph = drawn(pageId);
    if (graph) return graph;
  }
  return emptyContentGraph;
}

/** A page's blocks as drawn, by their IDs and under each block in their order. */
type DrawnBlocks = { byId: Map<string, GraphBlock>; under: Map<string | null, GraphBlock[]> };

function drawnBlocks({ blocks }: ContentGraph): DrawnBlocks {
  const byId = new Map(blocks.map((block) => [block.id, block])), under: DrawnBlocks["under"] = new Map();
  for (const block of [...blocks].sort(compareGraphOrder)) {
    const list = under.get(block.parentId);
    if (list) list.push(block);
    else under.set(block.parentId, [block]);
  }
  return { byId, under };
}

/**
 * The change made again over the blocks as they stand, and how they stand
 * with it: each block it makes, or moves where the page holds none, made
 * where the page drew it, after the nearest block before it there that the
 * page holds in that place or this change puts there first, under a block
 * held so (else at the top level); a page not drawn here has it last there.
 * Its changes of blocks the page holds are placed so too, one with nowhere
 * drawn staying where it is. A deletion of one the page doesn't hold is left
 * out, and so is a move of a sub-page's block that has left with its page.
 * What it changes besides blocks goes as it is. Null with nothing left to
 * make. One that stays as it was goes again as it is: the page holds by now
 * all it names, made by a change before it that was itself made again
 * meanwhile.
 */
function remadeBlockChange(refused: readonly GraphOperation[], { byId, under }: DrawnBlocks,
  held: BlocksStanding): { operations: GraphOperation[]; standing: BlocksStanding } | null {
  const standing = held.copy();
  const placed = (blockId: string, { parentId, afterId }: Placed): Placed => {
    const parent = parentId !== null && standing.has(parentId) ? parentId : null;
    const stands = (id: string) => id !== blockId && standing.parentOf(id) === parent;
    if (parent === parentId && (afterId === null || stands(afterId))) return { parentId, afterId };
    const shown = byId.get(blockId);
    if (shown) {
      const list = under.get(shown.parentId === parent ? parent : null) ?? [], at = list.findIndex(({ id }) => id === blockId);
      const after = list.slice(0, at < 0 ? list.length : at).reverse().find(({ id }) => stands(id));
      if (after || at >= 0) return { parentId: parent, afterId: after?.id ?? null };
    }
    return { parentId: parent, afterId: standing.parentOf(blockId) === parent ? standing.before(blockId) : standing.last(parent, blockId) };
  };
  const operations: GraphOperation[] = [];
  const make = (block: GraphBlock, at: Placed) => {
    const place = placed(block.id, at);
    operations.push({ kind: "upsertBlock", block: { ...block, ...place } });
    standing.put(block.id, place.parentId, place.afterId);
  };
  for (const operation of refused) {
    if (operation.kind === "upsertBlock") make(operation.block, operation.block);
    else if (operation.kind === "moveBlock") {
      const { blockId } = operation.move, shown = byId.get(blockId);
      if (standing.has(blockId)) {
        const place = placed(blockId, operation.move);
        operations.push({ kind: "moveBlock", move: { ...operation.move, ...place } });
        standing.put(blockId, place.parentId, place.afterId);
      } else if (shown && shown.type !== "child_page") make(shown, operation.move);
    } else if (operation.kind === "deleteBlock") {
      if (!standing.has(operation.deletion.blockId)) continue;
      operations.push(operation);
      standing.remove(operation.deletion.blockId);
    } else operations.push(operation);
  }
  return operations.length ? { operations, standing } : null;
}

/** A block a change makes that holds words, as a line does. */
function newLineOf(operation: GraphOperation, held: BlocksStanding): GraphBlock | null {
  if (operation.kind !== "upsertBlock" || held.has(operation.block.id)) return null;
  return (graphTextBlockTypes as readonly string[]).includes(operation.block.type) ? operation.block : null;
}

/** A line refused for what its kind or its words name, as a plain line of the same words; null for one plain already. */
function plainLineOf(block: GraphBlock): GraphOperation | null {
  const { rich } = block.content;
  const words = Array.isArray(rich) ? rich.map((span: { text?: unknown }) => typeof span?.text === "string" ? span.text : "").join("") : "";
  const content = words ? { rich: [{ text: words }] } : {};
  if (block.type === "paragraph" && JSON.stringify(block.content) === JSON.stringify(content)) return null;
  return { kind: "upsertBlock", block: { ...block, type: "paragraph", content } };
}

/** What a change made again is sent and told with (sendChangeMadeAgain). */
type MadeAgain = {
  send(operations: GraphOperation[], text?: BlockChangeText): Promise<GraphMutationReceipt>;
  heldNow(): Promise<BlocksStanding>;
  /** What stands in a line's text here though the line has left the page, put in a new line's (lineWordsLeft.ts). */
  wordsInto(leftId: string, lineId: string): Promise<string | null>;
};

// How often a refused change is made again whole, and a line of it left alone, each among what the server holds by then.
const MADE_AGAIN = 3;

const deletes = (operation: GraphOperation) => operation.kind.startsWith("delete");

/**
 * Sends all of a change but what the server refuses by itself: halved until
 * what is refused stands alone, in the order made. A picture whose file is
 * gone, or a mention that can't be read, took every line pasted or typed
 * with it. A line refused alone goes again among what the page holds by then,
 * then as a plain one, and then as a new line with the words typed in it: its
 * own ID may be that of a line moved to another page. `leftOut` is what went
 * in none of these ways.
 *
 * What the change deletes goes last, and only with nothing of the rest
 * refused: a line merged into another, a block made of another kind, or
 * lines taken out of the one holding them, go in one change with the deletion
 * of what they came from, and that alone taken, they were nowhere. At worst a
 * deleted line shows again. One the change makes again after its deletion
 * isn't deleted.
 */
async function sendAllButRefused(operations: readonly GraphOperation[], drawn: DrawnBlocks,
  { send, heldNow, wordsInto }: MadeAgain): Promise<{ receipt: GraphMutationReceipt | null; leftOut: GraphOperation[] }> {
  const taken = { receipt: null as GraphMutationReceipt | null, words: false, standing: await heldNow() };
  const leftOut: GraphOperation[] = [];
  let whole = true;
  // Sends some of it as it goes among what stands by now; false when the server refuses it.
  const goes = async (some: readonly GraphOperation[], text?: BlockChangeText, under?: string): Promise<boolean> => {
    const again = remadeBlockChange(some, drawn, taken.standing);
    if (!again) return true;
    // A line under an ID other than its own stands where its own was to.
    const [first] = again.operations;
    if (under && first.kind === "upsertBlock") {
      const { id, parentId, afterId } = first.block;
      again.operations = [{ kind: "upsertBlock", block: { ...first.block, id: under } }];
      again.standing.remove(id);
      again.standing.put(under, parentId, afterId);
    }
    try {
      const receipt = await send(again.operations, text);
      taken.words ||= receipt.wordsStored === true;
      Object.assign(taken, { receipt, standing: again.standing });
      return true;
    } catch (error) {
      if (!refusedForWhatItNames(error)) throw error;
      return false;
    }
  };
  const part = async (some: readonly GraphOperation[], tries = MADE_AGAIN): Promise<void> => {
    if (await goes(some)) return;
    if (some.length > 1) {
      const half = Math.ceil(some.length / 2);
      await part(some.slice(0, half));
      await part(some.slice(half));
      return;
    }
    const line = newLineOf(some[0], taken.standing);
    if (line && tries > 1) {
      taken.standing = await heldNow();
      await part(some, tries - 1);
      return;
    }
    whole = false;
    const plain = line && plainLineOf(line);
    if (plain && await goes([plain])) return;
    const id = newId(), words = line && await wordsInto(line.id, id);
    if (words && (await goes(some, { words }, id) || plain && await goes([plain], { words }, id))) return;
    leftOut.push(some[0]);
  };
  const madeLast = new Map(operations.flatMap((operation, at) => deletes(operation) ? [] : [[graphOperationSubject(operation), at] as const]));
  const made = operations.filter((operation) => !deletes(operation));
  const deleted = operations.filter((operation, at) => deletes(operation) && (madeLast.get(graphOperationSubject(operation)) ?? -1) < at);
  if (made.length) await part(made);
  if (whole && deleted.length) await part(deleted);
  // Not whole, the page here is read again, as after content merged on the server.
  return { receipt: taken.receipt && { ...taken.receipt, wordsStored: taken.words, ...(whole ? {} : { mergedBlockContent: true }) }, leftOut };
}

/**
 * Sends a page's change the server refused for its blocks made again
 * (remadeBlockChange), with the text written with it: whole, again while
 * others change the page meanwhile, and last without what is refused by
 * itself. It is the change's own sending in the outbox's lane, in its place
 * there: a server busy, out of reach or not answering fails it as any
 * sending, and the change waits for the server, kept, what was made after it
 * behind it. Sent once and past the lane, one that met a busy server was
 * gone, and the lines with what was typed in them. Throws `refusal` for one
 * that can't be made again; `leftOut` hears what of one taken otherwise
 * didn't go in as it was made.
 */
export async function sendChangeMadeAgain(session: Session, input: NativeGraphMutation, refusal: unknown, signal: AbortSignal | undefined,
  leftOut: (operations: GraphOperation[]) => void) {
  const { pageId, rowTemplates = [] } = input, operations = input.operations as GraphOperation[];
  // A database's start is the server's to make, or the page's kind goes with it.
  if (input.start || input.pageKind || !refusedForChangedContent(refusal, operations)
    && !operations.some(({ kind }) => kind === "upsertBlock" || kind === "moveBlock" || kind === "deleteBlock")) throw refusal;
  const pageNow = async () => {
    const held = await collectContentGraphStructure(session, pageId, () => !signal?.aborted);
    if (!held) throw signal?.reason ?? refusal;
    return held.graph;
  };
  const heldNow = async () => blocksStanding((await pageNow()).blocks);
  const send: MadeAgain["send"] = (some, text = input) => {
    const rows = new Set(some.flatMap((operation) => operation.kind === "upsertRow" ? [operation.row.id] : []));
    const fills = rowTemplates.filter(({ rowId }) => rows.has(rowId));
    // An ID of its own each time: one taken with its answer lost holds the blocks by now, and is written again as it stands.
    return sendContentGraphChangeNow(session, pageId, { mutationId: newId(), operations: some, ...blockChangeTextOf(text),
      ...(fills.length ? { rowTemplates: fills } : {}) }, signal);
  };
  // A block's content, a database's name or description, or a property's settings, changed elsewhere since they were read here: what was written goes over them as they stand
  // (blockContentsOver.ts), and the page here is read again, as after content merged on the server.
  for (let turn = 1, error = refusal; refusedForChangedContent(error, operations); turn += 1) {
    const over = turn <= MADE_AGAIN ? blockContentsOver(operations, await pageNow()) : null;
    if (!over) throw refusal;
    try {
      return { ...await send(over), mergedBlockContent: true };
    } catch (refused) {
      if (!refusedForChangedContent(refused, operations)) throw refused;
      error = refused;
    }
  }
  for (let turn = 1; turn <= MADE_AGAIN; turn += 1) {
    const again = remadeBlockChange(operations, drawnBlocks(drawnGraph(pageId)), await heldNow());
    if (!again) throw refusal;
    try {
      return await send(again.operations);
    } catch (error) {
      if (!refusedForWhatItNames(error)) throw error;
    }
  }
  const sent = await sendAllButRefused(operations, drawnBlocks(drawnGraph(pageId)), {
    send, heldNow, wordsInto: (leftId, lineId) => wordsIntoNewLine(session, pageId, leftId, lineId, input),
  });
  if (!sent.receipt) throw refusal;
  if (sent.leftOut.length) leftOut(sent.leftOut);
  return sent.receipt;
}

// At hand for the outbox, which asks for it as the server may be out of reach (keptChangeRoutes.ts).
keptChangeRoutes.remake = sendChangeMadeAgain;
