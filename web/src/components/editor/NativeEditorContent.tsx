import { memo, useCallback, useEffect, useLayoutEffect, useState, useSyncExternalStore, type ReactPortal } from "react";
import { createPortal } from "react-dom";
import { PureEditorContent, type ReactRenderer } from "@tiptap/react";
import type { Editor } from "@tiptap/core";
import { NODE_VIEWS_DRAWN_EVENT } from "./nativeTiptapLiveState";
import { listenOnceReached } from "./nodeViewListenersOnReach";
import { tellNodeViews } from "./nodeViewPacing";

// Tiptap draws every React node view in one list: a change to one view —
// each typed letter — drew the list of all of them again, and a long page
// committed all 6,000 of its views for it, 15 ms a letter on a 3,000-block
// page (2026-10-18). Here each view is a part of its own, drawn again when
// it changes; the list is drawn again only when views come or go.
//
// The list itself is drawn in groups of views made one after another: a view
// coming or going drew the list again with each of a long page's 6,000 views
// in it, and React, finding each one unchanged, looked through every part
// above it to the page's root for a changed provider (8 ms of an Enter or a
// ⌘V at CPU ×2 on a 1,031-block page, 2026-11-14). A view coming or going
// now draws its own group again, and the list goes through the groups only.
//
// The groups stand on shelves of their own, as a long page's list held so
// many groups that going through them was the cost: a change to one view —
// the block menu opening, its Escape — went past every group of the list on
// its way to the view, some 30 ms of each change at CPU ×2 on a page of
// 30,000 lines, and past only a shelf's groups now.
//
// A long page opening drew all its views in one task, a second with the
// screen still. The views it opens with are drawn from the top, the first
// screenful at once and the rest a part a frame, as a long page fills; the
// document holds every block meanwhile. Views made after (a typed
// block, a paste) are drawn at once, but as many as a page's opening, made
// at once — a long toggle opened — are drawn as it is.

const OPENING_AT_ONCE = 240;
const OPENING_PART = 480;
// A page opening, or a change, makes more views at once than this to be drawn a part a frame.
const OPENING_FROM = 600;
// Views in a group of the list, and groups on a shelf of it.
const GROUP_SIZE = 64;
const SHELF_SIZE = 64;


type Slot = {
  portal: ReactPortal;
  listeners: Set<() => void>;
  // The renderer drawn here; none for a view moved over from Tiptap's own
  // list, taken by the first renderer to draw under its name.
  owner: ReactRenderer | null;
};

// Tiptap names each renderer with a random 32-bit number, and a long page's
// views share one now and then: two views a block, 60,000 on a 30,000-line
// page, share one about a third of the times it opens. The second took the
// first's place in the list and left a block drawn as bare text, with no
// frame, handle or menu. A renderer whose name another view holds, or one
// still leaving the list, is named again here. Tiptap reads the name each
// time it draws or destroys the view, so the view keeps its new name; ours
// hold letters, which Tiptap's never do.
let renamed = 0;
const freshName = () => `view-${(renamed += 1)}`;

// A group of the list: the views it holds, kept as the same list while none
// of them comes or goes. It stays on the shelf it was made on.
type Group = { key: number; members: Set<string>; ids: readonly string[]; shelf: Shelf };
// A shelf of the list: its groups, and them as last drawn, kept as the same
// while none of them changes.
type DrawnShelf = { key: number; groups: readonly { key: number; ids: readonly string[] }[] };
type Shelf = { key: number; groups: Group[]; drawn: DrawnShelf | null };
// `added`: the views that came since the list last drawn (seen), in the order made.
type ViewList = { ids: readonly string[]; shelves: readonly DrawnShelf[]; added: readonly string[] };
const NONE_ADDED: readonly string[] = [];

function slotContent(existing: Record<string, ReactPortal>) {
  const slots = new Map<string, Slot>();
  const groups: Group[] = [];
  const shelves: Shelf[] = [];
  const groupOf = new Map<string, Group>();
  const touched = new Set<Group>();
  let added: string[] = [];
  let nextGroup = 0, nextShelf = 0;
  // A new view joins the last group made, or a new one when that is full, on
  // the last shelf made or a new one when that is full.
  const join = (id: string) => {
    let group = groups.at(-1);
    if (!group || group.members.size >= GROUP_SIZE) {
      let shelf = shelves.at(-1);
      if (!shelf || shelf.groups.length >= SHELF_SIZE) {
        shelf = { key: nextShelf++, groups: [], drawn: null };
        shelves.push(shelf);
      }
      group = { key: nextGroup++, members: new Set(), ids: [], shelf };
      groups.push(group);
      shelf.groups.push(group);
    }
    group.members.add(id);
    groupOf.set(id, group);
    touched.add(group);
    added.push(id);
  };
  const leave = (id: string) => {
    const group = groupOf.get(id);
    if (!group) return;
    groupOf.delete(id);
    group.members.delete(id);
    touched.add(group);
  };
  const viewList = (): ViewList => {
    for (const group of touched) {
      group.ids = [...group.members];
      group.shelf.drawn = null;
    }
    touched.clear();
    for (let at = groups.length - 1; at >= 0; at -= 1) {
      const group = groups[at];
      if (group.members.size) continue;
      groups.splice(at, 1);
      group.shelf.groups.splice(group.shelf.groups.indexOf(group), 1);
    }
    for (let at = shelves.length - 1; at >= 0; at -= 1) if (!shelves[at].groups.length) shelves.splice(at, 1);
    const drawn = shelves.map((shelf) => shelf.drawn ??= { key: shelf.key, groups: shelf.groups.map(({ key, ids }) => ({ key, ids })) });
    return { ids: [...slots.keys()], shelves: drawn, added: added.length ? [...added] : NONE_ADDED };
  };
  for (const [id, portal] of Object.entries(existing)) {
    // The views a page opens with were made before this list took over: their elements wait the same way.
    const element = (portal as { containerInfo?: unknown }).containerInfo;
    if (element instanceof HTMLElement) listenOnceReached(element);
    slots.set(id, { portal, listeners: new Set(), owner: null });
    join(id);
  }
  const listListeners = new Set<() => void>();
  let list = viewList();
  let lastSeen: ViewList | null = null;
  let record: Record<string, ReactPortal> | null = null;
  let listQueued = false;
  const changed = new Set<Slot>();
  let slotsQueued = false;
  // Changes are told after the editor's own work, as Tiptap tells them.
  // Views gone in one change, as many as a page's opening draws — a long
  // toggle closing — leave the list after the frame that shows the change:
  // the engine took their boxes out of the page already, and unmounting
  // them held that frame back (a toggle of 30,000 lines closed in 1.4 s at
  // CPU ×1, 1.1 s with them left after, 2026-12-06).
  let leaving: string[] = [];
  let leaveQueued = false;
  const leaveNow = () => {
    for (const id of leaving) leave(id);
    leaving = [];
  };
  const listChanged = () => {
    record = null;
    if (listQueued) return;
    listQueued = true;
    queueMicrotask(() => {
      listQueued = false;
      if (leaving.length <= OPENING_FROM) leaveNow();
      else if (!leaveQueued) {
        leaveQueued = true;
        window.requestAnimationFrame(() => window.setTimeout(() => {
          leaveQueued = false;
          leaveNow();
          listChanged();
        }));
      }
      list = viewList();
      for (const listener of [...listListeners]) listener();
    });
  };
  // Many changed at once draw on the screen first, the rest a part a frame (nodeViewPacing.ts).
  const slotChanged = (slot: Slot) => {
    changed.add(slot);
    if (slotsQueued) return;
    slotsQueued = true;
    queueMicrotask(() => {
      slotsQueued = false;
      const now = [...changed];
      changed.clear();
      const element = now.find((each) => each.owner)?.owner?.element;
      const root = element?.closest<HTMLElement>("[data-native-editor-content]");
      tellNodeViews(root, now.flatMap((each) => [...each.listeners].map((tell) => ({ tell, element: each.owner?.element ?? null }))));
    });
  };
  return {
    slot: (id: string) => slots.get(id),
    list: () => list,
    // The list drawn: the views that came by it are no longer new.
    seen(drawn: ViewList) {
      if (drawn === lastSeen) return;
      lastSeen = drawn;
      if (drawn.added.length) added = added.slice(drawn.added.length);
    },
    subscribeList(listener: () => void) {
      listListeners.add(listener);
      return () => { listListeners.delete(listener); };
    },
    setRenderer(id: string, renderer: ReactRenderer) {
      let slot = slots.get(id);
      if (slot ? slot.owner !== null && slot.owner !== renderer : groupOf.has(id)) {
        id = renderer.id = freshName();
        slot = undefined;
      }
      // React listens on a view's element once an event first comes its way (nodeViewListenersOnReach.ts).
      listenOnceReached(renderer.element);
      const portal = createPortal(renderer.reactElement, renderer.element, id);
      if (!slot) {
        slots.set(id, { portal, listeners: new Set(), owner: renderer });
        join(id);
        listChanged();
        return;
      }
      slot.owner = renderer;
      slot.portal = portal;
      slotChanged(slot);
    },
    // Tiptap marks a renderer destroyed before it takes its view out: a name
    // whose renderer still draws is left to it, as a renderer sharing the
    // name and gone before it first drew would take the other's view.
    removeRenderer(id: string) {
      if (slots.get(id)?.owner?.destroyed === false) return;
      if (!slots.delete(id)) return;
      leaving.push(id);
      listChanged();
    },
    // What Tiptap's own list reads, for anything else that asks.
    subscribe(listener: () => void) {
      listListeners.add(listener);
      return () => { listListeners.delete(listener); };
    },
    getSnapshot() {
      record ??= Object.fromEntries([...slots].map(([id, slot]) => [id, slot.portal]));
      return record;
    },
    getServerSnapshot() {
      record ??= Object.fromEntries([...slots].map(([id, slot]) => [id, slot.portal]));
      return record;
    },
  };
}

type SlotContent = ReturnType<typeof slotContent>;

// The page around the editor drawing again draws neither the list nor its views.
const NodeViewSlot = memo(function NodeViewSlot({ content, id }: { content: SlotContent; id: string }) {
  const slot = content.slot(id);
  const subscribe = useCallback((listener: () => void) => {
    if (!slot) return () => {};
    slot.listeners.add(listener);
    return () => { slot.listeners.delete(listener); };
  }, [slot]);
  return useSyncExternalStore(subscribe, () => slot?.portal ?? null);
});

// A group of the list draws again only when a view of it comes or goes, or
// is shown at the page's opening.
const NodeViewGroup = memo(function NodeViewGroup({ content, ids, hidden }: {
  content: SlotContent; ids: readonly string[]; hidden: ReadonlySet<string> | null;
}) {
  return <>{ids.map((id) => hidden?.has(id) ? null : <NodeViewSlot key={id} content={content} id={id} />)}</>;
});

// A shelf of the list draws again only when a group of it does. A group
// whose views all wait to be shown isn't drawn yet, and comes in whole when
// they are: put into the list one view at a time, each view looked past every
// view drawn after it for a place in the page, some 36 million steps as a
// page of 30,000 lines opened.
const NodeViewShelf = memo(function NodeViewShelf({ content, shelf, hidden }: {
  content: SlotContent; shelf: DrawnShelf; hidden: ReadonlySet<string> | null;
}) {
  return <>{shelf.groups.map((group) => hidden && group.ids.length && group.ids.every((id) => hidden.has(id)) ? null
    : <NodeViewGroup key={group.key} content={content} ids={group.ids}
      hidden={hidden && group.ids.some((id) => hidden.has(id)) ? hidden : null} />)}</>;
});

const NodeViewSlots = memo(function NodeViewSlots({ content }: { content: SlotContent }) {
  const list = useSyncExternalStore(content.subscribeList, content.list);
  const { ids, shelves, added } = list;
  // The views still to draw, top first: of the page's opening, and of a
  // change that made as many at once — a closed toggle's lines as it opens
  // (closedToggleLines.ts) — drawn the same way. `seen`: the list they were
  // last taken from.
  const [opening, setOpening] = useState<{ waiting: readonly string[]; seen: ViewList | null }>({ waiting: [], seen: null });
  if (opening.seen !== list && ids.length > 0 && (opening.seen === null || added.length > OPENING_FROM)) {
    const coming = opening.seen === null ? ids.length > OPENING_FROM ? ids.slice(OPENING_AT_ONCE) : [] : added.slice(OPENING_AT_ONCE);
    setOpening({ waiting: opening.waiting.length ? [...opening.waiting, ...coming] : coming, seen: list });
  }
  const waiting = opening.waiting;
  const seen = opening.seen !== null;
  useEffect(() => {
    if (!seen) return;
    if (!waiting.length) return;
    const frame = window.requestAnimationFrame(() => {
      const rest = waiting.slice(OPENING_PART);
      setOpening((current) => current.waiting === waiting ? { ...current, waiting: rest } : current);
      if (!rest.length) window.dispatchEvent(new Event(NODE_VIEWS_DRAWN_EVENT));
    });
    return () => window.cancelAnimationFrame(frame);
  }, [seen, waiting]);
  useLayoutEffect(() => content.seen(list), [content, list]);
  useLayoutEffect(() => {
    if (!waiting.length) return;
    drawing.add(content);
    return () => { drawing.delete(content); };
  }, [content, waiting.length]);
  useLayoutEffect(() => {
    if (seen && !waiting.length) openedContents.add(content);
  }, [content, seen, waiting]);
  const hidden = waiting.length ? new Set(waiting) : null;
  return <>{shelves.map((shelf) => <NodeViewShelf key={shelf.key} content={content} shelf={shelf}
    hidden={hidden && shelf.groups.some((group) => group.ids.some((id) => hidden.has(id))) ? hidden : null} />)}</>;
});

// The editors with views still to draw a part a frame (viewsWaiting).
const drawing = new Set<object>();

/** Whether an editor still has views to draw a part a frame: a long page opening, a long toggle opened. */
export function viewsWaiting() {
  return drawing.size > 0;
}

const slotContents = new WeakSet<object>();
// Contents that have drawn all the views their page opened with.
const openedContents = new WeakSet<object>();

/** Whether an editor has drawn all the views its page opened with: a view made since is new to the page. */
export function nodeViewsOpened(editor: Editor) {
  const content = (editor as WithContent).contentComponent;
  return Boolean(content && openedContents.has(content));
}

// Editors whose owner is leaving with their content (Editor.tsx), told before
// the content unmounts and taken back if the owner stays after all.
const editorsGoing = new WeakSet<object>();
export function editorGoing(editor: Editor, going: boolean) {
  if (going) editorsGoing.add(editor); else editorsGoing.delete(editor);
}

// Tiptap keeps the content on the editor without naming it in its type.
type WithContent = Editor & { contentComponent?: { getSnapshot(): Record<string, ReactPortal> } | null };

/** Tiptap's editor content with node views drawn each on their own. */
export class NativeEditorContent extends PureEditorContent {
  override init() {
    const editor = this.props.editor as WithContent | null;
    super.init();
    const current = editor?.contentComponent;
    if (!editor || !current || slotContents.has(current)) return;
    // Views made while Tiptap set itself up move over as they are.
    const content = slotContent(current.getSnapshot());
    slotContents.add(content);
    editor.contentComponent = content;
    this.forceUpdate();
  }

  // Tiptap's unmount keeps the editor for another content: it draws the
  // whole document again without its React views, taking each view's
  // elements out of the page, and moves what is left out of the page. An
  // editor its owner destroys right after (the page leaving) empties itself
  // then, out of the page: a long page's leaving did that work for nothing
  // in the frame it left in (2026-11-13: two fifths of the teardown of a
  // 37,000-element page, as profiled).
  override componentWillUnmount() {
    const editor = this.props.editor;
    if (editor && editorsGoing.has(editor) && !editor.isDestroyed) return;
    super.componentWillUnmount();
  }

  override render() {
    const { editor, innerRef, ...rest } = this.props;
    const content = (editor as WithContent | null)?.contentComponent;
    return <>
      <div {...rest} ref={(node) => {
        (this.editorContentRef as { current: unknown }).current = node;
        if (typeof innerRef === "function") innerRef(node);
        else if (innerRef) innerRef.current = node;
      }} />
      {content && slotContents.has(content) ? <NodeViewSlots content={content as SlotContent} /> : null}
    </>;
  }
}
