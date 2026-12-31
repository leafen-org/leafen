import { newId } from "@/lib/ids";
import { cutLeftWords } from "@/lib/cutPastes";
import { serverMakesPagesToCome } from "@/lib/runtimeConfigService";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { blockItemText } from "./blockItemLabels";
import { pasteCutRows } from "./cutRowsToCome";
import type { GraphBlock } from "@/contentGraph";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import type { PastedBlock } from "./markdownPaste";
import type { createNativeEditorUndoOwner } from "./nativeEditorUndoOwner";
import { requestEditorCopyIndicators, type CopyPlace } from "./nativeTiptapCopyIndicator";
import { followCutPlaces, pagesLeftToServer } from "./pagesToComePaste";
import { buttonsNameCopies, linesNameCopies, pastedButtons, pastedWithin } from "./pastedButtonSteps";
import { pasteBlocksAfter, pastedSpot, pastePlace, placePastedLines, standsAt } from "./pastedBlocksPut";
import { pastedHere } from "./cutBlocksBack";
import { copyPastedDatabases, databaseCopyRequests, madeOnServer, pageToComeOf, pastesCut, pastesCutItemsAlone, serverPasted, type ServerPasted } from "./serverPastedBlocks";
import { dispatchPastedBlocksMenu, type PastedBlocksMenuRequest } from "./textBlockClipboardModel";

/** What the editor's controller lends a paste of blocks the server makes. */
export type PasteCore<Held> = {
  adapter(): NativeEditorGraphAdapter;
  owner(): Pick<ReturnType<typeof createNativeEditorUndoOwner<Held>>, "run" | "follow" | "aside" | "holds" | "adoptServerBlocks" | "withNext"> | null;
  canWrite(): boolean;
  held(): Held;
  /** What is in hand once these blocks are chosen, with no caret. */
  choosing(ids: readonly string[]): Held;
  sync(): void;
  choosePasted(ids: readonly string[], copied?: boolean): void;
  chosenBlocks(): ReadonlySet<string> | undefined;
};

export type ServerPastePlace = {
  /** After this block, or last on the page without one. */
  afterId: string | null;
  /** The block is an empty line, whose place the paste takes. */
  emptyLine?: boolean;
  /** Above everything on the page, as its title hands a paste over; its Undo and Redo go on in the title. */
  titleStep?: (forward: boolean) => void;
  source?: PastedBlocksMenuRequest["source"] | null;
};

/**
 * A paste with blocks the server makes (serverPastedBlocks.ts): what the page
 * makes itself goes in at once, in order, chosen, each of the server's
 * holding its place, between lines or inside a pasted block, with "불러오는
 * 중..." until it comes there, one step of the page's history with them; one
 * ⌘Z before it came takes it away as it comes. Waiting for them all first
 * showed nothing for seconds, then each at the page's end (2026-11-08).
 * What couldn't come is said, a cut thing with where it is now. A button
 * pasted with them works on the copies (pastedButtonSteps.ts). Returns the
 * blocks put in at once.
 */
export function pasteServerBlocks<Held>(core: PasteCore<Held>, pasted: readonly PastedBlock[], { afterId, emptyLine = false, titleStep, source }: ServerPastePlace): string[] {
  if (!core.canWrite()) return [];
  const getAdapter = core.adapter, status = getAdapter().moveContext?.onStatus, blocks = pastedHere(pasted, getAdapter());
  const place = pastePlace(getAdapter(), afterId, emptyLine, !!titleStep);
  if (pastesCutItemsAlone(blocks) && serverMakesPagesToCome()) return pasteCutRows(core, blocks, place);
  const fromServer = serverPasted(blocks), requests = databaseCopyRequests(fromServer);
  // The sub-pages go in with the lines, theirs to come whatever becomes of this page (lib/pagesToCome.ts); the rest is brought from here.
  const { toCome, follow } = pagesLeftToServer(getAdapter(), blocks, fromServer, requests), items = fromServer.filter((item) => !toCome.has(item.block));
  const placed = new Map<PastedBlock, string>(), waiting = new Map<ServerPasted, string>(items.map((item) => [item, ""])), indicators = newId();
  const coming = new Map<PastedBlock, { id: string; parentId: string | null }>();
  let gone = false;
  const spotOf = (item: ServerPasted) => { followCutPlaces(getAdapter().graph, toCome, placed); return pastedSpot(getAdapter(), place, placed, coming, item); };
  // Each one still to come holds its place after the block it will follow, or first inside its own, till it is drawn there.
  const holdPlaces = () => requestEditorCopyIndicators(indicators, gone ? [] : [...waiting].flatMap(([item, until]): CopyPlace[] => {
    const { afterId: after, parentId: inside } = spotOf(item), held = until ? { until } : {};
    return after ? [{ after, ...held }] : inside ? [{ inside, ...held }] : [];
  }));
  const stands = (id: string | null | undefined): id is string => !!id && getAdapter().graph.blocks.some((block) => block.id === id);
  const made = () => { followCutPlaces(getAdapter().graph, toCome, placed); return blocks.map((block) => placed.get(block)).filter(stands); };
  const after = () => core.choosing(made());
  // The empty line pasted on goes once a block takes its place.
  const takePlace = () => { if (stands(place.replacing) && made().length) getAdapter().remove([place.replacing]); };
  const start = core.held(), undoOwner = core.owner();
  if (titleStep && blocks.some((block) => !madeOnServer(block) || toCome.has(block))) undoOwner?.withNext((forward) => queueMicrotask(() => titleStep(forward)));
  let step = undoOwner?.run(() => { placePastedLines(getAdapter(), place, blocks, toCome).forEach((id, block) => placed.set(block, id)); takePlace(); }, true, start, after) ?? null;
  let chosen = made();
  if (chosen.length) core.choosePasted(chosen, true);
  holdPlaces();
  // Left chosen as they were, the paste's blocks are chosen with what came since; one gone from the page left nothing of the choice.
  const stillChosen = () => { const now = core.chosenBlocks(); return !chosen.length || chosen.every((id) => now?.has(id) || !stands(id)) && [...now ?? []].every((id) => chosen.includes(id)); };
  const arrived = (item: ServerPasted, id: string | null) => {
    waiting.delete(item);
    coming.delete(item.block);
    if (!core.canWrite()) return;
    core.sync();
    const owner = core.owner();
    const put = () => {
      const spot = spotOf(item), adapter = getAdapter();
      // A page not copied is linked to, moved to its spot as a copy is (put in after nothing, it was last on the page).
      const made = id ?? pasteBlocksAfter(adapter, spot.afterId, [item.block])[0] ?? null;
      if (id) owner?.adoptServerBlocks([id]);
      if (made && !standsAt(getAdapter().graph, made, spot)) getAdapter().move(made, spot.parentId, spot.afterId);
      if (made) placed.set(item.block, made);
      takePlace();
    };
    const taken = step ? owner?.follow(step, put, after) : owner?.run(put, true, start, after);
    if (taken === null && step) {
      // Undone before it came: it goes, as the rest of the paste did.
      gone = true;
      holdPlaces();
      // It goes from the page, and so from the server's, once the page has it.
      const goes = (tries: number) => {
        if (stands(id)) core.owner()?.aside(() => getAdapter().remove([id]));
        else if (tries > 0 && core.canWrite()) window.setTimeout(() => goes(tries - 1), 100);
      };
      if (id) goes(50);
      return;
    }
    step = taken ?? step;
    holdPlaces();
    if (stillChosen()) core.choosePasted(chosen = made());
  };
  const spot = (item: ServerPasted, id: string | null) => {
    const where = spotOf(item);
    if (id) {
      waiting.set(item, id);
      coming.set(item.block, { id, parentId: where.parentId });
      holdPlaces();
    }
    return where;
  };
  // Undone before they all came, the paste starts no more of them.
  const undone = () => gone || !!step && core.owner()?.holds(step) === false;
  // The buttons, and the lines pasted in one block with a copy, name each copy once it is there, in the paste's own
  // step, those made while one is asked about next; one changed meanwhile keeps its change.
  let copies: { jobId: string; items: readonly ServerPasted[] }[] = [], naming = false;
  const page = {
    wanted: () => !!step && core.canWrite() && !undone(),
    write: (change: () => void) => { core.sync(); core.owner()?.follow(step!, change, after); },
    put: (block: GraphBlock, content: Record<string, unknown>) => getAdapter().updateBlock(block, content),
  };
  const nameCopies = async (): Promise<void> => {
    const made = copies, ids = (pasted: readonly PastedBlock[]) => pasted.map((block) => placed.get(block)).filter(stands);
    copies = [];
    if (!made.length) return;
    await buttonsNameCopies(getAdapter, made.map((copy) => copy.jobId), ids(pastedButtons(blocks)), page);
    for (const root of blocks.filter((block) => !madeOnServer(block))) {
      const inside = new Set(serverPasted([root]).map((item) => item.block)), here = made.filter((copy) => copy.items.some((item) => inside.has(item.block)));
      if (here.length) await linesNameCopies(getAdapter, here.map((copy) => copy.jobId), ids(pastedWithin([root])), page);
    }
    await nameCopies();
  };
  const copied = (jobId: string, from: readonly ServerPasted[]) => {
    copies.push({ jobId, items: from });
    if (naming) return;
    naming = true;
    void nameCopies().catch(() => undefined).finally(() => { naming = false; });
  };
  // A page cut comes under its own ID: chosen till then, it is chosen as it comes.
  let left = [...toCome.keys()].some((block) => pageToComeOf(block)?.moves);
  const chooseCut = () => {
    if (!left || !core.canWrite() || undone()) return;
    if (stillChosen() && chosen.some((id) => !stands(id))) { core.choosePasted(chosen = made()); if (step) step.after = after(); }
    window.setTimeout(chooseCut, 100);
  };
  chooseCut();
  const allCame = follow().finally(() => { left = false; });
  void copyPastedDatabases(getAdapter, items, spot, arrived, { wanted: () => core.canWrite() && !undone(), undone, copied, requests }).then(async ({ refused, cut }) => {
    if (cut) status?.(cutLeftWords(cut), "error");
    else if (refused) status?.(heldRefusalReason(refused) || blockItemText("database.duplicateFailed"), "error");
    // From another page they offer to sync with or link to where they came from, as other blocks do;
    // cut, nothing is left there to sync with, and nothing is offered.
    else if (source && !pastesCut(blocks) && (await allCame, core.canWrite()) && !undone() && made().length) dispatchPastedBlocksMenu({ blockIds: made(), source });
  }).finally(() => requestEditorCopyIndicators(indicators, []));
  return chosen;
}
