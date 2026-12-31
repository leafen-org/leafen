import type { Dispatch, SetStateAction } from "react";
import type { GraphBlock, GraphOperation } from "@/contentGraph";
import { graphTextBlockTypes } from "@/contentGraphWire.generated";
import { i18next } from "@/i18n";
import { blockTextsNow, showBlockTextAhead } from "@/lib/blockTextAhead";
import { keepBlockTexts, type KeptBlockTextsBack } from "@/lib/blockTextKept";
import { createBlockMoveService } from "@/lib/blockMoveService";
import { holdLeaving } from "@/lib/leavingHeld";
import { newId } from "@/lib/ids";
import type { PageGraphStore } from "@/lib/pageGraphStore";
import { holdPagesUntilMoved } from "@/lib/pagesMadeByMoves";
import { pageNamesNow } from "@/lib/pageNames";
import { fullPageDatabaseSource } from "@/lib/relationDatabaseSearch";
import { graphsDrawn, holdRowsShown, rowsDrawn, withoutRows, withoutRowsWhereDrawn, withRowsAsDrawn } from "@/lib/rowsShownAtPress";
import { withPageAsRow, withPagesUnder } from "@/components/pagesIntoDatabase";
import type { Bootstrap, Page } from "@/types";
import { askMovedOffCaret, landMovedOffCaret, type MovedOffCaret } from "./blockMoveCaret";
import { blockPlaces, blocksDrawn, showBlocksBack, showBlocksGone } from "./blockMoveHistory";
import { editorBlockChildren, editorDescendantIds } from "./editorBlockIndex";
import { plainTitleOf } from "@/lib/closedMentions";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import type { CaretLanding } from "./focus";
import { carryGraphChanges } from "./graphChangesCarried";
import { isPageBlock } from "./nativeEditorGraphAdapter";
import { hidePassingPages } from "./pagesCarriedAhead";
import { dropNativeEditorCommand, startNativeEditorCommand } from "./nativeEditorUndoOwner";
import type { CommandAhead } from "./nativeEditorCommandSteps";
import { blockMoveRefusal, turnedLinesBackChange, turnLinesBackHere } from "./turnedLinesBack";

/**
 * Blocks moved into a full-page database become its rows. A block with
 * words, or a divider, turns
 * into a page where it stands — its words with their formatting the title,
 * the blocks inside it the body, a callout's icon its icon
 * (child_page_blocks.go) — and that page goes in before the database's first
 * row, so blocks moved together stand last one first. A to-do's check goes
 * with it into the database's "체크 표시됨" checkbox, which the first to-do
 * makes (page_row_todo_check.go) and ⌘Z takes away again for good. Any other block,
 * as an image, goes into the body of a new untitled row there: a page made
 * around it where it stands. A page's block takes its page in after the last
 * row, said as a page's move is, with "이동" and "실행 취소". The caret goes
 * where blocks moved off their page leave it (blockMoveCaret.ts); all of it
 * is one ⌘Z, which brings the blocks back where they stood.
 *
 * All of it shows at the press (a press answers on
 * the next frame — the window stayed up until the database's source was
 * read, each block made a page and moved, and the page read again): the
 * window closes, the blocks leave the page and a page's block the sidebar,
 * the notice comes, and where the open page or a sidebar section draws the
 * database the blocks stand as its rows, by their words, where the server
 * puts them — held over every read until the server moved them. The server's
 * work goes on behind; refused, the blocks come back where they stood (those
 * made pages lines again), their rows go, the pages are back in the sidebar,
 * the notice goes and why it failed is said.
 */

const BECOME_ROWS = new Set<string>([...graphTextBlockTypes, "divider"]);

/**
 * Whether the blocks moving are or hold a database — one a page's body
 * holds, or a full-page one's block — which no database takes: "옮기기"
 * dims every database for them.
 */
export function blocksMoveDatabase(graph: NativeEditorGraphAdapter["graph"], blockIds: readonly string[], pages: readonly Page[]) {
  return blockIds.some((id) => {
    const block = graph.blocks.find((candidate) => candidate.id === id);
    return block?.type === "inline_database" || (block !== undefined && isPageBlock(block)
      && pages.some((page) => page.id === block.id && page.kind === "database"));
  });
}

/**
 * What a block move's list leaves out for the blocks moving: databases where
 * they are or hold one (blocksMoveDatabase), and the pages moving with them —
 * a sub-page among them or in one of them, which can't take itself
 * (BlockMoveInput.movingPageIds). A database chosen takes them as its rows,
 * locked or not (BlockMoveInput.intoItems).
 */
export function blocksMoving(graph: NativeEditorGraphAdapter["graph"], blockIds: readonly string[], pages: readonly Page[]) {
  const moving = editorDescendantIds(graph, blockIds);
  return {
    intoItems: true,
    databaseMoving: blocksMoveDatabase(graph, blockIds, pages),
    movingPageIds: graph.blocks.filter((block) => moving.has(block.id) && isPageBlock(block)).map((block) => block.id),
  };
}

/**
 * What a page's block moved alone into the database says, with the page to
 * go to and its undo; it answers how to take the notice away.
 */
export type BlockMoveDatabaseNotice = (message: string, pageId: string, undo: () => void) => (() => void) | void;

/**
 * A database's data source as the open page or a sidebar section beside it
 * draws it: its own at its page's root, or the block that names it.
 */
function databaseSourceShown(store: PageGraphStore | null, database: Page) {
  for (const graph of graphsDrawn(store)) {
    const container = graph.databaseContainers.find((item) => item.kind === "source"
      && (item.blockId === database.id || (item.pageId === database.id && !item.parentBlockId)));
    const id = container && graph.blocks.find((block) => block.id === container.blockId)?.content.dataSourceId;
    if (container && typeof id === "string" && id) return { id, pageId: container.pageId };
  }
  return undefined;
}

/**
 * Moves blocks, in their order, into the full-page database `database` is
 * the page of, shown so at the press. What it answers sets the caret, and
 * says where a page went, once what asked has closed.
 */
export async function moveBlocksIntoDatabase(
  adapter: NativeEditorGraphAdapter, blockIds: readonly string[], chosen: boolean, database: Page,
  options: { notice?: BlockMoveDatabaseNotice; store?: PageGraphStore | null; setData?: Dispatch<SetStateAction<Bootstrap>> } = {},
) {
  const context = adapter.moveContext;
  if (!context) throw new Error("The page cannot move blocks.");
  const { session } = context, sourcePageId = adapter.pageId, sync = adapter.graphSync, store = options.store ?? null;
  const graph = adapter.graph;
  const blockOf = (id: string) => graph.blocks.find((block) => block.id === id);
  const turned = blockIds.filter((id) => BECOME_ROWS.has(blockOf(id)?.type ?? "") && !isPageBlock(blockOf(id)));
  const wrapped = blockIds.filter((id) => !turned.includes(id) && !isPageBlock(blockOf(id)));
  // A to-do's check, read before it becomes a page.
  const checks = new Map(blockIds.flatMap((id) => {
    const block = blockOf(id);
    return block?.type === "to_do" ? [[id, block.content.checked === true] as const] : [];
  }));
  const places = blockPlaces(graph, blockIds);
  const scope = `${adapter.workspaceId}/${sourcePageId}/${session.user.id}`;
  const key = `move-blocks-into:${blockIds[0]}:${Date.now()}`;
  const moves = createBlockMoveService(session);
  // The database's source, as drawn here or read behind the press.
  const known = databaseSourceShown(store, database);
  let source = known;
  // The page each block goes in as: its own, one it is made into, or one
  // made around it, by the IDs given those (new each time it goes in).
  const freshWrappers = () => new Map(wrapped.map((id) => [id, newId()]));
  const rowPagesOf = (wrappers: ReadonlyMap<string, string>) => blockIds.map((id) => {
    const block = blockOf(id);
    if (isPageBlock(block)) {
      return { first: false, page: context.pages.find((page) => page.id === id) ?? { id, title: String(block?.content.childPageTitle ?? "") } };
    }
    const title = turned.includes(id) && block ? adapter.text(block) : "";
    return { first: true, page: { id: wrappers.get(id) ?? id, title, createdBy: session.user.id, lastEditedBy: session.user.id } };
  });
  // The blocks as drawn before the move, which its ⌘Z shows back (showBlocksBack), and the lines made pages as they
  // went in, which it turns back into these lines.
  const drawnBlocks = blocksDrawn(graph, blockIds);
  let asTurned: GraphBlock[] = [];
  // Their words as they went, which their ⌘Z shows back with them, what is typed into them meanwhile written in once
  // the step is done (blockTextAhead.ts): lines made rows keep their text here all along, the rest leave with them.
  const textDocument = adapter.collaborationDocument;
  const wentTexts = textDocument ? blockTextsNow(textDocument, drawnBlocks.map(({ id }) => id)) : new Map<string, never>();
  const showTextsBack = () => {
    let stepDone = () => {};
    const joinAfter = new Promise<void>((done) => { stepDone = done; });
    const part = (staying: boolean) => new Map([...wentTexts].filter(([id]) => turned.includes(id) === staying));
    const releases = textDocument ? [true, false].map((staying) => showBlockTextAhead(textDocument, part(staying), { joinAfter, staying })) : [];
    return { done: () => window.setTimeout(stepDone), letGo: () => { for (const release of releases) release(); } };
  };
  const leaving = withPagesUnder(context.pages, blockIds.filter((id) => isPageBlock(blockOf(id))));
  const listed = context.pages.filter(({ id }) => leaving.has(id));
  const listPages = (shown: boolean) => {
    if (listed.length) options.setData?.((current) => ({ ...current, pages: [...current.pages.filter(({ id }) => !leaving.has(id)), ...(shown ? listed : [])] }));
  };
  // The rows the blocks went in as, in the order they went in, each with the
  // block a page was made around (still a page here until it went in), and
  // the checkbox the to-dos may have made.
  const rowIds: { rowId: string; wrapped?: string; inDatabase: boolean }[] = [];
  let checkbox = "";
  const flush = async () => {
    if (sync && !(await sync.flush())) throw new Error("The page's changes could not be saved.");
  };
  // The lines made pages and the pages made around blocks only pass through this page (hidePassingPages). Nor
  // are the latter drawn in its body: their blocks, read meanwhile, showed for some 50 ms as the block went in
  // and at ⌘⇧Z (2026-11-29).
  const hidePassing = (wrapperIds: Iterable<string>) => {
    const around = new Set(wrapperIds), pages = hidePassingPages(context, [...turned, ...around], async () => sync?.flush());
    const drawn = around.size ? holdRowsShown(store, (now) => now.blocks.some(({ id }) => around.has(id))
      ? { ...now, blocks: now.blocks.filter(({ id }) => !around.has(id)) } : now, (now) => now, true) : null;
    return { done: () => { drawn?.(); pages?.done(); } };
  };
  // The title's caret is asked for as what moves them begins (`land`), what
  // is typed till then typed there (caretOnceAnswered), and put there once the frame after is drawn (pageMove's).
  const caretAtTitle = (land: CaretLanding) => land({ key: `title:${sourcePageId}`, position: "start" }, true);
  // The lines made pages where they stand, drawn here at once — gone at once too (showGoingIn) — and carried by the
  // move, no change of this page's own nor a step of its history (graphChangesCarried.ts): sent first, a line left
  // a sub-page here when the tab was closed before its page went in (2026-11-30, NAS-class server, three of three).
  const linesMadePages = () => turned.length ? carryGraphChanges(sourcePageId, () => {
    adapter.changeType(turned, "child_page", { ownTurn: true });
    // Listed here as the change made them, they are hidden at once (hidePassing).
    context.showPagesAhead?.();
    asTurned = blocksDrawn(adapter.graph, turned);
  }) : [];
  // Each block without words goes in a new untitled page made where it stands, by the IDs its row was shown by.
  const madeAround = (wrappers: ReadonlyMap<string, string>) => wrapped.flatMap((blockId): GraphOperation[] => {
    const block = blockOf(blockId)!, pageId = wrappers.get(blockId)!;
    const siblings = editorBlockChildren(graph, block.parentId);
    const before = siblings.slice(0, siblings.findIndex((candidate) => candidate.id === blockId)).reverse()
      .find((candidate) => !blockIds.includes(candidate.id));
    return [
      { kind: "upsertBlock", block: { id: pageId, parentId: block.parentId, afterId: before?.id ?? null, position: block.position,
        type: "child_page", content: { childPageId: pageId, childPageTitle: "" } } },
      { kind: "moveBlock", move: { blockId, parentId: pageId, afterId: null } },
    ];
  });
  // They go in as one move on the server, all of them or, refused, none (block_move_rows.go): each made a page where
  // it stands, or its own page, and that page into the database as its row, in their order. Till the server has
  // taken it in, leaving the tab asks first (leavingHeld.ts); then it goes on there whatever this tab does.
  const goIn = async (wrappers: ReadonlyMap<string, string>, lines: readonly GraphOperation[]) => {
    if (!source) throw new Error("The database was not found.");
    await flush();
    checkbox = newId();
    // The rows they go in as, which a ⌘Z pressed meanwhile takes out of the database where it is drawn (showComingBack).
    rowIds.splice(0, rowIds.length, ...blockIds.map((id) => wrappers.has(id)
      ? { rowId: wrappers.get(id)!, wrapped: id, inDatabase: true } : { rowId: id, inDatabase: true }));
    const asking = holdLeaving();
    try {
      await moves.move({
        blockId: blockIds[0], followingBlockIds: blockIds.slice(1), sourcePageId, destinationPageId: source.pageId,
        dataSourceId: source.id, checkedPropertyId: checkbox, departureChange: [...lines, ...madeAround(wrappers)], onAccepted: asking,
      });
    } catch (error) {
      rowIds.length = 0;
      throw error;
    } finally {
      asking();
    }
  };
  // Taken back as one move on the server too (block_move_rows_back.go): each row out of the database as the page it
  // went in as, where its block stood, a line made a page that line again, a page made around a block gone once the
  // block is out of it, and the checkbox the to-dos made gone for good (not into the database's deleted properties;
  // one they found stays) — all of it before it is answered done. Sent as requests of
  // their own, left between them a line stayed a page here or a row stayed in the database.
  const goBack = async (leaving: () => void) => {
    if (!source || rowIds.length === 0) return;
    const wrapperOf = new Map(rowIds.flatMap(({ rowId, wrapped }) => wrapped ? [[wrapped, rowId] as const] : []));
    const root = (id: string | null) => id === null ? null : wrapperOf.get(id) ?? id;
    const arrivalChange: GraphOperation[] = [
      ...places.map((place): GraphOperation => ({ kind: "moveBlock", move: { ...place, blockId: root(place.blockId)!, afterId: root(place.afterId) } })),
      ...turnedLinesBackChange(asTurned, drawnBlocks).operations,
      ...[...wrapperOf.values()].map((blockId): GraphOperation => ({ kind: "deleteBlock", deletion: { blockId } })),
    ];
    const [first, ...following] = rowIds.map(({ rowId }) => rowId);
    await moves.move({ blockId: first!, followingBlockIds: following, sourcePageId: source.pageId, destinationPageId: sourcePageId,
      dataSourceId: source.id, checkedPropertyId: checks.size > 0 ? checkbox : "", arrivalChange, onAccepted: leaving });
    rowIds.length = 0;
  };
  const settle = async () => {
    await sync?.reread();
    await context.onPagesChanged?.();
  };
  // Going in, at the press: the blocks leave the page — before those with
  // words become pages, which then draw as gone at once, not as pages for a
  // frame — a page's block the sidebar with the pages under it, and the
  // rows stand in the database once its source is known; let go once the
  // server moved them and the page was read again, or refused.
  // What the last step going in still shows till the page is read again: a step coming back before then lets
  // it go, or its rows and theirs redrew the page against each other with no end (2026-11-22: a line moved
  // into a database, then ⌘Z at once, overflowed the stack; showBlocksGone's blocks yield the same way).
  let goingIn: { moved: () => void } | null = null;
  // Text that leaves this page with them, kept for the undo of what was typed in it (blockTextKept.ts): what
  // stands inside a line made a row, and blocks going into a page made around them, which coming back brings.
  let keptText: KeptBlockTextsBack | null = null;
  const showGoingIn = (wrappers: ReadonlyMap<string, string>) => {
    keptText = keepBlockTexts(adapter.collaborationDocument, drawnBlocks.map(({ id }) => id));
    const passing = hidePassing(wrappers.values());
    const gone = showBlocksGone(store, adapter, blockIds);
    listPages(false);
    let holds: ((refused?: boolean) => void)[] = [];
    const showRows = (dataSourceId: string) => {
      holds = rowPagesOf(wrappers).map(({ page, first }) => holdRowsShown(store, withPageAsRow(page, dataSourceId, first), withoutRows(new Set([page.id]))));
    };
    if (source) showRows(source.id);
    const shown = {
      showRows: (dataSourceId: string) => { if (!holds.length) showRows(dataSourceId); },
      moved: () => { gone?.moved(); for (const release of holds) release(); passing?.done(); },
      // Refused, they are let go once the blocks are back as they were (settled).
      refused: () => { gone?.refused(); for (const release of holds) release(true); listPages(true); },
      settled: () => passing?.done(),
    };
    goingIn = shown;
    return shown;
  };
  // Coming back, at the press of ⌘Z or "실행 취소": the blocks stand where
  // they did, as drawn, the pages made around them on the way not drawn, the
  // rows leave the database, and a page's block is back in the sidebar
  // (a press answers on the next frame — they came
  // back once the server had moved each back, 0.7 s on a NAS). Let go once
  // the server has them back, lines made pages those lines again, before the page is read again.
  const showComingBack = () => {
    goingIn?.moved();
    goingIn = null;
    const passing = hidePassing(rowIds.flatMap(({ rowId, wrapped }) => wrapped ? [rowId] : []));
    const rows = rowsDrawn(store, rowIds.map(({ rowId }) => rowId));
    const release = showBlocksBack(store, adapter, drawnBlocks, places, new Set(rowIds.flatMap(({ rowId, wrapped }) => wrapped ? [rowId] : [])),
      { shown: withoutRowsWhereDrawn(rows), undo: withRowsAsDrawn(rows) });
    listPages(true);
    const texts = showTextsBack();
    let back = true;
    return {
      moved: () => { if (!back) return; back = false; release(); passing?.done(); },
      done: texts.done,
      refused: () => { if (back) listPages(false); back = false; release(true); passing?.done(); texts.letGo(); },
      settled: () => passing?.done(),
      // The move in not done after all, they stand as the page has them.
      letGo: () => { back = false; release(); passing?.done(); texts.letGo(); },
    };
  };
  // A ⌘Z pressed before the blocks are in shows them back at its key, its caret asked for then, and the step takes
  // that over once they are in (startNativeEditorCommand's `ahead`), as a move to another page does.
  // Leaving the tab asks first from that key till the server has them back (leavingHeld.ts).
  type ComingBack = { asked: MovedOffCaret; shown: ReturnType<typeof showComingBack>; leaving: () => void };
  const backAhead: CommandAhead<ComingBack> = {
    show: (forward) => forward ? null : { asked: askMovedOffCaret(false, !chosen), shown: showComingBack(), leaving: holdLeaving() },
    drop: ({ shown, leaving }) => { leaving(); shown.letGo(); },
  };
  // Refused, lines made pages are drawn back as the lines they were, as nothing went: no change of this page's own.
  const linesBackHere = () => { if (turned.length) carryGraphChanges(sourcePageId, () => turnLinesBackHere(adapter, drawnBlocks)); };
  const step = async (forward: boolean, early?: ComingBack) => {
    // The caret it leaves, asked for at its key, by the rule a move to another page keeps (askMovedOffCaret).
    const asked = early?.asked ?? askMovedOffCaret(forward, !chosen);
    const wrappers = forward ? freshWrappers() : new Map<string, string>();
    const shown = forward ? showGoingIn(wrappers) : early?.shown ?? showComingBack();
    const leaving = forward ? () => undefined : early?.leaving ?? holdLeaving();
    try {
      if (forward) await goIn(wrappers, linesMadePages());
      else {
        await goBack(leaving);
        await keptText?.([...editorDescendantIds(graph, wrapped)]);
        shown.moved();
      }
      await sync?.reread();
      // Done again, the caret lands with the blocks, not behind the page list read again (pageMove's step).
      if (forward) landMovedOffCaret(asked, caretAtTitle);
      if (forward) await context.onPagesChanged?.();
      else void context.onPagesChanged?.();
      shown.moved();
      if (!forward) landMovedOffCaret(asked, caretAtTitle, chosen ? { pageId: sourcePageId, blockIds } : undefined);
      if ("done" in shown) shown.done();
      return true;
    } catch (error) {
      asked.land?.(null);
      shown.refused();
      if (forward) linesBackHere();
      context.onStatus?.(blockMoveRefusal(error), "error");
      await sync?.reread();
      shown.settled();
      return false;
    } finally {
      leaving();
    }
  };
  // One ⌘Z from the moment it starts: one pressed before the blocks are in
  // shows them back at its key and takes them back once they are
  // (startNativeEditorCommand, backAhead). All of it shows at the press
  // (showGoingIn), the lines made pages too (linesMadePages). The move, its ⌘Z and its ⌘⇧Z leave the caret
  // by the rule a move to another page keeps (blockMoveCaret.ts): gone in or
  // done again, at the start of the page's title when a line held it, none
  // for chosen blocks; taken back, none, chosen blocks chosen again. A line's
  // ⌘Z took the caret to the title before (2026-11-24).
  const asked = askMovedOffCaret(true, !chosen);
  const wrappers = freshWrappers();
  const shown = showGoingIn(wrappers);
  const started = startNativeEditorCommand(scope, key, backAhead);
  const lines = linesMadePages();
  const moving = (async () => {
    // One a page's body holds is no page of the reader's: it is chosen by its database's ID.
    source ??= await fullPageDatabaseSource(session, database, undefined, !context.pages.some(({ id }) => id === database.id));
    if (!source) throw new Error("The database was not found.");
    shown.showRows(source.id);
    await goIn(wrappers, lines);
  })();
  // What asks the server about the pages the move makes waits till it has made them (pagesMadeByMoves.ts).
  holdPagesUntilMoved([...turned, ...wrappers.values()], moving);
  let dismiss: (() => void) | void = undefined;
  void moving.then(async () => {
    started.land(step);
    // Read again with the blocks gone and the rows in, nothing is held any more.
    await settle().catch(() => undefined);
    shown.moved();
  }, async (error: unknown) => {
    started.fail();
    shown.refused();
    dismiss?.();
    context.onStatus?.(blockMoveRefusal(error), "error");
    // Nothing went: the lines made pages are those lines here again, and the page shows what the server holds.
    linesBackHere();
    await settle().catch(() => undefined);
    shown.settled();
  });
  const page = blockIds.length === 1 && isPageBlock(blockOf(blockIds[0]))
    ? context.pages.find((candidate) => candidate.id === blockIds[0]) : undefined;
  return () => {
    landMovedOffCaret(asked, caretAtTitle);
    if (!page || !options.notice) return;
    const place = pageNamesNow.title(database);
    const message = page.title.trim()
      ? i18next.t("moveToDialog:toast.movedTo", { title: plainTitleOf(page), place })
      : i18next.t("moveToDialog:toast.movedCountTo", { count: 1, place });
    // Pressed before the server moved it, "실행 취소" waits for it.
    dismiss = options.notice(message, page.id, () => void moving.then(() => step(false), () => false).then((done) => {
      if (done) dropNativeEditorCommand(scope, key);
    }));
  };
}
