// The page menu's "실행 취소" (⌘Z) asks the page's own editor to
// undo its last change, as ⌘Z there does. One editor answers, however many
// show the page.

import type { ContentGraph, GraphOperation } from "@/contentGraph";
import { surfaceOpenNow } from "@/lib/openSurfaces";
import { pageOwningHistory } from "./editorScope";
import { pageEditorOpenHere, pageOpenBehindPeeks } from "./nativeTiptapFocus";
import { nativeEditorScope } from "./nativeEditorUndoScopes";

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
type Step = (forward: boolean) => Promise<boolean>;
type PageHistoryStep = { pageId: string; key: string; step: Step; shown?: boolean; scope?: string; noted?: NotedStep };
/** A step a history took: taken out of it again — by a notice's button, which took back what it did (`taken`), ⌘⇧Z does it again —, and whether it ends it, nothing done or undone since. */
export type NotedStep = { drop(taken?: boolean): void; latest(): boolean };

/**
 * Whose history a change to a page joins: the page's own while it is open
 * (its editor drawn, alone or in a peek); else, made from the sidebar or a
 * database's row, the history ⌘Z takes from now — the open page's, which
 * takes back whatever was changed while it is open (a page renamed in the
 * sidebar comes back with ⌘Z on another) — or, with no page open, the
 * screen's own (the home, the library; surfaceUndo.ts).
 */
export function historyPageOf(changed: string) {
  if (pageEditorOpenHere(changed)) return changed;
  return pageOwningHistory() ?? (pageOpenBehindPeeks() ? changed : surfaceOpenNow() ?? changed);
}

/**
 * Whose history a page going away joins, to the trash: not its own, which goes with it, but that of the page its peek
 * leaves, or of the screen with no page open; none when it is the page open, the screen going on to another.
 */
export function historyPageLeftBy(going: string) {
  const open = pageOpenBehindPeeks();
  if (!open) return surfaceOpenNow();
  return open === going ? null : pageEditorOpenHere(going) ? open : historyPageOf(going);
}

let withinStep = 0, together: Step[] | null = null, groups = 0;

/**
 * Writes what is a part of a step its caller notes — a sidebar page dropped in a body, a step's own going back or
 * forward (notePageHistoryStep) — or of no step at all: none is noted of it. What is written as it is called counts,
 * not after it waited.
 */
export function asPartOfStep<T>(write: () => T): T {
  withinStep += 1;
  try { return write(); } finally { withinStep -= 1; }
}

/** Whether what is written now makes no step of its own (asPartOfStep). */
export const withinAnotherStep = () => withinStep > 0;

/** Changes one press makes to several pages — an icon given to the chosen page lines — are one ⌘Z. */
export function asOneStep(pageId: string, write: () => void) {
  if (withinStep || together) return write();
  const steps: Step[] = together = [];
  try { write(); } finally { together = null; }
  if (!steps.length) return;
  notePageHistoryStep(pageId, `together:${pageId}:${++groups}`, async (forward) => {
    const done = await Promise.all((forward ? steps : [...steps].reverse()).map((step) => step(forward)));
    return done.some(Boolean);
  });
}

/**
 * What was typed in the page's title, or a change to its look, takes its place in a page's history (historyPageOf):
 * there is one ⌘Z. Null where none took it. `shown`: the step shows what it does as it is taken, the server told
 * behind it in the order taken, so the next ⌘Z or ⌘⇧Z doesn't wait for its answer (recordShownNativeEditorCommand).
 */
export function notePageHistoryStep(pageId: string, key: string, step: Step, history: string | null = historyPageOf(pageId), shown = false): NotedStep | null {
  if (withinStep || !history) return null;
  if (together) { together.push(step); return null; }
  const detail: PageHistoryStep = { pageId: history, key, step: (forward) => asPartOfStep(() => step(forward)), shown };
  document.dispatchEvent(new CustomEvent<PageHistoryStep>(pageHistoryStepEvent, { detail }));
  const { scope, noted } = detail;
  if (noted) return noted;
  return scope ? { drop: (taken) => nativeEditorScope(scope)?.drop(key, taken), latest: () => nativeEditorScope(scope)?.latest(key) ?? false } : null;
}

/**
 * Takes the page's steps while listening: `listener` answers the scope of the history that took one, or, for a
 * screen's that isn't an editor's, the step as it took it.
 */
export function listenForPageHistoryStep(pageId: string, listener: (key: string, step: Step, shown: boolean) => string | NotedStep | undefined) {
  const heard = (event: Event) => {
    const detail = (event as CustomEvent<PageHistoryStep>).detail;
    if (detail?.pageId !== pageId) return;
    const taken = listener(detail.key, detail.step, Boolean(detail.shown));
    if (typeof taken === "string") detail.scope = taken; else if (taken) detail.noted = taken;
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
type PageUndoHeld = { pageId: string; forward: boolean; held: boolean };

/**
 * Whether the page's history holds a step "실행 취소" would take back now. The
 * page menu's "더 보기 › 실행 취소" is there only then, for whoever may edit
 * the page — its owner, a member or a guest given edit (on a database's
 * "⋯": none on opening, there once a cell is typed in, gone once it has
 * taken the letter back; never for a guest given view). `forward`: one "다시
 * 실행" would do again, which a phone's sheet of the page offers beside it.
 */
export function pageHoldsUndo(pageId: string, forward = false) {
  const detail: PageUndoHeld = { pageId, forward, held: false };
  document.dispatchEvent(new CustomEvent<PageUndoHeld>(pageUndoHeldEvent, { detail }));
  return detail.held;
}

/**
 * Runs undo for the page's requests while listening: whether it took the
 * step, or when the step it took began; `holds` says whether it has a step
 * to take back, or, forward, to do again (pageHoldsUndo).
 */
export function listenForPageUndo(pageId: string, undo: (forward: boolean) => boolean | Promise<void>, holds: (forward: boolean) => boolean) {
  const listener = (event: Event) => {
    const detail = (event as CustomEvent<PageUndoDetail>).detail;
    if (!detail || detail.handled || detail.pageId !== pageId) return;
    const taken = undo(detail.forward);
    detail.handled = taken !== false;
    if (taken instanceof Promise) detail.begun = taken;
  };
  const asked = (event: Event) => {
    const detail = (event as CustomEvent<PageUndoHeld>).detail;
    if (detail && !detail.held && detail.pageId === pageId) detail.held = holds(detail.forward);
  };
  document.addEventListener(pageUndoEvent, listener);
  document.addEventListener(pageUndoHeldEvent, asked);
  return () => { document.removeEventListener(pageUndoEvent, listener); document.removeEventListener(pageUndoHeldEvent, asked); };
}
