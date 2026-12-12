import type { ContentGraph, GraphBlock } from "@/contentGraph";
import type { Page } from "@/types";
import { showPageAhead } from "@/lib/pagesShownAhead";
import type { EditorMoveContext } from "./editorRuntimeTypes";
import { isPageBlock } from "./pageBlock";

/**
 * The pages blocks moved to another page carry there: page blocks among
 * them, and those under them through blocks that are no pages (a toggle
 * holding a page), whose page is then the one they go to.
 */
export function pagesCarried(graph: ContentGraph, blockIds: readonly string[]): string[] {
  const children = new Map<string, GraphBlock[]>();
  for (const block of graph.blocks) if (block.parentId) children.set(block.parentId, [...children.get(block.parentId) ?? [], block]);
  const carried: string[] = [];
  const walk = (block: GraphBlock) => {
    if (isPageBlock(block)) carried.push(block.id);
    else for (const child of children.get(block.id) ?? []) walk(child);
  };
  for (const id of blockIds) {
    const block = graph.blocks.find((candidate) => candidate.id === id);
    if (block) walk(block);
  }
  return carried;
}

export type PagesCarriedAhead = {
  /** The pages carried. */
  pageIds: readonly string[];
  /** Lets go of them once `read`, the list read again after the move or its refusal, settles. */
  done(read?: Promise<unknown>): void;
};

/**
 * Lists the pages a block move carries (`pageIds`) under the page they go
 * to from the press, last there: a line put in another page with "페이지
 * 위치:" leaves a link whose card names the chosen page at once, where it
 * once named the page it was turned in until the list was read again after
 * the move, a second and more, and the sidebar showed that page holding it
 * meanwhile. Held so
 * through every list read till the one after the move (pagesShownAhead.ts),
 * which the server answers as it holds them, moved or refused. Null when
 * they carry none or the list can't be shown here.
 */
export function showPagesCarriedAhead(context: EditorMoveContext, pageIds: readonly string[], toPageId: string,
  made: readonly Page[] = []): PagesCarriedAhead | null {
  if (!pageIds.length || !context.showPagesAhead) return null;
  let release = () => {};
  const until = new Promise<void>((resolve) => { release = resolve; });
  const to = context.pages.find((page) => page.id === toPageId);
  const last = context.pages.reduce((most, page) => page.parentId === toPageId ? Math.max(most, page.position) : most, 0);
  // Those the move makes (`made`) are listed so till the server lists them (pagesShownAhead.ts).
  pageIds.forEach((pageId, index) => showPageAhead(pageId, {
    parentId: toPageId, position: last + 1 + index, ...(to ? { teamspaceId: to.teamspaceId } : {}), inTrash: false,
    ...made.filter(({ id }) => id === pageId).map((page) => ({ page })).at(0),
  }, until));
  context.showPagesAhead();
  let ended = false;
  return { pageIds, done: (read) => {
    if (ended) return;
    ended = true;
    void (read ?? Promise.resolve()).finally(release).catch(() => undefined);
  } };
}

/**
 * The pages a move only passes through — lines it makes pages to send them
 * back to lines (its ⌘Z) or into a database, pages it makes around blocks —
 * listed nowhere from the press: `pageIds`. A list read between the move's
 * steps showed this page holding them, its sidebar row drawing a child for a
 * moment (after a "페이지 위치:" ⌘Z; a line moved into a database, its ⌘Z
 * and ⌘⇧Z). `done` lets go once `read`, the list read as the move's step
 * ends, and what follows it in the same turn are done, and `saved` says the
 * page's own change is saved, then reads the list again.
 */
export function hidePassingPages(context: EditorMoveContext, pageIds: readonly string[], saved: () => Promise<unknown>): PagesCarriedAhead | null {
  if (!pageIds.length || !context.showPagesAhead) return null;
  let release = () => {};
  const until = new Promise<void>((resolve) => { release = resolve; });
  for (const pageId of pageIds) showPageAhead(pageId, { inTrash: true }, until);
  context.showPagesAhead();
  let ended = false;
  return { pageIds, done: (read) => {
    if (ended) return;
    ended = true;
    void (read ?? Promise.resolve()).catch(() => undefined)
      .then(() => new Promise((next) => window.setTimeout(next)))
      .then(saved).finally(release).then(() => context.onPagesChanged?.()).catch(() => undefined);
  } };
}
