// The page menu's "실행 취소" (⌘Z) asks the page's own editor to
// undo its last change, as ⌘Z there does. One editor answers, however many
// show the page.

import type { ContentGraph, GraphOperation } from "@/contentGraph";
import { pageOwningHistory } from "./editorScope";

const pageUndoEvent = "leafen:page-undo";

type PageUndoDetail = { pageId: string; forward: boolean; handled: boolean; begun?: Promise<void> };

function askPageUndo(pageId: string, forward: boolean) {
  const detail: PageUndoDetail = { pageId, forward, handled: false };
  document.dispatchEvent(new CustomEvent<PageUndoDetail>(pageUndoEvent, { detail }));
  return detail;
}

/** Whether an editor took the step; forward redoes. */
export function requestPageUndo(pageId: string, forward = false) {
  return askPageUndo(pageId, forward).handled;
}

/**
 * Asks for the step as requestPageUndo does, and says when it began, for
 * what reads the page as the step left it: at once, or — pressed while a
 * step before it was on its way to the server, which it waits for — as its
 * turn comes. Null when no editor took it.
 */
export function requestPageUndoBegun(pageId: string, forward = false): Promise<void> | null {
  const detail = askPageUndo(pageId, forward);
  return detail.handled ? detail.begun ?? Promise.resolve() : null;
}

const pageGraphChangeEvent = "leafen:page-graph-change";
// `unwritten`: the first line a press on an empty body's room made, no step while nothing is written on it (unwrittenFirstLine.ts).
type PageGraphChange = { pageId: string; before: ContentGraph; after: ContentGraph; operations: readonly GraphOperation[]; titleLine?: string; unwritten?: string };
const titleMade = new Map<string, Set<string>>();

/** The lines on the page that its title's Enter made. */
export function linesTitleMade(pageId: string, graph: ContentGraph) {
  const made = titleMade.get(pageId);
  return made ? graph.blocks.filter(block => made.has(block.id)).map(block => block.id) : [];
}

/** A change made outside the page's editor (a title's Enter making the first line) joins its history. */
export function notePageGraphChange(change: PageGraphChange) {
  if (change.titleLine) titleMade.set(change.pageId, new Set(titleMade.get(change.pageId)).add(change.titleLine));
  document.dispatchEvent(new CustomEvent<PageGraphChange>(pageGraphChangeEvent, { detail: change }));
}

export function listenForPageGraphChange(pageId: string, listener: (change: PageGraphChange) => void) {
  const heard = (event: Event) => {
    const detail = (event as CustomEvent<PageGraphChange>).detail;
    if (detail?.pageId === pageId) listener(detail);
  };
  document.addEventListener(pageGraphChangeEvent, heard);
  return () => document.removeEventListener(pageGraphChangeEvent, heard);
}

const pageHistoryStepEvent = "leafen:page-history-step";
type PageHistoryStep = { pageId: string; key: string; step: (forward: boolean) => Promise<boolean> };

/**
 * Whose history a change to a page joins: the page's own while it is open
 * (its editor drawn, alone or in a peek); else, made from the sidebar or a
 * database's row, the history ⌘Z takes from now — the open page's, which
 * takes back whatever was changed while it is open (a page renamed in the
 * sidebar comes back with ⌘Z on another).
 */
function historyPageOf(changed: string) {
  const open = document.querySelector(`[data-editor-root][data-editor-page="${CSS.escape(changed)}"]:not([data-editor-nested])`);
  return open ? changed : pageOwningHistory() ?? changed;
}

/** What was typed in the page's title, or a change to its look, takes its place in a page's history (historyPageOf): there is one ⌘Z. */
export function notePageHistoryStep(pageId: string, key: string, step: (forward: boolean) => Promise<boolean>) {
  document.dispatchEvent(new CustomEvent<PageHistoryStep>(pageHistoryStepEvent, { detail: { pageId: historyPageOf(pageId), key, step } }));
}

let changeSteps = 0;
/** A saved change to the page's look or place: ⌘Z saves what it replaced, ⌘⇧Z the change again. */
export function notePageChangeStep<Change>(pageId: string, before: Change, after: Change, save: (change: Change) => Promise<unknown>) {
  notePageHistoryStep(pageId, `change:${pageId}:${++changeSteps}`, async (forward) => (await save(forward ? after : before)) !== false);
}

/**
 * A rename in a popover is one step however many keys saved it: from the
 * name it opened with to the last one saved, noted once the popover has
 * closed and that save has gone.
 */
export function renameStep<Name>(pageId: string, before: Name, same: (left: Name, right: Name) => boolean, save: (name: Name) => Promise<unknown>) {
  let last: Promise<Name | null> = Promise.resolve(null);
  return {
    saved(name: Name, saving: Promise<unknown>) {
      const written = saving.then((result) => (result === false ? null : name), () => null);
      last = Promise.all([last, written]).then(([earlier, now]) => now ?? earlier);
    },
    close() {
      void last.then((after) => { if (after !== null && !same(after, before)) notePageChangeStep(pageId, before, after, save); });
    },
  };
}

export function listenForPageHistoryStep(pageId: string, listener: (key: string, step: (forward: boolean) => Promise<boolean>) => void) {
  const heard = (event: Event) => {
    const detail = (event as CustomEvent<PageHistoryStep>).detail;
    if (detail?.pageId === pageId) listener(detail.key, detail.step);
  };
  document.addEventListener(pageHistoryStepEvent, heard);
  return () => document.removeEventListener(pageHistoryStepEvent, heard);
}

const pageChooseEvent = "leafen:page-choose-blocks";

/** Chooses blocks in the page's own editor, once a step that went through the server has drawn. */
export function choosePageBlocks(pageId: string, ids: readonly string[]) {
  requestAnimationFrame(() => document.dispatchEvent(new CustomEvent(pageChooseEvent, { detail: { pageId, ids } })));
}

export function listenForPageChoose(pageId: string, listener: (ids: readonly string[]) => void) {
  const heard = (event: Event) => {
    const detail = (event as CustomEvent<{ pageId: string; ids: readonly string[] }>).detail;
    if (detail?.pageId === pageId) listener(detail.ids);
  };
  document.addEventListener(pageChooseEvent, heard);
  return () => document.removeEventListener(pageChooseEvent, heard);
}

const pageUndoHeldEvent = "leafen:page-undo-held";
type PageUndoHeld = { pageId: string; held: boolean };

/**
 * Whether the page's history holds a step "실행 취소" would take back now. The
 * page menu's "더 보기 › 실행 취소" is there only then, for whoever may edit
 * the page — its owner, a member or a guest given edit (on a database's
 * "⋯": none on opening, there once a cell is typed in, gone once it has
 * taken the letter back; never for a guest given view).
 */
export function pageHoldsUndo(pageId: string) {
  const detail: PageUndoHeld = { pageId, held: false };
  document.dispatchEvent(new CustomEvent<PageUndoHeld>(pageUndoHeldEvent, { detail }));
  return detail.held;
}

/**
 * Runs undo for the page's requests while listening: whether it took the
 * step, or when the step it took began; `holds` says whether it has a step
 * to take back (pageHoldsUndo).
 */
export function listenForPageUndo(pageId: string, undo: (forward: boolean) => boolean | Promise<void>, holds: () => boolean) {
  const listener = (event: Event) => {
    const detail = (event as CustomEvent<PageUndoDetail>).detail;
    if (!detail || detail.handled || detail.pageId !== pageId) return;
    const taken = undo(detail.forward);
    detail.handled = taken !== false;
    if (taken instanceof Promise) detail.begun = taken;
  };
  const asked = (event: Event) => {
    const detail = (event as CustomEvent<PageUndoHeld>).detail;
    if (detail && !detail.held && detail.pageId === pageId) detail.held = holds();
  };
  document.addEventListener(pageUndoEvent, listener);
  document.addEventListener(pageUndoHeldEvent, asked);
  return () => { document.removeEventListener(pageUndoEvent, listener); document.removeEventListener(pageUndoHeldEvent, asked); };
}
