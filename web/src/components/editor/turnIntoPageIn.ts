import type { GraphBlock, GraphOperation } from "@/contentGraph";
import { i18next } from "@/i18n";
import { pageCreationHere } from "@/lib/pageCreationService";
import { holdPagesUntilMoved } from "@/lib/pagesMadeByMoves";
import type { PageGraphStore } from "@/lib/pageGraphStore";
import { holdRowsShown } from "@/lib/rowsShownAtPress";
import type { Page } from "@/types";
import { afterNextPaint } from "@/lib/afterPress";
import { blockMoveRefusal, blocksDrawn, leavesAtOnce, pageMove, shownBack, shownBackNow } from "./blockMoveHistory";
import { selectedRootsInOrder } from "./blockSelectionKeyboard";
import { blocksTurnInto } from "./blockTurnRule";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { caretOnceAnswered } from "./focus";
import { insertEditorBlocksAfter } from "./editorGraphModel";
import { carryGraphChanges } from "./graphChangesCarried";
import { startNativeEditorCommand } from "./nativeEditorUndoOwner";
import { pageTitleContent } from "./pageBlock";
import { turnLinesBackHere } from "./turnedLinesBack";
import { turnedWords } from "./turnedBlockText";

/**
 * "페이지 위치:": each block becomes a page inside the page picked, and a
 * link to it stays where it was. Drawn
 * so here at the press, the blocks' move to that page makes them there and
 * here as one job on the server (block_move_departure.go, block_move_roots.go):
 * the blocks go, become pages there, and their links take their places here,
 * or none of it happens — left, reloaded or closed at any moment, the page
 * holds the lines or the links, never both (2026-11-30, NAS-class server: the tab closed 0.2 s
 * after the page was chosen left both, four of four, when the line was made
 * a page here first, as a change of its own, and moved after). What is drawn
 * here is no change the page sends (graphChangesCarried.ts). All of it is
 * one ⌘Z, the move's step from the press, which takes it
 * back on the server the same way. Refused, the lines are back as they
 * were, no page nor link left here, and why is said (blockMoveRefusal) —
 * here, where they left the page at the press; else by the caller, which
 * this waits for. `omit`, the "/" command typed in the line, stays in it and
 * out of the page's title: ⌘Z brings the line back with it.
 * The page is read again once the pages have moved.
 */
export async function turnBlocksIntoPageIn(
  adapter: NativeEditorGraphAdapter, blockIds: readonly string[], chosen: boolean, destinationPageId: string,
  store?: PageGraphStore | null, omit?: string,
) {
  const roots = selectedRootsInOrder(adapter.graph, new Set(blockIds));
  const ids = roots.map(({ id }) => id);
  const context = adapter.moveContext;
  if (!context || !blocksTurnInto(adapter, ids, "child_page")) return undefined;
  // The page they are on, which the list offers in its tree alone (pageInPickerModel.ts): the lines become pages where
  // they stand, no link left, as "전환 › 페이지" makes them — one change of this page's own and one ⌘Z. The letter
  // typed next goes to the start of the title after "/페이지 위치" in a line, nowhere after the block menu's for a
  // chosen line.
  if (destinationPageId === adapter.pageId) {
    const land = caretOnceAnswered();
    adapter.changeType(ids, "child_page", { omit });
    return () => land(chosen ? null : { key: `title:${adapter.pageId}`, position: "start" });
  }
  // The title's caret it leaves, asked for now (caretOnceAnswered).
  const land = caretOnceAnswered();
  const failed = (error: unknown) => context.onStatus?.(blockMoveRefusal(error, i18next.t("blockHandle:turnPageIn.failed")), "error");
  const turn = () => {
    // What each line's move makes as it lands, at the press and at its ⌘⇧Z: the line that page there, its link here
    // where it stood, as the page would send the change (below), which names the pages' titles (turnedPageTitles).
    // Each line's own, its page and its link, found by the line, not looked for among them all for each line.
    let carried: GraphOperation[] = [];
    let carriedOf: { made: Map<string, GraphOperation>; link: Map<string, GraphOperation> } | null = null;
    const landing = (blockId: string) => {
      if (!carriedOf || !carriedOf.made.size) {
        carriedOf = { made: new Map(), link: new Map() };
        for (const operation of carried) {
          if (operation.kind !== "upsertBlock") continue;
          const upsert: GraphOperation = { kind: "upsertBlock", block: { ...operation.block, afterId: null } };
          carriedOf.made.set(operation.block.id, upsert);
          if (turned.links.has(operation.block.id)) carriedOf.link.set(String(operation.block.content.childPageId), upsert);
        }
      }
      const made = carriedOf.made.get(blockId), link = carriedOf.link.get(blockId);
      return { arrivalChange: made ? [made] : [], departureChange: link ? [link] : [] };
    };
    // Their ⌘Z shows the lines back as they are now, with their text, their
    // links gone, at the press (a press answers on
    // the next frame — the pages came back from the server, then went back to
    // lines, 0.7 s after the key on a NAS-class server, the page drawn three
    // ways meanwhile); they leave this page at the press too (showBlocksGone).
    const turned = { ...shownBack(adapter, ids), links: new Set<string>() as ReadonlySet<string>, asMoved: [] as GraphBlock[],
      made: pagesMade(adapter, roots, destinationPageId, omit), again: () => showLinksAgain(store, turned.asMoved, turned.links), landing,
      heldTillRead: undefined as (() => void) | undefined };
    const move = pageMove(adapter, ids, chosen, destinationPageId, undefined, store, { turned });
    // The lines made pages and their links here, drawn at the press, carried by their moves (graphChangesCarried.ts).
    // The links go in one change of the page: one by one, each drew the page again — 3.7 s of the press of 1,001 long
    // lines at CPU ×4 (2026-12-01).
    carried = carryGraphChanges(adapter.pageId, () => {
      let links: GraphBlock[] = [];
      if (!adapter.changeLayout((graph) => {
        const made = insertEditorBlocksAfter(graph, roots.map((root) => ({ afterId: root.id, type: "link_to_page" as const, content: {
          childPageId: root.id, childPageTitle: pageTitleContent(turnedWords(root, (block) => adapter.text(block)), omit).childPageTitle, childPageKind: "page",
        } })));
        links = made.blocks;
        return { graph: made.graph, operations: made.operations };
      })) links = [];
      turned.links = new Set(links.map(({ id }) => id));
      adapter.changeType(ids, "child_page", { omit });
      turned.asMoved = blocksDrawn(adapter.graph, [...ids, ...turned.links]);
    });
    // The links show from the press till the page is read after the move, as for its ⌘⇧Z: a read of the page while
    // the move waited its turn on the server, or ran, drew the page without the lines and without their links
    // (2026-12-10, NAS-class server: 1,001 lines, the page empty from 26 s to 57 s after the press, till read again).
    if (leavesAtOnce(store, ids)) turned.heldTillRead = turned.again();
    // A ⌘Z before the pages are there shows the lines back at its key and waits for them (startNativeEditorCommand).
    const command = startNativeEditorCommand(move.scope, `page-in:${ids[0]}:${Date.now()}`, move.ahead);
    const going = move.go().then(() => command.land((forward, shown) => move.step(forward, undefined, shown)), (error: unknown) => {
      turned.heldTillRead?.();
      land(null);
      // Nothing went: the lines are as they were here, and the page shows what the server holds.
      carryGraphChanges(adapter.pageId, () => turnLinesBackHere(adapter, turned.drawn, [...turned.links]));
      command.fail();
      void adapter.graphSync?.reread();
      throw error;
    });
    holdPagesUntilMoved(ids, going);
    return { move, going };
  };
  // Gone from the page at the press, the caret is at the title as what asked closes, as a move's to another page
  // (moveBlocksToPage): held till the move landed, a ⌘Z pressed meanwhile waited with what was typed, its line back
  // 0.6–0.8 s after the key (NAS, CPU ×2), where it belongs back at the key.
  // The press answers in its first frame, the window gone, and the lines become pages and go once it is drawn: made
  // in the press, the page drawn again with them, 1,001 long lines held that frame 11.6 s at CPU ×4 (2026-12-01,
  // NAS-class server). What is typed meanwhile waits for the caret (caretOnceAnswered), a ⌘Z among it till their
  // step is there.
  if (leavesAtOnce(store, ids)) return () => void afterNextPaint(() => {
    try {
      const { move, going } = turn();
      void going.catch(failed);
      move.caretAtTitle(land);
    } catch (error) {
      land(null);
      failed(error);
    }
  });
  const { move, going } = turn();
  await going;
  void adapter.graphSync?.reread();
  return () => move.caretAtTitle(land);
}

/** The pages the lines become in the page picked, listed there from the press till the server lists them. */
function pagesMade(adapter: NativeEditorGraphAdapter, roots: readonly GraphBlock[], destinationPageId: string, omit?: string): Page[] {
  const context = adapter.moveContext, session = adapter.session;
  if (!context || !session) return [];
  const to = context.pages.find(({ id }) => id === destinationPageId);
  return roots.map((root) => ({
    ...pageCreationHere(session, { siblings: context.pages, parentId: destinationPageId, workspaceId: adapter.workspaceId,
      title: pageTitleContent(turnedWords(root, (block) => adapter.text(block)), omit).childPageTitle }).page,
    id: root.id, teamspaceId: to?.teamspaceId ?? "",
  }));
}

/**
 * Done again by ⌘⇧Z, their links show where the lines stood from the key —
 * the lines leave the page at its key too (showBlocksGone) — till the page is
 * read with them; answers how to let go. The adapter the press made them with
 * draws what it held then, the lines made pages already (its ⌘Z's page read
 * since is a later adapter's): they were made pages again on that, and the
 * move then made the line nothing there (2026-11-30, NAS condition).
 */
function showLinksAgain(store: PageGraphStore | null | undefined, asMoved: readonly GraphBlock[], links: ReadonlySet<string>) {
  // Each in its line's place as the page has it now, the line not drawn: its place numbered as the page read last numbers it.
  const lines = new Map((store?.get().blocks ?? []).map((block) => [block.id, block]));
  const shown = asMoved.flatMap((block) => {
    const line = lines.get(String(block.content.childPageId));
    return links.has(block.id) ? [line ? { ...block, parentId: line.parentId, position: line.position } : block] : [];
  });
  // Their lines shown back by a ⌘Z meanwhile (showBlocksBack), the links are left gone.
  const lineIds = shown.map((link) => String(link.content.childPageId));
  return holdRowsShown(store ?? null, (now) => shownBackNow(lineIds) || now.blocks.some((block) => links.has(block.id)) ? now
    : { ...now, blocks: [...now.blocks, ...shown] }, (now) => now, true);
}

