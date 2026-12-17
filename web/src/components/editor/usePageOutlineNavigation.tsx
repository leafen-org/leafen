import { Fragment, memo, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type MouseEvent, type RefObject } from "react";
import { useCollaborativeText } from "@/collaboration";
import { motionSafeScrollBehavior } from "@/lib/motion";
import { blockAnchorId } from "./blockHandleModel";
import { ownWords } from "@/lib/textDirection";
import { blockItemText } from "./blockItemLabels";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { pageOutlineHeadings, type PageOutlineHeading } from "./pageOutlineModel";

/**
 * The page's headings and the one read now, followed as the page scrolls and
 * changes once there are at least `followFrom` of them (the floating outline
 * shows none for fewer than two). Where they stand is read after the frame is
 * drawn, the page laid out by then: read as the frame began, it laid out
 * every line changed since the last frame first — the tab taking another
 * tab's 10,000 pasted lines did so for this alone at each change, in a page
 * with no headings at all.
 */
export function usePageOutlineNavigation(adapter: NativeEditorGraphAdapter, host: RefObject<HTMLElement | null>, followFrom = 1) {
  const headings = useMemo(() => pageOutlineHeadings(adapter.graph.blocks), [adapter.graph.blocks]);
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
  // The heading read now, and where it stands among them.
  const [active, setActive] = useState<OutlineActive>(NONE_READ);
  const flashTimer = useRef<number | undefined>(undefined);
  const target = useCallback((id: string) => {
    const scope = host.current?.closest("[data-page-scroll]") ?? document;
    return scope.querySelector<HTMLElement>(`#${CSS.escape(blockAnchorId(id))}`);
  }, [host]);
  useEffect(() => {
    if (headings.length < followFrom) return;
    let frame = 0, drawn = 0;
    const update = () => {
      if (frame || drawn) return;
      frame = window.requestAnimationFrame(() => { frame = 0; drawn = window.setTimeout(read); });
    };
    const read = () => {
      drawn = 0;
      // A heading is the one read once its block's top has come up to
      // halfway between the top of the page's scroll area and the foot of
      // the window, every heading level alike (at 383.5 in a page whose area
      // starts at 44, at 419.5 in a center peek's whose area starts at 116, in
      // a 723-high window).
      // The first heading in reading order whose top is still under it ends
      // the ones read; the one before that is read now. The page's blocks
      // holding them are halved for the last whose top has come up to the
      // line — those before it are wholly above it, those after wholly under
      // it — and only that one's headings are read in order: going through
      // them all from the first, each scroll near the foot of a page of
      // 30,000 headings read where every one stood.
      const scope = host.current?.closest("[data-page-scroll]");
      const line = ((scope?.getBoundingClientRect().top ?? 0) + window.innerHeight) / 2;
      const topOf = (id: string) => target(id)?.getBoundingClientRect().top;
      let low = 0, high = runs.length;
      while (low < high) {
        const middle = (low + high) >> 1;
        // A block not drawn (yet) is passed over, as its headings are.
        let at = middle;
        let top = topOf(runs[at].top);
        while (top === undefined && ++at < high) top = topOf(runs[at].top);
        if (top !== undefined && top <= line) low = at + 1; else high = middle;
      }
      const run = runs[low - 1];
      let at = Math.max(0, (run?.from ?? 0) - 1);
      for (let index = run?.from ?? 0; run && index < run.to; index += 1) {
        const top = topOf(headings[index].block.id);
        if (top === undefined) continue;
        if (top <= line) at = index; else break;
      }
      const id = headings[at]?.block.id ?? null;
      setActive((current) => current.id === id && current.index === at ? current : { id, index: id === null ? -1 : at });
    };
    update();
    window.addEventListener("scroll", update, {passive:true,capture:true}); window.addEventListener("resize",update);
    return () => {
      window.cancelAnimationFrame(frame); window.clearTimeout(drawn);
      window.removeEventListener("scroll",update,{capture:true}); window.removeEventListener("resize",update);
    };
  }, [headings, runs, target]);
  useEffect(() => () => window.clearTimeout(flashTimer.current), []);
  // The same at each draw, so the links drawn once for the headings stay as they are.
  const jump = useCallback((id: string, event: MouseEvent<HTMLAnchorElement>) => {
    event.preventDefault();
    const element = target(id); if (!element) return;
    if (window.location.hash !== `#${blockAnchorId(id)}`) window.history.pushState(null,"",`#${blockAnchorId(id)}`);
    element.scrollIntoView({behavior:motionSafeScrollBehavior(),block:"center",inline:"nearest"});
    element.dataset.commentFlash = "true"; window.clearTimeout(flashTimer.current);
    flashTimer.current = window.setTimeout(() => delete element.dataset.commentFlash,1400);
  }, [target]);
  return {headings,active,jump};
}

/** The heading read now, and its place among the page's headings (-1 for none). */
export type OutlineActive = { id: string | null; index: number };
const NONE_READ: OutlineActive = { id: null, index: -1 };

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
    // Read before the headings it was read among changed, it is looked for by its block.
    const index = headings[active.index]?.block.id === active.id ? active.index : headings.findIndex((heading) => heading.block.id === active.id);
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
  const text = adapter.collaborationDocument ? live : adapter.text(heading.block);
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

/** The outline's links, one a heading, drawn again only as the headings change; useLitOutlineItem lights the one read now. */
export const PageOutlineLinks = memo(function PageOutlineLinks({ adapter, headings, onJump, className }: {
  adapter:NativeEditorGraphAdapter; headings:readonly PageOutlineHeading[];
  onJump:(id:string,event:MouseEvent<HTMLAnchorElement>)=>void; className:string;
}) {
  return <Fragment key={outlineDrawing(headings)}>
    {headings.map(heading => <PageOutlineLink key={heading.block.id} adapter={adapter} heading={heading} className={className} onJump={onJump} />)}
  </Fragment>;
});
