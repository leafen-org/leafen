import { useEffect, useMemo, useRef, useState, type MouseEvent, type RefObject } from "react";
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
 * with no headings at all (seen 2026-12-06 at CPU ×2).
 */
export function usePageOutlineNavigation(adapter: NativeEditorGraphAdapter, host: RefObject<HTMLElement | null>, followFrom = 1) {
  const headings = useMemo(() => pageOutlineHeadings(adapter.graph.blocks), [adapter.graph.blocks]);
  const [activeId, setActiveId] = useState<string | null>(null);
  const flashTimer = useRef<number | undefined>(undefined);
  const target = (id: string) => {
    const scope = host.current?.closest("[data-page-scroll]") ?? document;
    return scope.querySelector<HTMLElement>(`#${CSS.escape(blockAnchorId(id))}`);
  };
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
      // the window, as Notion's (seen 2026-11-14 at 1440×723: at 383.5 in
      // a page whose area starts at 44, at 419.5 in a center peek's whose
      // area starts at 116, every heading level alike).
      const scope = host.current?.closest("[data-page-scroll]");
      const line = ((scope?.getBoundingClientRect().top ?? 0) + window.innerHeight) / 2;
      let active = headings[0]?.block.id ?? null;
      for (const heading of headings) {
        const element = target(heading.block.id);
        if (!element) continue;
        if (element.getBoundingClientRect().top <= line) active = heading.block.id; else break;
      }
      setActiveId(active);
    };
    update();
    window.addEventListener("scroll", update, {passive:true,capture:true}); window.addEventListener("resize",update);
    return () => {
      window.cancelAnimationFrame(frame); window.clearTimeout(drawn);
      window.removeEventListener("scroll",update,{capture:true}); window.removeEventListener("resize",update);
    };
  }, [headings]);
  useEffect(() => () => window.clearTimeout(flashTimer.current), []);
  const jump = (id: string, event: MouseEvent<HTMLAnchorElement>) => {
    event.preventDefault();
    const element = target(id); if (!element) return;
    if (window.location.hash !== `#${blockAnchorId(id)}`) window.history.pushState(null,"",`#${blockAnchorId(id)}`);
    element.scrollIntoView({behavior:motionSafeScrollBehavior(),block:"center",inline:"nearest"});
    element.dataset.commentFlash = "true"; window.clearTimeout(flashTimer.current);
    flashTimer.current = window.setTimeout(() => delete element.dataset.commentFlash,1400);
  };
  return {headings,activeId,jump};
}

export function PageOutlineLink({ adapter, heading, active, onJump, className }: {
  adapter:NativeEditorGraphAdapter; heading:PageOutlineHeading; active:boolean;
  onJump:(id:string,event:MouseEvent<HTMLAnchorElement>)=>void; className:string;
}) {
  const live = useCollaborativeText(adapter.collaborationDocument, heading.block.id);
  const text = adapter.collaborationDocument ? live : adapter.text(heading.block);
  return <a className={className} data-level={heading.level} data-active={active || undefined}
    aria-current={active ? "location" : undefined} href={`#${blockAnchorId(heading.block.id)}`}
    onClick={event => onJump(heading.block.id,event)}><span {...ownWords()}>{text.trim() || blockItemText("common.untitled")}</span></a>;
}
