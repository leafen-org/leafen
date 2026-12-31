import { Fragment, memo, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type MouseEvent, type RefObject } from "react";
import { useLocale } from "react-aria";
import { useCollaborativeText } from "@/collaboration";
import { blockAnchorId } from "./blockHandleModel";
import { lineWithClosedMentions, spansWordsAsRead } from "@/lib/closedMentions";
import { ownWords } from "@/lib/textDirection";
import { blockItemText } from "./blockItemLabels";
import { blocksReaching, followOutlinePage, outlineScope } from "./outlineFollow";
import { staticProjectionSpans } from "./nativeTiptapGraph";
import { scrollToLinkedBlock } from "./useBlockAnchorScroll";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { pageOutlineHeadings, type PageOutlineHeading } from "./pageOutlineModel";

/** How far down the page's scroll area the heading nearest to it is taken for the one read. */
const READ_SHARE = 0.25;
/** How long a heading pressed in the list, not in sight yet, is waited for as the page scrolls to it. */
const SCROLLED_TO_WITHIN = 1500;

/**
 * A heading block's own box, the space over its words too but not what a toggle heading holds, which stands in the text's
 * own node (NativeTiptapChildrenView) or under the block (BlockFrame); one not drawn has none.
 */
function headingBox(block: HTMLElement | null) {
  const box = block?.getBoundingClientRect();
  if (!block || !box?.height) return undefined;
  const held = block.querySelector("[data-native-children], :scope > [data-direction]")?.getBoundingClientRect().height ?? 0;
  return { top: box.top, bottom: box.bottom - held };
}

/**
 * The page's headings, and the way to one of them pressed in an outline: over
 * to where a link on the page to it would go, or nowhere when all of it is in
 * sight already. `onGo` is told of it as it goes.
 */
export function usePageOutline(adapter: NativeEditorGraphAdapter, host: RefObject<HTMLElement | null>, onGo?: (id: string) => void) {
  const headings = useMemo(() => pageOutlineHeadings(adapter.graph.blocks), [adapter.graph.blocks]);
  const flashTimer = useRef<number | undefined>(undefined);
  const target = useCallback((id: string) => {
    const scope = outlineScope(host) ?? document;
    return scope.querySelector<HTMLElement>(`#${CSS.escape(blockAnchorId(id))}`);
  }, [host]);
  useEffect(() => () => window.clearTimeout(flashTimer.current), []);
  // The same at each draw, so the links drawn once for the headings stay as they are.
  const jump = useCallback((id: string, event: MouseEvent<HTMLAnchorElement>) => {
    event.preventDefault();
    const element = target(id); if (!element) return;
    if (window.location.hash !== `#${blockAnchorId(id)}`) window.history.pushState(null,"",`#${blockAnchorId(id)}`);
    const box = headingBox(element), area = outlineScope(host)?.getBoundingClientRect();
    if (!box || !area || box.top < area.top || box.bottom > area.bottom) scrollToLinkedBlock(element);
    onGo?.(id);
    element.dataset.commentFlash = "true"; window.clearTimeout(flashTimer.current);
    flashTimer.current = window.setTimeout(() => delete element.dataset.commentFlash,1400);
  }, [target, host, onGo]);
  return { headings, target, jump };
}

/**
 * The page's outline with the heading read now, followed as the page scrolls
 * and changes once there are two headings (the floating outline shows none
 * for fewer). Where they stand is read after the frame is drawn
 * (followOutlinePage): read as the frame began, the tab taking another tab's
 * 10,000 pasted lines laid them out for this alone at each change, in a page
 * with no headings at all.
 */
export function usePageOutlineNavigation(adapter: NativeEditorGraphAdapter, host: RefObject<HTMLElement | null>) {
  // The heading read now, and where it stands among them.
  const [active, setActive] = useState<OutlineActive>(NONE_READ);
  // The heading pressed in the list, the one read for as long as it stays in sight.
  const pressed = useRef<{ id: string; index: number; seen: boolean; at: number } | null>(null);
  const { headings, target, jump } = usePageOutline(adapter, host, useCallback((id: string) => {
    pressed.current = { id, index: -1, seen: false, at: performance.now() };
    setActive({ id, index: -1 });
  }, []));
  // The headings by the page's own block each stands in, in reading order:
  // those blocks stand one under another down the page, while the headings
  // in one of them (a column list's) may stand beside each other.
  const runs = useMemo(() => {
    const list: Array<{ top: string; from: number; to: number }> = [];
    headings.forEach((heading, index) => {
      const last = list.at(-1);
      if (last?.top === heading.top) last.to = index + 1;
      else list.push({ top: heading.top, from: index, to: index + 1 });
    });
    return list;
  }, [headings]);
  useEffect(() => {
    if (headings.length < 2) return;
    const scope = outlineScope(host);
    const read = () => {
      const area = scope?.getBoundingClientRect() ?? { top: 0, bottom: window.innerHeight, height: window.innerHeight };
      const light = (index: number) => {
        const id = headings[index]?.block.id ?? null;
        setActive((current) => current.id === id && current.index === index ? current : { id, index: id === null ? -1 : index });
      };
      const held = pressed.current;
      if (held) {
        const box = headingBox(target(held.id));
        const inSight = box && box.bottom > area.top && box.top < area.bottom;
        held.seen ||= Boolean(inSight);
        const index = inSight || (box && !held.seen && performance.now() - held.at < SCROLLED_TO_WITHIN) ? placeOf(headings, held) : -1;
        if (index >= 0) { held.index = index; light(index); return; }
        pressed.current = null;
      }
      // The one read is the heading whose block's middle is the nearest to a
      // quarter of the way down the page's scroll area, over it or under it,
      // every heading level alike and at the page's foot too, where the last
      // ones may never come so far up (169.1 to 169.7 of an area 679 high
      // halve the way between two headings where the light goes from one to
      // the other).
      // The page's blocks holding them are halved for the last whose top has
      // come up to that line, and the headings of that one and of the blocks
      // before and after it are read, in each stack of blocks no further than
      // the first past the nearest one yet: going through them all from the
      // first, each scroll near the foot of a page of 30,000 headings read
      // where every one stood.
      const line = area.top + area.height * READ_SHARE;
      const at = blocksReaching(line, runs.length, (index) => target(runs[index].top)?.getBoundingClientRect().top) - 1;
      let nearest = 0, gap = Infinity;
      for (const run of runs.slice(Math.max(0, at - 1), at + 2)) {
        let past: string | null | undefined;
        for (let index = run.from; index < run.to; index += 1) {
          const { block } = headings[index];
          if (past !== undefined && block.parentId === past) continue;
          const box = headingBox(target(block.id));
          if (!box) continue;
          const off = (box.top + box.bottom) / 2 - line;
          if (Math.abs(off) < gap) { nearest = index; gap = Math.abs(off); } else if (off > gap) past = block.parentId;
        }
      }
      light(nearest);
    };
    return followOutlinePage(scope, read).stop;
  }, [headings, runs, target, host]);
  return {headings,active,jump};
}

/** The heading read now, and its place among the page's headings (-1 for none). */
export type OutlineActive = { id: string | null; index: number };
const NONE_READ: OutlineActive = { id: null, index: -1 };

/** Where a heading stands among them, looked for by its block once they changed since it was read there (-1 for none). */
function placeOf(headings: readonly PageOutlineHeading[], { id, index }: { id: string; index: number }) {
  return headings[index]?.block.id === id ? index : headings.findIndex((heading) => heading.block.id === id);
}

/**
 * Lights the item of the heading read now in place, among `list`'s children —
 * an item a heading, in order, drawn once for the headings (PageOutlineLinks,
 * the floating outline's marks): drawn again at each move of the one read, a
 * page of 30,000 headings drew every item again at each scroll that moved it.
 * A link says it is where the page is read (`location`); `shown` is whether
 * the list is drawn now.
 */
export function useLitOutlineItem(list: RefObject<HTMLElement | null>, headings: readonly PageOutlineHeading[], active: OutlineActive,
  { location = false, shown = true }: { location?: boolean; shown?: boolean } = {}) {
  useLayoutEffect(() => {
    if (!shown || active.id === null) return;
    const index = placeOf(headings, { id: active.id, index: active.index });
    const item = index < 0 ? null : list.current?.children[index];
    if (!(item instanceof HTMLElement)) return;
    item.dataset.active = "true";
    if (location) item.setAttribute("aria-current", "location");
    return () => {
      delete item.dataset.active;
      if (location) item.removeAttribute("aria-current");
    };
  }, [list, headings, active, location, shown]);
}

function PageOutlineLink({ adapter, heading, onJump, className }: {
  adapter:NativeEditorGraphAdapter; heading:PageOutlineHeading;
  onJump:(id:string,event:MouseEvent<HTMLAnchorElement>)=>void; className:string;
}) {
  const live = useCollaborativeText(adapter.collaborationDocument, heading.block.id);
  // A mention its reader can't open as the page itself says it, in the page's document and on a published page alike.
  const spans = adapter.collaborationDocument ? undefined : staticProjectionSpans(heading.block.content.rich);
  const text = spans ? spansWordsAsRead(spans) : lineWithClosedMentions(adapter.collaborationDocument ? live : adapter.text(heading.block));
  return <a className={className} data-level={heading.level} href={`#${blockAnchorId(heading.block.id)}`}
    onClick={event => onJump(heading.block.id,event)}><span {...ownWords()}>{text.trim() || blockItemText("common.untitled")}</span></a>;
}

/**
 * Which drawing of an outline's items, one a heading, this is: a new one each
 * 256 headings more or fewer. Items added to a drawing are put in the page
 * one by one, each after looking past all those after it for one already
 * there — 30,000 headings come at once (every line of a long page turned
 * into a heading) took 450 million such steps, about a second of the turn's
 * first frame at CPU ×1 (2026-12-17). A new drawing puts all its items in
 * at once; within one drawing, a few added at a time stay cheap.
 */
export function outlineDrawing(headings: readonly PageOutlineHeading[]) {
  return Math.floor(headings.length / 256);
}

/**
 * The outline's links, one a heading, drawn again only as the headings change, or the language an empty one's line is in;
 * useLitOutlineItem lights the one read now.
 */
export const PageOutlineLinks = memo(function PageOutlineLinks({ adapter, headings, onJump, className }: {
  adapter:NativeEditorGraphAdapter; headings:readonly PageOutlineHeading[];
  onJump:(id:string,event:MouseEvent<HTMLAnchorElement>)=>void; className:string;
}) {
  useLocale();
  return <Fragment key={outlineDrawing(headings)}>
    {headings.map(heading => <PageOutlineLink key={heading.block.id} adapter={adapter} heading={heading} className={className} onJump={onJump} />)}
  </Fragment>;
});
