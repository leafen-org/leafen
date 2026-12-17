import { useRef } from "react";
import { i18next } from "@/i18n";
import { pageDropPlan, treePageDragId } from "@/components/sidebar/pageTreeModel";
import { movesPage } from "@/components/sidebar/sidebarDragAccess";
import type { ContentGraph, GraphBlock } from "@/contentGraph";
import { sendContentGraphChange } from "@/lib/contentGraphSend";
import { moveRefusalWords } from "@/lib/moveRefusalWords";
import { useOptionalPageActionAccessReader } from "@/lib/pageActionAccessContext";
import { pageDuplicationDestinationLocked } from "@/lib/pageDuplicationService";
import { useOpenPageGraphStore } from "@/lib/pageGraphStore";
import { useOptionalProductToast } from "@/lib/productToast";
import { holdRowsShown } from "@/lib/rowsShownAtPress";
import { isServerUnreachable } from "@/lib/settingsErrors";
import type { Page } from "@/types";
import { placeDroppedBlocks, type BlockDrop } from "./blockDropModel";
import { blockItemText } from "./blockItemLabels";
import { showBlocksGone } from "./blockMoveHistory";
import { tidyColumns } from "./columnLayoutModel";
import { editorBlockDragPayload } from "./editorDragModel";
import { editorBlockById, editorBlockChildren } from "./editorGraphModel";
import type { EditorSelection, NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { startNativeEditorCommand } from "./nativeEditorCommandSteps";
import { isPageBlock } from "./pageBlock";
import { asPartOfStep, choosePageBlocks } from "./pageUndo";

type DragData = Record<string | symbol, unknown>;

/** The blocks a drag over a page's body carries: dragged blocks, or the page a sidebar row carries, whose block has its ID. */
export function draggedBlockIds(data: DragData): string[] {
  const pageId = treePageDragId(data);
  return pageId ? [pageId] : editorBlockDragPayload(data)?.blockIds ?? [];
}

const childHere = (graph: ContentGraph, pageId: string) => graph.blocks.some((block) => block.id === pageId && isPageBlock(block));

/** The page's block put where it was dropped, on a graph that may hold it at its end already, or not yet. */
function placedPage(graph: ContentGraph, pageId: string, drop: BlockDrop) {
  const held = graph.blocks.find((block) => block.id === pageId);
  const last = editorBlockChildren(graph, null).at(-1);
  const block: GraphBlock = { id: pageId, parentId: null, afterId: last?.id ?? null, position: `${last?.position ?? ""}~`,
    type: "child_page", content: { childPageId: pageId } };
  const whole = held ? graph : { ...graph, blocks: [...graph.blocks, block] };
  return { whole, change: placeDroppedBlocks(whole, [pageId], drop) };
}

/**
 * A page dragged from the sidebar onto a page's body goes where it was
 * dropped, as a sub-page's block there, chosen, and ⌘Z puts it back where it
 * was (a page from the sidebar's recent list moved between two lines, one
 * already a sub-page here moved its block there, ⌥ put a copy "(1)" there;
 * ⌘Z and ⌘⇧Z take it back and there again). A page that can't go there —
 * this page or one above it, a locked one, one without the access to move —
 * shows no line and stays. A move goes
 * by the page's own move (the same as onto its sidebar row), which says why
 * when the server refuses; a copy by the page's duplicate.
 */
export function useSidebarPageDrop(adapter: NativeEditorGraphAdapter, setSelection: (selection: EditorSelection) => void) {
  const access = useOptionalPageActionAccessReader();
  const store = useOpenPageGraphStore();
  const toast = useOptionalProductToast();
  const latest = useRef({ adapter, setSelection });
  latest.current = { adapter, setSelection };

  function notify(message: string, tone: "default" | "error" = "error") {
    if (toast) toast.notify(message, tone);
    else latest.current.adapter.moveContext?.onStatus?.(message, tone);
  }

  // Where it may go, as onto this page's sidebar row (pageDropPlan "inside"); a row's page is in no list.
  function planned(pageId: string, copy: boolean) {
    const { adapter: now } = latest.current, pages = now.moveContext?.pages, dragged = pages?.find((page) => page.id === pageId);
    if (!pages || !dragged || !access) return null;
    for (const id of [dragged.id, dragged.parentId]) if (id) void access.read(id).catch(() => undefined);
    const listed = pages.some((page) => page.id === now.pageId);
    return pageDropPlan({
      copy, draggedPageId: pageId, intent: "inside", targetPageId: now.pageId, canCreateRoot: true,
      pages: listed ? pages : [...pages, { ...dragged, id: now.pageId, parentId: "", isLocked: false }],
      canEditPage: (id) => id === now.pageId || access.canEdit(id), canMovePage: (id) => movesPage(access, id),
    });
  }

  function takes(data: DragData, copy: boolean) {
    const pageId = treePageDragId(data);
    if (!pageId) return editorBlockDragPayload(data) !== null;
    const { adapter: now } = latest.current;
    if (now.readOnly || now.fixedBody || !now.moveContext?.pageMenu || !now.graphSync || !now.session || pageId === now.pageId) return false;
    return childHere(now.graph, pageId) || planned(pageId, copy) !== null;
  }

  // The page's block shown where it was dropped from the press, over every graph read meanwhile (the columns
  // made beside a block with it); refused, it goes and what it moved stands as before.
  function showDropped(pageId: string, drop: BlockDrop) {
    const before = latest.current.adapter.graph, { whole, change } = placedPage(before, pageId, drop);
    const after = change?.graph ?? whole, was = new Map(before.blocks.map((block) => [block.id, block]));
    const shown = new Map(after.blocks.filter((block) => was.get(block.id) !== block).map((block) => [block.id, block]));
    const release = holdRowsShown(store, (graph) => {
      if (graph.blocks.filter((block) => shown.get(block.id) === block).length === shown.size) return graph;
      return { ...graph, blocks: [...graph.blocks.filter((block) => !shown.has(block.id)), ...shown.values()] };
    }, (graph) => ({ ...graph, blocks: graph.blocks.flatMap((block) => !shown.has(block.id) ? [block] : was.get(block.id) ?? []) }), true);
    const columns = after.blocks.filter((block) => block.type === "column" && !was.has(block.id)).map((block) => block.id);
    return { release, operations: change?.operations ?? [], columns };
  }

  /** The page moved here, one step of this page's ⌘Z: back where it was, and here again. */
  async function move(page: Page, drop: BlockDrop, position: number) {
    const { adapter: started } = latest.current;
    const menu = started.moveContext!.pageMenu!, sync = started.graphSync!, session = started.session!, target = started.pageId;
    const back = { parentId: page.parentId, teamspaceId: page.teamspaceId ?? "", position: page.position };
    const controller = new AbortController();
    let moving = page, columns: string[] = [];

    // The page's own move, kept on this device and said why if refused (changePageMetadata).
    async function moveTo(change: { parentId: string; teamspaceId?: string; position: number }) {
      const moved = await asPartOfStep(() => menu.onPageMetadataChange(moving, change, controller.signal));
      if (typeof moved === "object") moving = moved;
      return moved !== false;
    }

    async function there(again: boolean) {
      const shown = showDropped(page.id, drop);
      latest.current.setSelection(new Set([page.id]));
      columns = shown.columns;
      let moved = false;
      try {
        await (sync.holding ?? ((task) => task()))(async () => {
          moved = await moveTo({ parentId: target, position });
          if (moved && shown.operations.length) await sendContentGraphChange(session, target, shown.operations);
        });
      } catch (error) {
        // The page came here; only its place in the body didn't.
        if (!isServerUnreachable(error)) notify(moveRefusalWords(error, i18next.t("pageTreeItem:couldntMovePage")));
      }
      if (!moved) shown.release(true);
      await sync.reread();
      shown.release();
      // Done again by ⌘⇧Z, it is chosen once the page shows it.
      if (moved && again) choosePageBlocks(target, [page.id]);
      return moved;
    }

    async function takeBack() {
      const gone = showBlocksGone(store, latest.current.adapter, [page.id]);
      if (!await moveTo(back)) {
        gone?.refused();
        return false;
      }
      await sync.reread();
      await tidy(target, columns);
      gone?.moved();
      return true;
    }

    const step = async (forward: boolean, again = true) => {
      const went = await (forward ? there(again) : takeBack());
      await latest.current.adapter.moveContext?.onPagesChanged?.();
      return went;
    };
    const command = startNativeEditorCommand(`${started.workspaceId}/${target}/${session.user.id}`, `sidebar-page-drop:${page.id}:${Date.now()}`);
    if (await step(true, false).catch(() => false)) command.land(step);
    else command.fail();
  }

  // The blocks of a column the page made, gone with it, and the block beside it back in its line.
  async function tidy(target: string, columns: readonly string[]) {
    const { adapter: now } = latest.current, tidied = tidyColumns(now.graph, columns);
    if (!tidied.operations.length) return;
    await sendContentGraphChange(now.session!, target, tidied.operations);
    await now.graphSync!.reread();
  }

  /** With ⌥, a copy of the page made here, then put where it was dropped; ⌘Z sends the copy to the trash. */
  async function copy(page: Page, drop: BlockDrop) {
    const { adapter: started } = latest.current;
    const menu = started.moveContext!.pageMenu!, sync = started.graphSync!, session = started.session!, target = started.pageId;
    const controller = new AbortController();
    const command = startNativeEditorCommand(`${started.workspaceId}/${target}/${session.user.id}`, `sidebar-page-copy:${page.id}:${Date.now()}`);
    notify(blockItemText("database.duplicating"), "default");
    let copied: Page | null = null, columns: string[] = [];
    // The copy, at the body's end as the server makes or restores it, moved to the drop.
    async function put(pageId: string) {
      const before = latest.current.adapter.graph, { change } = placedPage(before, pageId, drop);
      if (!change) return;
      columns = change.graph.blocks.filter((block) => block.type === "column" && !editorBlockById(before, block.id)).map((block) => block.id);
      await sendContentGraphChange(session, target, change.operations);
    }
    try {
      await (sync.holding ?? ((task) => task()))(async () => {
        copied = await asPartOfStep(() => menu.onDuplicatePage(page, controller.signal, { parentId: target }));
        await put(copied.id);
      });
    } catch (error) {
      notify(pageDuplicationDestinationLocked(error) ? i18next.t("pageTreeItem:cantCopyIntoLockedPage")
        : moveRefusalWords(error, i18next.t("pageTreeItem:couldntCopyPage")));
    }
    await sync.reread();
    let made = copied as Page | null;
    if (!made) return command.fail();
    latest.current.setSelection(new Set([made.id]));
    command.land(async (forward) => {
      const moved = await asPartOfStep(() => menu.onPageMetadataChange(made!, { inTrash: !forward }, controller.signal));
      if (moved === false) return false;
      if (typeof moved === "object") made = moved;
      await sync.reread();
      if (forward) {
        await put(made!.id);
        await sync.reread();
        choosePageBlocks(target, [made!.id]);
      } else await tidy(target, columns);
      await latest.current.adapter.moveContext?.onPagesChanged?.();
      return true;
    });
    await started.moveContext?.onPagesChanged?.();
  }

  /**
   * A sidebar page dropped at `target`: one whose block is already here moves
   * (or, with ⌥, copies) as its block does (`place`). False for other drags.
   */
  function drop(data: DragData, target: BlockDrop, copies: boolean, place: (blockIds: string[], drop: BlockDrop) => void) {
    const pageId = treePageDragId(data);
    if (!pageId) return false;
    const { adapter: now } = latest.current;
    if (!takes(data, copies)) return true;
    if (childHere(now.graph, pageId)) {
      place([pageId], target);
      return true;
    }
    const plan = planned(pageId, copies), page = now.moveContext?.pages.find((one) => one.id === pageId);
    if (plan && page) void (copies ? copy(page, target) : move(page, target, plan.position));
    return true;
  }

  return { takes, drop };
}
