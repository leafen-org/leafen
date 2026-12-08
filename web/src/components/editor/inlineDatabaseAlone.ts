import { useEffect, useRef, useSyncExternalStore } from "react";
import type { GraphBlock } from "@/contentGraph";
import type { Page, Session } from "@/types";
import type { DatabaseHistoryTarget } from "@/components/DatabaseHistoryDialog";
import { useOptionalProductToast } from "@/lib/productToast";
import { inlineDatabaseFullPage, inlineDatabaseShownName } from "@/lib/inlineDatabaseFullPage";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { announceBlocksDeleted, confirmBlockRemoval } from "./databaseBlockRemoval";
import { moveBlocksToPageUndoable } from "./blockMoveHistory";

/**
 * An inline database opened alone as a page, as its page's "⋯" menu changes
 * it: the database itself, not the page holding it, as Notion's (seen
 * 2026-11-11: its lock is "데이터베이스 잠금", "복제" copies it beside itself
 * and opens the copy, "옮기기" and "휴지통으로 이동" take it, and its foot
 * counts no words). Its block's editor, which holds it, does what is asked.
 */
export type InlineDatabaseAlone = {
  blockId: string;
  /** The page holding it, and its workspace. */
  pageId: string;
  workspaceId: string;
  /** A view block — a linked database, a dashboard — whose lock is "보기 잠금". */
  views: boolean;
  locked: boolean;
  archived: boolean;
  /** The source its shown view reads, which "CSV와 병합" merges into. */
  dataSourceId: string;
  /** That source's name, which its CSV window's "위치 가져오기" shows from its first frame. */
  sourceName: string;
  /** Its own sources in its order, among which "CSV와 병합" lets the reader choose another. */
  sourceIds: readonly string[];
  /** The source it is named by's name, which its version history goes by. */
  title: string;
  /**
   * The name it goes by (inlineDatabaseShownName) — one of several sources by
   * its own, its sources' names while it has none — which its bar's "⋯" and
   * its CSV window's "위치 가져오기" name it by before the source chosen, as
   * Notion's "여기로 가져오기" names a database of two sources by its own name
   * (seen 2026-12-07 in Chrome, two tabs at different times).
   */
  name: string;
  /**
   * Whether the page holding it takes this reader's edits: copying it beside
   * itself, moving it, archiving it and putting it in the trash change that
   * page. One shared with them on its own to edit, the page around it closed or
   * read only to them, is changed in itself alone, as Notion's (seen 2026-12-06:
   * its "옮기기" and "휴지통으로 이동" dimmed, no "복제" nor "보관").
   */
  holder: boolean;
  /** Shared with them to edit its content alone: its rows take edits, its lock, views and structure don't. */
  contentOnly: boolean;
  setLocked(locked: boolean): void;
  setArchived(archived: boolean): void;
  /** Its copy beside it, with or without its rows; the copy's block, or null when none was made. */
  duplicate(withoutContent: boolean): Promise<string | null>;
  /** Asks, as Notion's does, then takes it off its page; whether it went. */
  trash(): Promise<boolean>;
  /**
   * What the move window needs, and the move to the page chosen (no
   * database is one), answering how to take it back.
   */
  move?: {
    pages: Page[];
    session: Session;
    onPageChange: (page: Page) => void;
    onStatus?: (message: string, tone?: "default" | "success" | "error") => void;
    /** Its undo calls `back` once the server has it back, and answers whether it went. */
    to(destination: Page, signal: AbortSignal): Promise<{ undo?: (back?: () => void) => Promise<boolean> }>;
  };
};

const shown = new Map<string, { current: InlineDatabaseAlone }>();
const listeners = new Set<() => void>();
let revision = 0;

function changed() {
  revision += 1;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/** The inline database drawn alone gives its page's menu what it does to itself; nothing when it is drawn on its page. */
export function useShareInlineDatabaseAlone(adapter: NativeEditorGraphAdapter, block: GraphBlock, state: {
  alone: boolean; views: boolean; dataSourceId: string; sourceName: string; sourceIds: readonly string[]; title: string;
  /** Shared with this reader on its own to edit (databaseEditableAlone), and to edit its content alone. */
  sharedToEdit: boolean; contentOnly: boolean;
}) {
  const toast = useOptionalProductToast();
  const viewAdapter = adapter.database.databaseViewAdapter;
  const context = adapter.moveContext;
  // Its own menu for whoever may change it: the page's editors, or one it is shared with alone to edit, a page read
  // for its databases alone too — one decision, its block's (InlineDatabaseBlock), not the page's.
  const actions: InlineDatabaseAlone | null = state.alone && viewAdapter && (!adapter.readOnly || state.sharedToEdit) ? {
    blockId: block.id, pageId: adapter.pageId, workspaceId: adapter.workspaceId, views: state.views,
    locked: block.content.locked === true, archived: block.content.archived === true,
    dataSourceId: state.dataSourceId, sourceName: state.sourceName, sourceIds: state.sourceIds, title: state.title, name: shownName(adapter, block),
    holder: !adapter.readOnly, contentOnly: adapter.readOnly && state.contentOnly,
    setLocked: (locked) => viewAdapter.setLocked(block, locked),
    setArchived: (archived) => viewAdapter.setArchived(block, archived),
    duplicate: async (withoutContent) => (await adapter.copyOnServer([block.id], { withoutContent }))[0] ?? null,
    trash: async () => {
      if (!await confirmBlockRemoval(adapter.graph, [block.id], { session: adapter.session, databases: [] })) return false;
      adapter.remove([block.id]);
      announceBlocksDeleted(toast, 1);
      return true;
    },
    move: context ? {
      pages: context.pages, session: context.session, onPageChange: context.onPageChange, onStatus: context.onStatus,
      to: async (destination, signal) => ({ undo: await moveBlocksToPageUndoable(adapter, [block.id], destination.id, signal) }),
    } : undefined,
  } : null;
  const latest = useRef(actions);
  latest.current = actions;
  const present = actions !== null;
  const { locked, archived } = actions ?? { locked: false, archived: false };
  useEffect(() => {
    if (!present) return;
    const entry = { get current() { return latest.current as InlineDatabaseAlone; } };
    shown.set(block.id, entry);
    changed();
    return () => {
      if (shown.get(block.id) === entry) shown.delete(block.id);
      changed();
    };
  }, [block.id, present]);
  const { holder, contentOnly } = actions ?? { holder: true, contentOnly: false };
  const name = actions?.name;
  useEffect(() => { if (present) changed(); }, [present, locked, archived, state.views, state.title, name, holder, contentOnly]);
  // Its own history, whoever reads it alone: one it alone is shared with to edit, the page closed or read only to
  // them, opens it from the page's menu too, as Notion's offers them "버전 기록" (database_share_paths.go).
  const { pageId, workspaceId } = adapter, { alone, dataSourceId, title } = state;
  useEffect(() => {
    if (!alone) return undefined;
    const target = { pageId, workspaceId, blockId: block.id, sourceId: dataSourceId, title };
    histories.set(block.id, target);
    changed();
    return () => {
      if (histories.get(block.id) === target) histories.delete(block.id);
      changed();
    };
  }, [alone, block.id, dataSourceId, pageId, title, workspaceId]);
}

/** The name this database, drawn alone, goes by on its page's graph. */
function shownName(adapter: NativeEditorGraphAdapter, block: GraphBlock) {
  const opened = inlineDatabaseFullPage(adapter.graph, block.id);
  return opened ? inlineDatabaseShownName(opened).title : "";
}

const histories = new Map<string, DatabaseHistoryTarget>();

/** The history of this inline database while it is drawn alone, whatever its reader may change. */
export function useInlineDatabaseHistory(blockId: string | undefined): DatabaseHistoryTarget | null {
  useSyncExternalStore(subscribe, () => revision, () => revision);
  return blockId ? histories.get(blockId) ?? null : null;
}

/**
 * The database drawn alone on this page now — a full-page database's own, or
 * an inline one opened alone — which a CSV merged from the page's menu joins:
 * the source its shown view reads and that source's name, and its own sources;
 * none while no database is drawn alone there or its reader can't change it.
 * Its name too.
 */
export function databaseDrawnAloneOn(pageId: string): Pick<InlineDatabaseAlone, "dataSourceId" | "sourceName" | "sourceIds" | "name"> | null {
  for (const { current } of shown.values()) if (current.pageId === pageId) return current;
  return null;
}

/** What this inline database, drawn alone, does to itself; null while it isn't drawn alone or can't be changed. */
export function useInlineDatabaseAlone(blockId: string | undefined): InlineDatabaseAlone | null {
  useSyncExternalStore(subscribe, () => revision, () => revision);
  return blockId ? shown.get(blockId)?.current ?? null : null;
}
