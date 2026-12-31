import type { ContentGraph, GraphOperation } from "@/contentGraph";
import { graphChangesCarried } from "./graphChangesCarried";
import type { BlockChangeWords } from "@/lib/blockChangesRefused";

/** Hears a change of the page's blocks; answers what it wrote in their words, for the server's answer to it. */
export type LocalGraphListener = (before: ContentGraph, after: ContentGraph, operations: readonly GraphOperation[]) => BlockChangeWords | undefined | void;

/**
 * Hears what is written to blocks as no step of the history: the block, the kinds of block it holds for, and what was
 * written; `graph`, the page as it stands then, where the blocks inside it were made or removed with it as its own parts.
 */
export type BlockFillListener = (blockId: string, kinds: ReadonlySet<string>, content: Record<string, unknown>, graph?: ContentGraph) => void;

// By page document, the history its blocks' changes made here go to (nativeEditorUndoOwner),
// and what hears those that are no step of it.
const listeners = new WeakMap<object, LocalGraphListener>();
const fillListeners = new WeakMap<object, BlockFillListener>();

type LocalGraphStep = { before: ContentGraph; after: ContentGraph };
// By page document, the last few of its changes made here, and how many there were.
const made = new WeakMap<object, { count: number; steps: readonly LocalGraphStep[] }>();
const NONE = { count: 0, steps: [] as readonly LocalGraphStep[] };

/**
 * The last changes this person made to a page's blocks here — an undo's and
 * what the app filled in for them too —, newest last, and how many there were
 * in all: what moved on the page otherwise, someone else moved
 * (simpleTableLinesMoved.ts).
 */
export function localGraphSteps(document: object | null) {
  return document && made.get(document) || NONE;
}

/** Whether this person's last few changes here took the block out of the page, or put it in, the latest of them; null for neither. */
export function blockPutHere(document: object | null, blockId: string): "in" | "out" | null {
  const holds = (graph: ContentGraph) => graph.blocks.some((block) => block.id === blockId);
  for (const { before, after } of [...localGraphSteps(document).steps].reverse()) {
    const now = holds(after);
    if (now !== holds(before)) return now ? "in" : "out";
  }
  return null;
}

/**
 * Where an editor's adapter tells the changes made through it: to the history
 * of its page document, whichever of the page's adapters makes them. The page
 * draws a new adapter each time it draws, which its history took up only once
 * that draw was done (the editor's sync, a microtask on): a change made through
 * the newest before then — a menu's command made as the page drew behind a
 * press — reached no history, and its ⌘Z took back what came before it, the
 * command left as it was ("/페이지 위치:" right after a line was typed, then
 * ⌘Z: the line typed went, the line made a page stayed, 2026-11-30, NAS
 * condition, CPU ×4, 3 of 8). An adapter with no document keeps its own.
 */
export function localGraphChanges(document: object | null) {
  const key = document ?? {};
  return {
    observe(listener: LocalGraphListener) {
      listeners.set(key, listener);
      return () => { if (listeners.get(key) === listener) listeners.delete(key); };
    },
    /** `step`: a change the history takes as one of its steps. Answers what it wrote in the words of its blocks, where the history keeps that. */
    tell(before: ContentGraph, after: ContentGraph, operations: readonly GraphOperation[], step = true): BlockChangeWords | undefined {
      const { count, steps } = localGraphSteps(key);
      made.set(key, { count: count + 1, steps: [...steps.slice(-7), { before, after }] });
      // A change a request of its own carries is no step of the history (graphChangesCarried.ts).
      return step && !graphChangesCarried() ? listeners.get(key)?.(before, after, operations) || undefined : undefined;
    },
    observeFills(listener: BlockFillListener) {
      fillListeners.set(key, listener);
      return () => { if (fillListeners.get(key) === listener) fillListeners.delete(key); };
    },
    tellFill: ((blockId, kinds, content, graph) => fillListeners.get(key)?.(blockId, kinds, content, graph)) as BlockFillListener,
  };
}
