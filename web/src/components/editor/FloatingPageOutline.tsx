import { Fragment, memo, useEffect, useRef, useState, type CSSProperties, type KeyboardEvent } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { useOverlayLayer } from "@/lib/overlayLayer";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { outlineScope } from "./outlineFollow";
import { useOutlineOverWideBlock } from "./outlineOverWide";
import { FIRST_MARK_UNDER_TOP, useOutlinePlace } from "./outlinePlace";
import { outlineDrawing, PageOutlineLinks, useLitOutlineItem, usePageOutlineNavigation } from "./usePageOutlineNavigation";
import type { PageOutlineHeading } from "./pageOutlineModel";
import styles from "./FloatingPageOutline.module.css";

// Its marks end 20px inside the page's scroll area, beside its scrollbar, in
// a page and in a center peek's window alike (a page's marks end at 1405
// beside the scrollbar from 1425; a center peek's end at 1172.5 inside its
// window's scrollbar from 1192.5); outlinePlace says how high. Its box, where
// the pointer opens its list, runs from 20px before the marks to the
// scrollbar and from the first mark to 24px under the last (the module's
// padding: 1369..1425 from 174, 68 tall for four marks; the list opens at
// 1371 and 1423, not at 1366).

/** Its marks, one a heading, drawn again only as the headings change (outlineDrawing); useLitOutlineItem lights the one read now. */
const OutlineMarks = memo(function OutlineMarks({ headings }: { headings: readonly PageOutlineHeading[] }) {
  return <Fragment key={outlineDrawing(headings)}>{headings.map(heading=><span key={heading.block.id} data-level={heading.level} />)}</Fragment>;
});

export function FloatingPageOutline({ adapter }: { adapter:NativeEditorGraphAdapter }) {
  const {t} = useTranslation("rowMenu");
  // Its own place in the page, after its body: by it the outline finds the
  // page it is drawn beside, and Tab reaches it there (tabThrough).
  const place = useRef<HTMLSpanElement>(null);
  const leaving = useRef(false);
  const host = useRef<HTMLElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const skipFocusOpen = useRef(false);
  const [open,setOpen] = useState(false);
  // How far under its first mark the page's scroll area goes on, as its list opens.
  const [under,setUnder] = useState<number>();
  const panel = useRef<HTMLDivElement>(null);
  const {headings,active,jump} = usePageOutlineNavigation(adapter,place,2);
  // Fewer than two headings show none: there is nothing to place. Where it
  // stands doesn't change with how many there are: a heading made or pasted
  // laid out the page it had just changed to place it again, inside the
  // press (2026-11-15: some 5 ms of a paste in a 1,031-block page at CPU ×2).
  const placed = headings.length >= 2;
  const {slot,start,visible:roomy} = useOutlinePlace(place,placed);
  // Out of sight and out of the pointer's way while a block wider than the
  // text passes beside it, unless the keys are in it.
  const [focusIn,setFocusIn] = useState(false), [keysIn,setKeysIn] = useState(false);
  const overWide = useOutlineOverWideBlock(place,trigger,roomy && placed) && !keysIn;
  const visible = roomy && placed && !overWide;
  const openList = () => {
    const area=outlineScope(place)?.getBoundingClientRect(), top=host.current?.getBoundingClientRect().top;
    if (area && top!==undefined) setUnder(Math.round(area.bottom-top));
    setOpen(true);
  };
  useLitOutlineItem(trigger,headings,active);
  useLitOutlineItem(panel,headings,active,{location:true,shown:open});
  useEffect(() => { if (!visible) {setOpen(false);setFocusIn(false);} }, [visible]);
  // A press beside its list closes it and goes on to what it pressed: the
  // list is there while the pointer or the focus rests on it and takes no
  // press from the page; the list is gone as the pointer leaves it. Its
  // layer leaves a draw and an effect after the pointer does,
  // so a press that came sooner — the pointer straight from the marks to the
  // page's "⋯", in a browser driven by a script or one kept busy — only
  // closed it, and the "⋯" opened nothing (2026-11-18).
  // Escape is the page's while the list only shows under the pointer: the list stays and the key goes on — the text
  // holding the caret chooses its block, a page with no caret takes it nowhere (the caret at a line's end or no caret
  // alike). With the focus in it, Escape gives it to the marks and closes it.
  useOverlayLayer(open && visible,{kind:"card",ref:host,escapeGoesOn:!focusIn,
    onEscape:focusIn ? ()=>{skipFocusOpen.current=true;trigger.current?.focus({preventScroll:true});setOpen(false);} : undefined,
    onOutsidePress:()=>setOpen(false)});
  // Drawn before the page's title, it is still reached after the page's body:
  // Tab comes to it by its place, goes through its list, and goes on from its place.
  const tabThrough = (event: KeyboardEvent<HTMLElement>) => {
    if (event.key!=="Tab" || event.altKey || event.ctrlKey || event.metaKey) return;
    const stops=[...event.currentTarget.querySelectorAll<HTMLElement>("button, a")];
    const next=stops[stops.indexOf(document.activeElement as HTMLElement)+(event.shiftKey ? -1 : 1)];
    if (next) {event.preventDefault();next.focus();return;}
    leaving.current=true;place.current?.focus({preventScroll:true});leaving.current=false;
  };
  const outline = <div className={styles.stand} style={{top:FIRST_MARK_UNDER_TOP-start}}>
    <nav ref={host} contentEditable={false} className={styles.outline} data-floating-page-outline
      hidden={!roomy || !placed} data-over-wide={overWide || undefined} style={{top:start,"--outline-under":under===undefined ? undefined : `${under}px`} as CSSProperties}
      aria-label={t("customize.tableOfContents")} onMouseEnter={openList} onMouseLeave={()=>{if (!host.current?.contains(document.activeElement)) setOpen(false);}}
      onFocus={event=>{setFocusIn(true);setKeysIn(event.target.matches(":focus-visible"));}}
      onBlur={event=>{if (!event.currentTarget.contains(event.relatedTarget)) {setFocusIn(false);setKeysIn(false);setOpen(false);}}} onKeyDown={tabThrough}>
      <button ref={trigger} type="button" tabIndex={-1} className={styles.indicators} aria-label={t("customize.tableOfContents")}
        aria-expanded={open} onFocus={()=>{if (skipFocusOpen.current) skipFocusOpen.current=false;else openList();}} onClick={openList}>
        <OutlineMarks headings={headings} />
      </button>
      {open ? <div ref={panel} className={styles.panel}>
        <PageOutlineLinks adapter={adapter} headings={headings} className={styles.link} onJump={jump} />
      </div> : null}
    </nav>
  </div>;
  return <><span ref={place} className={styles.place} hidden={!visible} tabIndex={0} data-page-outline-place
    onFocus={()=>{if (!leaving.current) trigger.current?.focus({preventScroll:true});}} />{slot ? createPortal(outline,slot) : null}</>;
}
