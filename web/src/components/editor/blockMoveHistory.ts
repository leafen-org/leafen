import { flushSync } from "react-dom";
import type { ContentGraph, GraphBlock, GraphBlockMove, GraphOperation } from "@/contentGraph";
import type { TextSpan } from "@/lib/types";
import type { Page } from "@/types";
import { createBlockMoveService, moveBlocksInOrder } from "@/lib/blockMoveService";
import { blockTextsNow, showBlockTextAhead } from "@/lib/blockTextAhead";
import { keepBlockTexts, type KeptBlockTextsBack } from "@/lib/blockTextKept";
import { holdLeaving } from "@/lib/leavingHeld";
import { holdingPageOf, type PageGraphStore } from "@/lib/pageGraphStore";
import { afterPageMade } from "@/lib/pagesNotYetMade";
import { tellPageEditedHere } from "@/lib/pageEditedHere";
import { holdRowsShown } from "@/lib/rowsShownAtPress";
import { editorBlockChildren } from "./editorBlockIndex";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { askMovedOffCaret, landMovedOffCaret, type MovedOffCaret } from "./blockMoveCaret";
import { type CaretLanding, caretMayGoOnceAnswered, caretOnceAnswered, focusEditableNextFrame } from "./focus";
import { startNativeEditorCommand } from "./nativeEditorUndoOwner";
import type { CommandAhead } from "./nativeEditorCommandSteps";
import { choosePageBlocks } from "./pageUndo";
import { blockMoveRefusal, turnedLinesBackChange } from "./turnedLinesBack";
import { placingBack } from "./blockPlacedBack";
import { hidePassingPages, pagesCarried, showPagesCarriedAhead, type PagesCarriedAhead } from "./pagesCarriedAhead";

// What a refused move says (turnedLinesBack.ts), for the moves this file starts.
export { blockMoveRefusal };

/** Where each block stands: after the one before it, which goes back first. */
export function blockPlaces(graph: ContentGraph, blockIds: readonly string[]) {
  return blockIds.flatMap((blockId): GraphBlockMove[] => {
    const block = graph.blocks.find((candidate) => candidate.id === blockId);
    if (!block) return [];
    const siblings = editorBlockChildren(graph, block.parentId);
    const before = siblings[siblings.findIndex((candidate) => candidate.id === blockId) - 1];
    return [{ blockId, parentId: block.parentId, afterId: before?.id ?? null }];
  });
}

/** The blocks and every block inside them. */
function blocksWithin(graph: ContentGraph, rootIds: readonly string[]) {
  const ids = new Set(rootIds);
  for (let grew = true; grew;) {
    grew = false;
    for (const block of graph.blocks) {
      if (block.parentId && ids.has(block.parentId) && !ids.has(block.id)) {
        ids.add(block.id);
        grew = true;
      }
    }
  }
  return ids;
}

// Blocks a step taking them back shows back now (showBlocksBack), with how many holds show them. A hold
// showing them gone till the page is read again without them (showBlocksGone) leaves them be from then on:
// a ⌘Z pressed before that read shows them back, and each hold drew the page again against the other with
// no end (2026-11-22: ⌘Z right after ⌘⇧P or "/페이지 위치:" to another page overflowed the stack, the blocks
// staying gone; lines made pages, kept gone after the step, left their pages and links in the page).
const blocksShownBack = new Map<string, number>();
// Whether a step taking them back shows any of these blocks back now: a hold showing them moved leaves them be.
export const shownBackNow = (ids: Iterable<string>) => [...ids].some((id) => blocksShownBack.has(id));

/**
 * Blocks going to another page shown gone from this one at once, at the
 * press (a press answers on
 * the next frame — they stayed until the server had moved them, a few round
 * trips): the open page (its graph store) and every graph it takes meanwhile
 * show them gone, until the page is read again once they are moved; refused,
 * they come back where they stood. Null where the open page doesn't hold
 * them (a row's page, an original's editor), which waits for the server.
 *
 * The store holds whichever page is open: the change is this page's alone,
 * while its editor shows it and the store still holds it (holdingPageOf: the
 * editor is let go a moment after the next page is read in). Another page opened
 * before the move settled — the one they went to, opened from its notice —
 * draws its own graph, the moved blocks in it once there, and the hold lets
 * go: held on, it took them out of that page too, for as long as it stayed
 * open (the page they left, no longer open, is no longer read again here).
 */
export function showBlocksGone(store: PageGraphStore | null | undefined, adapter: NativeEditorGraphAdapter, blockIds: readonly string[]) {
  const graph = adapter.graph;
  const ids = blocksWithin(graph, blockIds);
  const drawn = graph.blocks.filter((block) => ids.has(block.id));
  if (!store || !drawn.length || !store.get().blocks.some((block) => ids.has(block.id))) return null;
  const onItsPage = holdingPageOf(store), here = () => adapter.isCurrent() && onItsPage();
  // Shown back by a step taking them back (showBlocksBack), they are no longer kept gone.
  let takenBack = false;
  const keeps = () => !(takenBack ||= [...ids].some((id) => blocksShownBack.has(id)));
  const release = holdRowsShown(store,
    (now) => here() && keeps() && now.blocks.some((block) => ids.has(block.id)) ? { ...now, blocks: now.blocks.filter((block) => !ids.has(block.id)) } : now,
    (now) => {
      if (!here()) return now;
      const held = new Set(now.blocks.map(({ id }) => id));
      const back = drawn.filter((block) => !held.has(block.id));
      return back.length ? { ...now, blocks: [...now.blocks, ...back] } : now;
    });
  // Another page open, the hold has nothing of its own left to keep.
  const stop = store.subscribe(() => {
    if (here()) return;
    stop();
    release();
  });
  // Refused, they are drawn back at once, so what follows reads the page with them (putTurnedLinesBack).
  return {
    refused: () => { stop(); flushSync(() => release(true)); },
    moved: () => { stop(); release(); },
  };
}

/** The blocks and every block inside them as the page draws them now, which a move takes away. */
export function blocksDrawn(graph: ContentGraph, blockIds: readonly string[]) {
  const ids = blocksWithin(graph, blockIds);
  return graph.blocks.filter((block) => ids.has(block.id));
}

/** Blocks as drawn now with their text, which a ⌘Z of their move shows back (showMovedBack). */
type ShownBack = { drawn: GraphBlock[]; texts: Map<string, TextSpan[]> };

export function shownBack(adapter: NativeEditorGraphAdapter, blockIds: readonly string[]): ShownBack {
  const drawn = blocksDrawn(adapter.graph, blockIds), document = adapter.collaborationDocument;
  return { drawn, texts: document ? blockTextsNow(document, drawn.map(({ id }) => id)) : new Map() };
}

/**
 * Blocks a move took from this page shown back where they stood at once, for
 * the move's ⌘Z and its notice's "실행 취소" (a
 * press answers on the next frame — they came back once the server had moved
 * each back, 0.7 s on a NAS): as `drawn` before the move, each after the
 * block it stood after (`places`, placingBack), over every graph the page
 * takes meanwhile, without the `hidden` blocks (pages made around them, on
 * their way back) — while this page's editor shows it (showBlocksGone).
 * `rows` changes the databases drawn here and beside the page with them, and
 * takes the change back (a move into a database: its rows go). Answers how
 * to let go: once the server has them back, or refused, as before the press;
 * or, for a step of the page's own history that follows (a line made a page
 * going back to a line, turnBlocksIntoPageIn), with the blocks drawn at once
 * as that step finds them (`asMoved`: the page and its link as they went).
 * What it shows here — the line as it was, its page's link gone — taken for
 * the page's own, the step found nothing left to do and sent nothing for it;
 * and the page as read meanwhile is no help, the room's changes heard on it
 * made on what was shown. A hold showing them gone leaves them be from then
 * on (blocksShownBack).
 */
export function showBlocksBack(store: PageGraphStore | null | undefined, adapter: NativeEditorGraphAdapter, drawn: readonly GraphBlock[],
  places: readonly GraphBlockMove[], hidden: ReadonlySet<string> = new Set(),
  rows?: { shown: (graph: ContentGraph) => ContentGraph; undo: (graph: ContentGraph) => ContentGraph }) {
  if (!store) return () => undefined;
  const onItsPage = holdingPageOf(store), here = () => adapter.isCurrent() && onItsPage();
  // After the blocks they follow as each graph numbers them (placingBack).
  const placed = placingBack(drawn, places);
  const ids = new Set(drawn.map(({ id }) => id));
  const taken = (block: GraphBlock) => ids.has(block.id) || hidden.has(block.id);
  const before = store.get().blocks.filter(taken);
  const withBlocks = (now: ContentGraph, back: readonly GraphBlock[]) => {
    const there = now.blocks.filter(taken);
    if (there.length === back.length && there.every((block) => back.includes(block))) return now;
    return { ...now, blocks: [...now.blocks.filter((block) => !taken(block)), ...back] };
  };
  const same = (graph: ContentGraph) => graph;
  let counted = true;
  for (const id of ids) blocksShownBack.set(id, (blocksShownBack.get(id) ?? 0) + 1);
  const uncount = () => {
    if (!counted) return;
    counted = false;
    for (const id of ids) {
      const left = (blocksShownBack.get(id) ?? 1) - 1;
      if (left > 0) blocksShownBack.set(id, left); else blocksShownBack.delete(id);
    }
  };
  // In the press's own frame: behind it, a page's block came back 150 ms
  // after the key (NAS, CPU ×2), drawn behind the editor's own.
  const release = holdRowsShown(store,
    (now) => (rows?.shown ?? same)(here() ? withBlocks(now, placed(now)) : now),
    (now) => (rows?.undo ?? same)(here() ? withBlocks(now, before) : now), true);
  return (end: boolean | readonly GraphBlock[] = false) => {
    uncount();
    release(end === true);
    if (typeof end === "boolean") return;
    // Where they are shown, after the blocks they follow as the page numbers them now (placingBack).
    const at = new Map(placed(store.get()).map((block) => [block.id, block.position]));
    const asMoved = end.map((block) => ({ ...block, position: at.get(block.id) ?? block.position }));
    flushSync(() => store.set((now) => here() ? withBlocks(now, asMoved) : now));
  };
}

/**
 * Blocks moved to another page going there and back within this page's ⌘Z.
 * Moved, the caret is at the start of the page's
 * title. Moved back, chosen blocks are chosen again; a line that held the caret
 * does not get it back.
 *
 * Moved to their own page they go last on it (the server's block move): a
 * line that held the caret has it again where it
 * was in the line, and chosen blocks are no longer chosen; moved back, the
 * caret is at the start of the page's title.
 */
export function pageMove(adapter: NativeEditorGraphAdapter, blockIds: readonly string[], chosen: boolean, destinationPageId: string, caret?: number,
  store?: PageGraphStore | null, { turned }: {
    /**
     * Lines made pages to move (turnBlocksIntoPageIn): shown back as these
     * lines, without their pages' links, till their moves back have made them
     * these lines again (arrivalOf); the pages and links `asMoved`, the pages
     * listed as `made` till the server lists them. Their moves make them pages
     * there and their links here (`landing`); `again` shows that here again for ⌘⇧Z, till what it answers;
     * `heldTillRead`, what showed it from the press, is let go once the page is read after the move.
     */
    turned?: ShownBack & { links: ReadonlySet<string>; asMoved: GraphBlock[]; made: readonly Page[]; again(): (refused?: boolean) => void;
      landing(blockId: string): { arrivalChange: GraphOperation[]; departureChange: GraphOperation[] }; heldTillRead?: () => void };
  } = {}) {
  const context = adapter.moveContext;
  if (!context) throw new Error("The page cannot move blocks.");
  const { session } = context, sourcePageId = adapter.pageId, sync = adapter.graphSync;
  const moves = createBlockMoveService(session), places = blockPlaces(adapter.graph, blockIds);
  const ownPage = destinationPageId === sourcePageId;
  // Going to another page they leave this one at the press (showBlocksGone),
  // and come back at the press of their ⌘Z (showMovedBack).
  const leaveAtOnce = !ownPage && leavesAtOnce(store, blockIds);
  // The blocks as they were drawn and their text as they went, which their ⌘Z shows back (showMovedBack).
  let went: ShownBack | null = null;
  // The pages they carry, reckoned as they first go, listed where they go from each press (pagesCarriedAhead.ts).
  let carriedIds: readonly string[] | null = null, carried: PagesCarriedAhead | null = null;
  const carry = (toPageId: string | null) => {
    carriedIds ??= ownPage ? [] : pagesCarried(adapter.graph, blockIds);
    carried = toPageId ? showPagesCarriedAhead(context, carriedIds, toPageId, toPageId === destinationPageId ? turned?.made : []) : null;
  };
  // The lines' text the move takes, kept for the undo of what was typed in them (blockTextKept.ts).
  let keptText: KeptBlockTextsBack | null = null;
  // The blocks move once the page they go to is made, one made here first included (pagesNotYetMade).
  const moveThere = async (signal?: AbortSignal) => {
    if (!ownPage) keptText = keepBlockTexts(adapter.collaborationDocument, (turned?.drawn ?? blocksDrawn(adapter.graph, blockIds)).map(({ id }) => id));
    if (leaveAtOnce) went = turned ?? shownBack(adapter, blockIds);
    const shown = leaveAtOnce ? showBlocksGone(store, adapter, blockIds) : null;
    carry(destinationPageId);
    // Till the server has taken them in, leaving the tab asks first (leavingHeld.ts).
    const leaving = holdLeaving();
    try {
      if (sync && !(await sync.flush())) throw new Error("The page's changes could not be saved.");
      await afterPageMade(destinationPageId, signal);
      await moveBlocksInOrder(moves, { blockIds, destinationPageId, sourcePageId, signal, landing: turned?.landing, accepted: leaving });
      // Both pages are edited by it, as the server notes it (block_move_page_edits.go).
      const edit = { updatedAt: new Date().toISOString(), lastEditedBy: session.user.id };
      for (const id of new Set([destinationPageId, sourcePageId])) tellPageEditedHere({ id, ...edit });
    } catch (error) {
      shown?.refused();
      throw error;
    } finally {
      leaving();
    }
    return shown;
  };
  // Taken back from the page they went to, they stand where they were drawn
  // at the press, their lines with the text they went with (a press answers
  // on the next frame — they came back once the
  // server had moved each back, 0.3–0.75 s on a NAS-class server, and drawn
  // before then a line stood empty, its text coming with the server's move).
  // Let go once the page is read with them back — the server takes each back
  // and then puts it after the block it stood after, and a change heard
  // between those would draw it where the first left it; refused, they go again.
  // What is typed into them meanwhile goes into their text a task past the step (`done`), after the history's own half.
  const showMovedBack = () => {
    const document = adapter.collaborationDocument;
    if (!went || !store || !document) return null;
    let stepDone = () => {};
    const texts = showBlockTextAhead(document, went.texts, { joinAfter: new Promise<void>((done) => { stepDone = done; }) });
    const release = showBlocksBack(store, adapter, went.drawn, places, turned?.links);
    // Lines made pages come back as lines with the move itself, their links
    // gone (the move's arrival change, below). The move not done after all
    // (letGo), they stand as the page has them: lines made pages that didn't
    // go are lines again here (turnBlocksIntoPageIn).
    return { moved: () => release(), done: () => window.setTimeout(stepDone), refused: () => { release(true); texts(); },
      letGo: () => { release(); texts(); } };
  };
  // A ⌘Z pressed before the move has landed shows them back at its key, its caret asked for then, and the step,
  // once the move has landed, takes them back from there (landingNativeEditorCommand's `ahead`).
  // Leaving the tab asks first from that key till the server has them back (leavingHeld.ts).
  // On their own page nothing shows ahead, but its caret is asked for at the key: asked once the move had landed, a
  // letter typed right after the ⌘Z went into the line the move gave the caret back, its room showing the move before
  // its answer came (2026-12-01, NAS-class server, CPU ×2: three of three; fast, none).
  type StepAhead = { asked: MovedOffCaret; back: ReturnType<typeof showMovedBack>; leaving: () => void };
  const ownPageCaret = (forward: boolean): MovedOffCaret => forward ? askMovedOffCaret(true, arrivesWithCaret)
    : { forward, land: chosen ? null : caretOnceAnswered(), mayGo: caretMayGoOnceAnswered() };
  const ahead: CommandAhead<StepAhead> = {
    show: (forward) => {
      if (ownPage) return { asked: ownPageCaret(forward), back: null, leaving: () => undefined };
      const back = forward ? null : showMovedBack();
      return back && { asked: askMovedOffCaret(false, arrivesWithCaret), back, leaving: holdLeaving() };
    },
    drop: (shown) => { shown.leaving(); shown.back?.letGo(); shown.asked.land?.(null); },
  };
  // Taken back to another page, their move makes, as each block lands, its place again — after the block it stood
  // after — and for a line made a page that line again, its link gone (arrivalChange, block_move_arrival.go): one
  // step on the server, which leaving, reloading or closing the tab cannot cut, where the editor sent each after
  // the move had ended (2026-11-30, NAS: three of four reloads 1.5 s after ⌘Z left the page and its link).
  // The lines' change is made once for them all and found by each line, not made again from them all for each.
  let linesBack: Map<string, GraphOperation[]> | null = null;
  const arrivalOf = (place: GraphBlockMove): GraphOperation[] => {
    if (turned && !linesBack?.size) {
      const lineOf = new Map(turned.asMoved.filter((block) => turned.links.has(block.id)).map((link) => [link.id, String(link.content.childPageId)]));
      linesBack = new Map();
      for (const operation of turnedLinesBackChange(turned.asMoved, turned.drawn, [...turned.links]).operations) {
        const id = operation.kind === "upsertBlock" ? operation.block.id : operation.kind === "deleteBlock" ? lineOf.get(operation.deletion.blockId) : undefined;
        if (id) linesBack.set(id, [...linesBack.get(id) ?? [], operation]);
      }
    }
    return [{ kind: "moveBlock", move: place }, ...linesBack?.get(place.blockId) ?? []];
  };
  // The caret's place once the blocks are there is asked for as what moves
  // them begins (`land`), what is typed till then typed there (caretOnceAnswered).
  // Put there once the frame after is drawn: at once, 1,001 lines made pages laid the page out again in the press, 2.6 s of it at CPU ×4.
  const caretAtTitle = (land: CaretLanding) => land({ key: `title:${sourcePageId}`, position: "start" }, true);
  // The page draws them last on their own page: the server's move read back by the room or by the page read again,
  // whichever comes first (2026-11-22: waiting for a read of its own after the move's, a second and more on this
  // Mac, at times past the five seconds what is typed is held, the caret never came back to the line moved).
  const drawnLast = () => new Promise<void>((resolve) => {
    const last = () => {
      const shown = editorBlockChildren(store!.drawn(), null).slice(-blockIds.length);
      return shown.length === blockIds.length && shown.every((block, index) => block.id === blockIds[index]);
    };
    const stop = store && !last() ? store.subscribeDrawn(() => { if (last()) done(); }) : null;
    const done = () => { stop?.(); resolve(); };
    if (store && !stop) done();
    else void (sync?.reread() ?? Promise.resolve(false)).finally(done);
  });
  // Where the caret goes on their own page once it shows them last (landed): a line's back in it, chosen blocks let go of.
  const landed = (land: CaretLanding | null) => void (async () => {
    await drawnLast();
    if (chosen) choosePageBlocks(sourcePageId, []);
    else if (caret !== undefined && blockIds[0]) {
      if (land) land({ key: blockIds[0], position: caret }, true); else focusEditableNextFrame(blockIds[0], caret);
    }
  })();
  // Gone to another page, the move, its ⌘Z and its ⌘⇧Z leave the caret by
  // the rule a move into a database keeps too (blockMoveCaret.ts): at the
  // start of the title when a line the caret was in went, or lines made pages
  // ("페이지 위치:"), and none for chosen blocks — a line chosen by Escape then
  // ⌘⇧P, a link duplicated by ⋮⋮ "복제" then ⌘⇧P, a line chosen by its ⋮⋮
  // then Escape then ⌘⇧P, and ⋮⋮ "옮기기", and two
  // lines chosen by Escape and ⇧↓.
  const arrivesWithCaret = ownPage ? !chosen && caret !== undefined : caret !== undefined || Boolean(turned);
  // As the move lands: off the page by that rule; on their own page a line's caret once it shows them last, else none.
  const arrived = (asked: MovedOffCaret) => ownPage && arrivesWithCaret ? landed(asked.land) : landMovedOffCaret(asked, caretAtTitle);
  return {
    blockIds,
    arrivesWithCaret,
    arrived,
    caretAtTitle,
    leaveAtOnce,
    ownPage,
    ahead,
    scope: `${adapter.workspaceId}/${sourcePageId}/${session.user.id}`,
    go: async (signal?: AbortSignal) => {
      // The pages they carry show as the list read after the move, or its refusal, has them.
      let shown: Awaited<ReturnType<typeof moveThere>>;
      try { shown = await moveThere(signal); } finally { carried?.done(context.onPagesChanged?.()); }
      // Read again without them, they are no longer held gone; the read failing, they stay gone.
      void (shown && sync ? sync.reread() : Promise.resolve(false)).then((read) => { if (read) shown?.moved(); turned?.heldTillRead?.(); });
    },
    // `there`, once the server has them on the page the step takes them to, before they are placed and read again;
    // `shown`, what its key showed before the move had landed (ahead).
    step: async (forward: boolean, there?: () => void, shown?: StepAhead) => {
      // The caret it leaves, asked for at its key (askMovedOffCaret); taken back on their own page, a line's at the title.
      const asked: MovedOffCaret = shown?.asked ?? (ownPage ? ownPageCaret(forward) : askMovedOffCaret(forward, arrivesWithCaret));
      const back = shown ? shown.back : forward || ownPage ? null : showMovedBack();
      // Taken back, leaving the tab asks first till the server has them back (leavingHeld.ts), from the key on.
      const leaving = shown?.leaving ?? (forward || ownPage ? () => undefined : holdLeaving());
      // Taken back, the pages they carry are listed on this page again from the key; lines made pages go back to lines, listed nowhere till they have.
      if (!forward && turned) carried = hidePassingPages(context, blockIds, async () => { await sync?.flush(); });
      else if (!forward) carry(ownPage ? null : sourcePageId);
      // Lines made pages here again, shown till the page is read with them, and carried by their moves.
      const again = forward ? turned?.again() : undefined;
      try {
        const shown = forward ? await moveThere() : null;
        // Taken back all at once, as one move, on their own page too — each to its place: all of them or none, however
        // many (a change of their places, as their own page's ⌘Z sent, took no more than 1,000).
        const [first, ...following] = places;
        if (!forward && first) {
          await moves.move({ blockId: first.blockId, followingBlockIds: following.map(({ blockId }) => blockId),
            destinationPageId: sourcePageId, sourcePageId: ownPage ? sourcePageId : destinationPageId, onAccepted: leaving,
            arrivalChange: ownPage ? places.map((place): GraphOperation => ({ kind: "moveBlock", move: place })) : places.flatMap(arrivalOf) });
          // The page they went to no longer reads them.
          there?.();
        }
        leaving();
        const read = await sync?.reread();
        // Lines made pages are back with the step; what was inside them comes as they turn back.
        if (!forward) await keptText?.(turned ? blockIds : undefined);
        back?.moved();
        again?.();
        if (read) shown?.moved();
        const listed = context.onPagesChanged?.();
        carried?.done(listed);
        // Done again, as the move landed (arrived); on their own page chosen blocks are let go of too; taken back,
        // chosen blocks are chosen again — with the blocks, not behind the page list read again: what was typed since
        // the key, held for the caret five seconds at most, went back where it was typed while a list of thousands of
        // pages read on (2026-12-01, NAS-class server, its ⌘Z's caret 7 s on).
        if (forward) void (ownPage ? landed(asked.land) : arrived(asked));
        else landMovedOffCaret(asked, caretAtTitle, chosen ? { pageId: sourcePageId, blockIds } : undefined);
        await listed;
        back?.done();
        return true;
      } catch (error) {
        leaving();
        again?.(true);
        asked.land?.(null);
        back?.refused();
        carried?.done(context.onPagesChanged?.());
        context.onStatus?.(blockMoveRefusal(error), "error");
        await sync?.reread();
        return false;
      }
    },
  };
}

/** Whether blocks going to another page leave the page the store draws at the press: it draws them (pageMove). */
export function leavesAtOnce(store: PageGraphStore | null | undefined, blockIds: readonly string[]) {
  const drawn = new Set(store?.get().blocks.map(({ id }) => id));
  return blockIds.some((id) => drawn.has(id));
}

/**
 * Moves blocks to another page, or last on their own, in their order; `caret`
 * is where the caret was in the line moved, if it was in one. What it answers
 * sets the caret once what asked has closed.
 */
export async function moveBlocksToPage(
  adapter: NativeEditorGraphAdapter, blockIds: readonly string[], chosen: boolean, destinationPageId: string, signal?: AbortSignal,
  caret?: number, store?: PageGraphStore | null,
) {
  const move = pageMove(adapter, blockIds, chosen, destinationPageId, caret, store);
  // The caret the move leaves, asked for at the press (askMovedOffCaret).
  const asked = askMovedOffCaret(true, move.arrivesWithCaret);
  const moving = recordedFromStart(move, signal);
  if (!move.leaveAtOnce && !move.ownPage) {
    await moving.catch((error: unknown) => { asked.land?.(null); throw error; });
    return () => move.arrived(asked);
  }
  // Gone from the page at the press, or last on their own page once the server has moved them, the caret where the
  // move leaves it as what asked closes; refused, they are back where they stood and it says why. What asked closes
  // at once: a ⌘Z pressed right after takes the move back, waiting for it (startNativeEditorCommand) — held open till
  // the move had landed, the key went to it and the browser took back the letter typed last (2026-11-30).
  void moving.catch((error: unknown) => {
    adapter.moveContext?.onStatus?.(blockMoveRefusal(error), "error");
    void adapter.graphSync?.reread();
  });
  return () => move.arrived(asked);
}

/**
 * moveBlocksToPage for an inline database opened alone, answering how its
 * notice's "실행 취소" takes it back to its place:
 * `back` once the server has it there, before the page is read again; whether it went.
 */
export async function moveBlocksToPageUndoable(
  adapter: NativeEditorGraphAdapter, blockIds: readonly string[], destinationPageId: string, signal?: AbortSignal,
) {
  const move = pageMove(adapter, blockIds, false, destinationPageId);
  await recordedFromStart(move, signal);
  return (back?: () => void) => move.step(false, back);
}

/** The move goes as one step of the page's ⌘Z from its start, a ⌘Z meanwhile waiting for it (startNativeEditorCommand). */
async function recordedFromStart(move: ReturnType<typeof pageMove>, signal?: AbortSignal) {
  const command = startNativeEditorCommand(move.scope, `move-blocks:${move.blockIds[0]}:${Date.now()}`, move.ahead);
  try {
    await move.go(signal);
  } catch (error) {
    command.fail();
    throw error;
  }
  command.land((forward, shown) => move.step(forward, undefined, shown));
}

/** Moves blocks of the page an editor shows to another page, from outside that editor. */
type DroppedBlockMove = (blockIds: readonly string[], destinationPageId: string) => Promise<unknown>;
const droppedBlockMoves = new Map<string, DroppedBlockMove>();

/**
 * Blocks dragged from a page onto another page in the sidebar move as its
 * move dialog moves them (moveBlocksToPage): gone from the page at the drop,
 * one step of its ⌘Z, and taken back they are chosen where they stood, with
 * no notice. A whole page's editor offers
 * this while it shows the page; answers how to stop.
 */
export function offerDroppedBlockMove(adapter: NativeEditorGraphAdapter, store: PageGraphStore | null) {
  const pageId = adapter.pageId;
  // The page is read again once they are moved, as after the dialog's move.
  const move: DroppedBlockMove = (blockIds, destinationPageId) =>
    moveBlocksToPage(adapter, blockIds, true, destinationPageId, undefined, undefined, store).then(() => adapter.graphSync?.reread());
  droppedBlockMoves.set(pageId, move);
  return () => {
    if (droppedBlockMoves.get(pageId) === move) droppedBlockMoves.delete(pageId);
  };
}

/** The move offered for blocks dragged out of a page's editor, while it shows the page. */
export function droppedBlockMove(pageId: string): DroppedBlockMove | undefined {
  return droppedBlockMoves.get(pageId);
}
