import { createContext, useCallback, useContext, useEffect, useLayoutEffect, useReducer, useRef, useSyncExternalStore, type Dispatch, type SetStateAction } from "react";
import type { NodeViewProps } from "@tiptap/react";
import type { Node as PMNode } from "@tiptap/pm/model";
import type { GraphBlock } from "@/contentGraph";
import { besideReads, sameBesidePlace, sameReads, type NativeTiptapGraphIndex } from "./nativeTiptapGraphIndex";
import { blocksReadingAnew } from "./nativeTiptapGraphAround";
import type { EditorSelection, NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import type { createNativeTiptapController } from "./nativeTiptapController";
import type { NativeTiptapAdapterStore, NativeTiptapUiState, NativeTiptapUiStore } from "./nativeTiptapLiveState";
import { placeAt, placeOf } from "./nativeTiptapDocumentPlaces";
import { blockAnchorId } from "./blockHandleModel";
import { tellNodeViews } from "./nodeViewPacing";

export type NativeTiptapReactValue = {
  /** The page's adapter as it is when read (nativeTiptapLiveState.ts). */
  adapter: NativeEditorGraphAdapter;
  /** The newest graph, which a view reads its block and neighbours from (useNativeTiptapNode). */
  latestGraph: NativeTiptapLatestGraph;
  controller: ReturnType<typeof createNativeTiptapController>;
  /** The selected blocks as they are when read; a view draws from useNativeTiptapUi. */
  selection: EditorSelection;
  setSelection: Dispatch<SetStateAction<EditorSelection>>;
  setColumnPreview: Dispatch<SetStateAction<ReadonlyMap<string, number>>>;
  staticReadOnlySemantics?: boolean;
  setActiveTabs: Dispatch<SetStateAction<ReadonlyMap<string, string>>>;
  ui: NativeTiptapUiStore;
  /** Tells node views when what they draw from the adapter beside its graph changed (createAdapterDrawn). */
  adapterDrawn: NativeTiptapAdapterDrawn;
};
export const NativeTiptapReactContext = createContext<NativeTiptapReactValue | null>(null);

/**
 * The page's adapter itself, new with each redraw of the page: for the views
 * that draw from all of it — databases, media, pages named — and the menus.
 */
export const NativeTiptapAdapterContext = createContext<NativeTiptapAdapterStore | null>(null);

const noAdapter = { subscribe: () => () => {}, get: () => null };

/** The page's adapter itself, drawn again with each new one; outside an editor, the one given. */
export function useNativeTiptapAdapter(fallback: NativeEditorGraphAdapter): NativeEditorGraphAdapter {
  const store = useContext(NativeTiptapAdapterContext) ?? noAdapter;
  return useSyncExternalStore(store.subscribe, store.get) ?? fallback;
}

const noUi = { subscribe: () => () => {}, subscribeChosen: () => () => {}, get: () => undefined };
const unheard = () => () => {};

/**
 * A part of the editor's selection, column drag or open tabs, drawn again
 * only when it changes. A view that reads it only in some cases (`heard`
 * false otherwise) is not told of every change in the others: each block of
 * a long page is.
 */
export function useNativeTiptapUi<T>(select: (state: NativeTiptapUiState) => T, outside?: T, heard = true): T {
  const ui = useContext(NativeTiptapReactContext)?.ui ?? noUi;
  return useSyncExternalStore(heard ? ui.subscribe : unheard, () => {
    const state = ui.get();
    return state ? select(state) : outside as T;
  });
}

/** Whether a block is chosen, drawn again only as it is chosen or let go (subscribeChosen). */
export function useNativeTiptapBlockChosen(blockId: string): boolean {
  const ui = useContext(NativeTiptapReactContext)?.ui ?? noUi;
  const subscribe = useCallback((listener: () => void) => ui.subscribeChosen(blockId, listener), [ui, blockId]);
  return useSyncExternalStore(subscribe, () => ui.get()?.selection.has(blockId) ?? false);
}

export { nativeTiptapGraphIndex, type NativeTiptapGraphIndex } from "./nativeTiptapGraphIndex";

/**
 * What node views draw from the page's adapter beside its graph
 * (adapterDrawnFieldsBesideGraph), told to them as it changes — the page
 * turned read-only, as its parent goes to the trash —, many at once on the
 * screen first and the rest a piece at a time (nodeViewPacing.ts). Told by
 * a new value of the views' context, each of the 60,000 views of a page of
 * 30,000 lines drew again in the one task that showed the change (some 4 s
 * of it at CPU ×2).
 */
export function createAdapterDrawn(initial: number) {
  let revision = initial;
  const views = new Map<() => void, string | undefined>();
  return {
    get: () => revision,
    /** `root`, the editor's. */
    tell(next: number, root?: HTMLElement | null) {
      if (next === revision) return;
      revision = next;
      tellNodeViews(root, [...views].map(([tell, id]) => ({ tell, element: id ? document.getElementById(blockAnchorId(id)) : null })));
    },
    /** A view of block `id` (none: drawn at once). */
    subscribe(id: string | undefined, listener: () => void) {
      views.set(listener, id);
      return () => { views.delete(listener); };
    },
  };
}

export type NativeTiptapAdapterDrawn = ReturnType<typeof createAdapterDrawn>;

// The views told at once are compared from this many graphs they were drawn with, at most.
const GRAPHS_COMPARED = 4;

/**
 * The newest graph's lookup, kept while the page draws and told once it has
 * (tell): a view draws again at once when its own block changes or first
 * reaches the graph; what it shows of the blocks around it, past the frame
 * that shows the change (tellAround, Editor.tsx), and only the views that
 * show something else then draw again (besideReads). Every view drew again
 * in a long page's paste, its task 300 ms (2026-11-14, 600 blocks, CPU ×2),
 * and again past that frame, 23,600 fibers. A view is told of its own block
 * (subscribeBlock) only when it changed beside its place: telling every view
 * of a 1,031-block page to look took some 3.5 ms of an Enter (2026-11-15).
 */
export function createLatestGraph(initial: NativeTiptapGraphIndex) {
  let current = initial, told = initial;
  const listeners = new Set<() => void>(), around = new Set<() => void>();
  const aroundViews = new Set<{ id: string | undefined; changed: () => boolean; redraw: () => void }>();
  const byBlock = new Map<string, Set<() => void>>();
  // While views are told of what is around their blocks: the graph the last one asked was drawn with, and the blocks that may read anew since.
  let asking: { since: NativeTiptapGraphIndex | null; named: ReadonlySet<string> | null;
    others: Map<NativeTiptapGraphIndex, ReadonlySet<string> | null> } | null = null;
  // The views of the blocks changed, each with where its block is drawn.
  const changedBlocks = (before: NativeTiptapGraphIndex, after: NativeTiptapGraphIndex) => {
    const changed: Array<{ tell: () => void; element: Element | null }> = [];
    const note = (id: string) => {
      const views = byBlock.get(id);
      if (!views) return;
      const element = document.getElementById(blockAnchorId(id));
      for (const tell of views) changed.push({ tell, element });
    };
    // The very blocks both lists start with and end with didn't change.
    const now = after.blocks, was = before.blocks, most = Math.min(now.length, was.length);
    let start = 0, end = 0;
    while (start < most && now[start] === was[start]) start += 1;
    while (end < most - start && now[now.length - 1 - end] === was[was.length - 1 - end]) end += 1;
    for (let index = start; index < now.length - end; index += 1) {
      const block = now[index], last = before.byId.get(block.id);
      if (!last || last !== block && !sameBesidePlace(block, last)) note(block.id);
    }
    for (let index = start; index < was.length - end; index += 1) if (!after.byId.has(was[index].id)) note(was[index].id);
    return changed;
  };
  return {
    get current() { return current; },
    keep(index: NativeTiptapGraphIndex) { current = index; },
    /** `root`, the editor's: many views changed at once draw on the screen first (nodeViewPacing.ts). */
    tell(root?: HTMLElement | null) {
      const before = told;
      told = current;
      for (const listener of [...listeners]) listener();
      if (before === current || !byBlock.size) return;
      tellNodeViews(root, changedBlocks(before, current));
    },
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => { listeners.delete(listener); };
    },
    subscribeBlock(id: string, listener: () => void) {
      const views = byBlock.get(id) ?? new Set<() => void>();
      views.add(listener); byBlock.set(id, views);
      return () => { views.delete(listener); if (!views.size && byBlock.get(id) === views) byBlock.delete(id); };
    },
    /** `root`, the editor's: the views of many blocks to draw again draw on the screen first (nodeViewPacing.ts). */
    tellAround(root?: HTMLElement | null) {
      for (const listener of [...around]) listener();
      const again: Array<{ tell: () => void; element: Element | null }> = [];
      asking = { since: null, named: null, others: new Map() };
      try {
        for (const view of [...aroundViews]) {
          if (view.changed()) again.push({ tell: view.redraw, element: view.id ? document.getElementById(blockAnchorId(view.id)) : null });
        }
      } finally { asking = null; }
      tellNodeViews(root, again);
    },
    /**
     * Whether a view of block `id`, last drawn with the graph `since`, may
     * show something else of the blocks around it now (blocksReadingAnew):
     * worked out once for all the views drawn with that graph, as they are
     * told (tellAround).
     */
    mayReadAnew(since: NativeTiptapGraphIndex, id: string) {
      if (!asking) return true;
      if (asking.since !== since) {
        let named = asking.others.get(since);
        if (named === undefined) {
          // Views drawn with many graphs, one here and one there, look for themselves.
          named = asking.others.size < GRAPHS_COMPARED ? blocksReadingAnew(since, current) : null;
          asking.others.set(since, named);
        }
        asking.since = since;
        asking.named = named;
      }
      return asking.named === null || asking.named.has(id);
    },
    subscribeAround(listener: () => void) {
      around.add(listener);
      return () => { around.delete(listener); };
    },
    /** A view of block `id`, drawn again (`redraw`) when what it shows around its block `changed()`. */
    subscribeAroundView(id: string | undefined, changed: () => boolean, redraw: () => void) {
      const view = { id, changed, redraw };
      aroundViews.add(view);
      return () => { aroundViews.delete(view); };
    },
  };
}

export type NativeTiptapLatestGraph = ReturnType<typeof createLatestGraph>;

/**
 * Where a node view's node sits in its editor's document now, or null while
 * the node is leaving it: a removed node's view can draw once more with its
 * old position, past the end of a shorter document (2026-10-25: undoing a
 * slash-made divider at a page's end showed the error screen). Node views
 * read their place only here.
 */
export function nodeViewPlace(props: Pick<NodeViewProps, "editor" | "getPos">) {
  const position = props.getPos();
  const doc = props.editor.state.doc;
  if (position === undefined || position < 0 || position > doc.content.size) return null;
  return doc.resolve(position);
}

/** Node views read the same native adapter as page menus and database widgets. */
export function useNativeTiptapNode(props: NodeViewProps) {
  const context = useContext(NativeTiptapReactContext);
  if (!context) throw new Error("Native node views require their page context.");
  const found = nodeOwner(props);
  const attrs = found?.owner?.attrs ?? {};
  const widgetId = props.node.type.name === "nativeWidget" ? props.node.attrs.blockId : null;
  const id: string | undefined = found ? widgetId || attrs.sourceId || attrs.id : undefined;
  // Its block as the newest graph has it, drawn again when what it draws of
  // it changes, not its place among its siblings (a line made or pasted
  // renumbers the places through the page, 2026-11-14): a write of its
  // content keeps the place the graph has (nativeEditorGraphAdapter.ts).
  const { latestGraph } = context;
  const drawn = useRef<GraphBlock | undefined>(undefined);
  const subscribe = useCallback((listener: () => void) => id ? latestGraph.subscribeBlock(id, listener) : () => {}, [id, latestGraph]);
  useSyncExternalStore(subscribe, () => {
    const now = id ? latestGraph.current.byId.get(id) : undefined, last = drawn.current;
    if (now && last && now !== last && sameBesidePlace(now, last)) return last;
    drawn.current = now;
    return now;
  });
  const graphIndex = latestGraph.current;
  useDrawnAround(latestGraph, graphIndex, id, Boolean(attrs.sourceId));
  const { adapterDrawn } = context;
  const subscribeDrawn = useCallback((listener: () => void) => adapterDrawn.subscribe(id, listener), [adapterDrawn, id]);
  useSyncExternalStore(subscribeDrawn, adapterDrawn.get);
  if (!found) return { ...context, graphIndex, block: null, depth: 0, occurrenceId: "", attrs: {} };
  const { depth } = found;
  const known = id ? graphIndex.byId.get(id) : undefined;
  if (widgetId && !known) return { ...context, graphIndex, block: null, depth, occurrenceId: "", attrs };
  const block = known ?? (id ? {
    id, parentId: null, afterId: null, position: "", type: attrs.kind, content: attrs.props,
  } as GraphBlock : null);
  return { ...context, graphIndex, block, depth, occurrenceId: String(attrs.id ?? ""), attrs };
}

/**
 * Draws the caller again with each change of the page's graph past the
 * frame that shows it, while `active`: what reads the whole graph as it
 * draws, as a block's open menu (its counts, its blocks).
 */
export function useNativeTiptapGraphRedraw(active: boolean) {
  const latestGraph = useContext(NativeTiptapReactContext)?.latestGraph;
  const [, redraw] = useReducer((count: number) => count + 1, 0);
  useEffect(() => active && latestGraph ? latestGraph.subscribeAround(redraw) : undefined, [active, latestGraph]);
}

/**
 * Draws a view again past the frame of a change (tellAround, in a
 * transition a press cuts) when what it shows of the blocks around its own
 * changed (besideReads), from the graph it was drawn with to the newest.
 */
function useDrawnAround(latestGraph: NativeTiptapLatestGraph, shown: NativeTiptapGraphIndex, id: string | undefined, copied: boolean) {
  const [, redraw] = useReducer((count: number) => count + 1, 0);
  const drawnWith = useRef<{ index: NativeTiptapGraphIndex; reads: readonly unknown[] | null } | null>(null);
  useLayoutEffect(() => { drawnWith.current = { index: shown, reads: null }; });
  useEffect(() => latestGraph.subscribeAroundView(id, () => {
    const drawnNow = drawnWith.current, now = latestGraph.current;
    if (!drawnNow || drawnNow.index === now) return false;
    if (!copied && id !== undefined && !latestGraph.mayReadAnew(drawnNow.index, id)) {
      drawnNow.index = now;
      return false;
    }
    const before = drawnNow.reads ?? besideReads(drawnNow.index, id, copied), after = besideReads(now, id, copied);
    if (!sameReads(before, after)) return true;
    drawnWith.current = { index: now, reads: after };
    return false;
  }, redraw), [copied, id, latestGraph]);
}

/** The block a node view's node belongs to and how many blocks stand above it; null while the node is leaving. */
function nodeOwner(props: NodeViewProps): { owner: PMNode | null; depth: number } | null {
  const doc = props.editor.state.doc;
  const place = placeOf(doc, props.node);
  if (place && place !== "twice") return place;
  // A view drawn with a node its document no longer holds — its block
  // changed, and it draws before its new node reaches it — reads the place
  // of the node standing where it is now.
  const position = props.getPos();
  if (position === undefined || position < 0 || position > doc.content.size) return null;
  const standing = placeAt(doc, position);
  if (standing && standing !== "twice") {
    return { owner: props.node.type.name === "nativeBlock" ? props.node : standing.owner, depth: standing.depth };
  }
  const resolved = doc.resolve(position);
  let owner = props.node.type.name === "nativeBlock" ? props.node : null;
  let depth = 0;
  for (let index = resolved.depth; index > 0; index--) {
    const node = resolved.node(index);
    if (node.type.name === "nativeBlock") { owner ??= node; depth++; }
  }
  return { owner, depth };
}

/** The block of this editor whose own are open in a window (InnerBlocksWindow), and the way to close it. */
export function useInsideOpen() {
  const ui = useContext(NativeTiptapReactContext)?.ui;
  const inside = useSyncExternalStore(ui?.subscribe ?? noAdapter.subscribe, () => ui?.get().inside ?? null);
  const close = useCallback(() => ui?.set("inside", null), [ui]);
  return { inside, close };
}
