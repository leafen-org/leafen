import { type PointerEvent as ReactPointerEvent, type RefObject, useLayoutEffect, useRef } from "react";
import { blockItemText } from "./blockItemLabels";
import styles from "./editorStyles.generated.module.css";
import { followPress } from "../../../../shared-web/src/followPress";
import { readsRightToLeft } from "@/lib/readingDirection";

/**
 * A framed block's size: its width as a share of the column, drawn while it
 * is dragged; its block's width in px, kept when the drag ends (block_width,
 * keptBlockWidth) — or `whole` where it stepped to the column's
 * own block, which keeps no width, or `full` where it stepped to the widest
 * past the column, kept as full width (keptWidthPatch); none for a drag of
 * its height alone. Its box's height in pixels.
 */
export type BlockBoxSize = { width: number; height: number; block?: number; whole?: boolean; full?: boolean };

/** The kinds of framed block a drag sizes, each with its least size. */
export type ResizedBlockKind = "image" | "video" | "audio" | "pdf" | "embed";

// The least block width and frame height for each kind, and its most
// height.
export const LEAST_WIDTH: Record<ResizedBlockKind, number> = { image: 36, video: 96, audio: 96, pdf: 96, embed: 246 };
const LEAST_HEIGHT: Record<ResizedBlockKind, number> = { image: 36, video: 96, audio: 24, pdf: 96, embed: 96 };
const MOST_HEIGHT = 930;
// A block stands 8px out from its frame either side (a 720 block round a 704
// frame); Leafen's column is 4px wider than its widest frame (708 to 704).
const BLOCK_INSET = 16;
export const COLUMN_INSET = 12;
// A page's sides, 96px either side of its column at full width, which an embed stays inside.
const PAGE_SIDES = 192;

/**
 * A drag's block width: the block — the frame and 8px either side — never
 * under its kind's least, in 48px steps (12px under 144px), rounded to the
 * nearest; within a step of the column's own block (720 for its 704 frame)
 * the column's; past that it goes on past the column (a video 848, a PDF 944
 * wide), an embed too, up to the `widest` block (frameDragShare), which it
 * takes where its step is within a step of it or past it — the step, not the
 * drag: at 1440, widest 963 for an embed, a drag to a 920 block keeps 912
 * and one to 964 takes 963; an image's 1120 keeps 1104, not its widest 1155
 * (its kept block_width), and an embed pointed at a 956 block stands 963.
 * Given as a share of the column, to the 0.000001% so the frame is the
 * step's whole pixels, of the figure drawn `inset` px wider than its frame
 * (a picture's 2px each side, a PDF's sides).
 */
export function steppedFrameWidth(dragged: number, column: number, kind: ResizedBlockKind, inset = kind === "image" ? 4 : 0,
  widest = Infinity) {
  const block = Math.max(dragged, LEAST_WIDTH[kind]);
  const step = block < 144 ? 12 : 48;
  const full = column + COLUMN_INSET;
  const rounded = Math.round(block / step) * step;
  const stepped = Math.abs(block - full) < step ? full
    : block > full && rounded > widest - step ? Math.max(full, widest) : rounded;
  return Math.round(((stepped - BLOCK_INSET + inset) / Math.max(1, column)) * 1e8) / 1e6;
}

/** An embed's kept share of its column, which a drag takes past the column too (frameDragShare). */
export function storedEmbedShare(value: unknown) {
  return typeof value === "number" ? Math.max(1, Math.min(1000, value)) : undefined;
}

// How much narrower than its block a framed block's figure is drawn: its block less 16, a
// picture's and a PDF's 4 wider than its frame (steppedFrameWidth's inset).
const FIGURE_UNDER_BLOCK: Record<ResizedBlockKind, number> = { image: 12, video: 16, audio: 16, pdf: 12, embed: 16 };

/** The share a block kept as full width is drawn at (useKeptFrameShare): the room the page gives it caps it (frameShareStyle). */
export const FULL_SHARE = 1000;

/**
 * A framed block's figure at its kept share: past the column it stands out
 * evenly either side, never wider than its kind's widest drag leaves it on
 * the page as it now is — a share kept on a wider page draws narrower on a
 * narrower one (a max-width: an embed and a picture dragged to their widest
 * at 1440, 963 and 1155, draw 803 and 995 at 1280, the page 995 inside its
 * scroll bar). Where no page is known (--page-room: inside another block, a
 * touch screen's), its column: a picture kept wider than the column it
 * stands in draws as wide as that column (at 768: a 288px block in a 258
 * column, 257.5).
 * One kept as full width (FULL_SHARE) is as wide as its kind's widest drag
 * leaves it on the page, on a phone the page itself (--page-full-room,
 * pageColumn.module.css), in another block or on a wider touch screen its column.
 */
export function frameShareStyle(width: number | undefined, kind: ResizedBlockKind = "image") {
  if (!width) return undefined;
  if (width <= 100) return { width: `${width}%` };
  const under = FIGURE_UNDER_BLOCK[kind];
  // Its block's widest: the page inside its scroll bar, an embed's less the page's sides.
  const most = under + (kind === "embed" ? PAGE_SIDES : 0);
  const fullRoom = kind === "embed" ? "--page-full-embed-room" : "--page-full-room";
  const drawn = width >= FULL_SHARE
    ? `calc(var(${fullRoom}, calc(100% + ${under}px)) - ${under}px)`
    : `min(${width}%, calc(var(--page-room, calc(100% + ${most}px)) - ${most}px))`;
  return { width: drawn, marginInline: `calc((100% - ${drawn}) / 2)` };
}

/**
 * A framed block's figure at its kept share, marked when that is past its
 * column (data-past-column): what stands beside the page's text, the floating
 * outline, makes way for one drawn that far (outlineOverWide.ts).
 */
export function framePastColumn(width: number | undefined) {
  return width !== undefined && width > 100 ? { "data-past-column": "true" } : undefined;
}

/**
 * Whether a framed block stands inside another block — a column, a toggle, a
 * list, a callout — rather than straight under the page: its row's depth.
 */
export function insideAnotherBlock(element: Element) {
  const depth = element.closest("[data-block-id]")?.getAttribute("data-depth");
  return depth !== null && depth !== undefined && depth !== "0";
}

/**
 * The share a drag of a framed block's side handle gives as the pointer goes
 * from `press` to `x`: the block becomes its frame as the
 * drag starts and the pointer's way out (less in), twice it straight under the
 * page, both sides moving, and once inside another block, its other side held
 * — wherever on the handle the press was — then stepped (steppedFrameWidth).
 * For example, under the page a picture pressed 13px in from its frame's
 * edge goes 600 → 464 by 70px in and 464 → 560 by 46px out, 560 → 608 by
 * 22px out; in a 337 column a picture 321 → 272 by 50px in and 272 → 224 by
 * 50px more, set right or centred the same, a video and a PDF across the
 * column 321 → 224 by 60px, then 224 → 176 by 40px, 176 → 272 by 90px out
 * pressed 13px in; in a toggle a video and a PDF 666 → 560 by 100px. Every
 * kind sizes so at any alignment, one set to a side keeping its place there
 * as it narrows or grows (a picture set left 600 → 416 by 80px and set right
 * 368 → 272 by 50px; an embed set left 240 → 816 by 300px out and 720 → 384
 * by 150px in, set right 384 → 288 by 40px and 288 → 480 by 100px out,
 * centred 400 → 288 by 50px; a PDF set left 384 → 240 by 60px, centred
 * 720 → 384 by 150px). A block under the page grows at most to the page's
 * width inside its scroll bar, an embed to that less the page's 96px sides,
 * and never under the column (a centred embed and a picture, the picture set
 * left too, which centres once past the column: at 1440, a 1155 page, 963
 * and 1155; at 1280, a 995 page, 803 and 995); one inside another block no
 * wider than the column it stands in (a video in a 337 column dragged 240px
 * out stands 321 across it). Every kind but an embed is taken to go as the
 * picture. The handle stands in its frame's side (its offset parent).
 * One narrower than the place it stands in is sized from its own width, the
 * place taking what comes of it: a 207px picture at a 464 place's start,
 * dragged 30px out, leaves the place 272 (`from`, the picture).
 */
export function frameDragShare(handle: HTMLElement, figure: HTMLElement, kind: ResizedBlockKind, outward: number, press: number,
  from?: HTMLElement | null) {
  // The box its share is of: a parent that draws no box of its own (display: contents) passes it up.
  let holder = figure.parentElement;
  while (holder && holder.getBoundingClientRect().width === 0) holder = holder.parentElement;
  const shown = figure.getBoundingClientRect();
  const column = Math.max(1, holder?.getBoundingClientRect().width ?? shown.width);
  const frame = (from ?? handle.offsetParent ?? figure).getBoundingClientRect();
  // A picture's and a PDF's figure is 4px wider than its frame once sized, however it stood before (a PDF
  // uploaded in the page 16); the others' is its frame, an embed's picture narrower than its box dragged from
  // its own width (a 100px picture's corner dragged 100px out gives a 288px block, the picture still 100).
  const inset = BLOCK_INSET - FIGURE_UNDER_BLOCK[kind];
  const nested = insideAnotherBlock(figure);
  const page = (figure.closest(".nscroll") ?? figure.closest("main"))?.clientWidth ?? window.innerWidth;
  // Inside another block, no wider than its column's own block: the widest is that block itself.
  const widest = nested ? column + COLUMN_INSET : page - (kind === "embed" ? PAGE_SIDES : 0);
  const grows = nested ? 1 : 2;
  const blockOf = (value: number) => Math.round((value * column) / 100 - inset + BLOCK_INSET);
  return {
    /** The share it stands at as the drag starts: its frame's, a picture at its own size too. */
    start: Math.round(((frame.width + inset) / column) * 1e8) / 1e6,
    at: (x: number) => steppedFrameWidth(frame.width + grows * (x - press) * outward, column, kind, inset, widest),
    /** A share's block in px, the step it came from: the frame and 8px either side. */
    blockOf,
    /** Whether a share is the column's own block, the step a drag snaps to within reach of it (steppedFrameWidth). */
    whole: (value: number) => Math.abs((value * column) / 100 - inset + BLOCK_INSET - (column + COLUMN_INSET)) < 0.5,
    /**
     * Whether a share is the widest a block past its column goes, which
     * is kept as full width, growing with a wider page (block_full_width: a
     * picture, a video and a PDF dragged to 1155 at 1440 draw 1450 at 1720 and
     * an embed's 963 1258, a 912 one staying 912).
     */
    full: (value: number) => widest > column + COLUMN_INSET + 0.5 && blockOf(value) === Math.round(widest),
  };
}

/** A dragged frame's height, between its kind's least and the most a frame takes. */
function steppedFrameHeight(height: number, kind: ResizedBlockKind) {
  return Math.min(MOST_HEIGHT, Math.max(LEAST_HEIGHT[kind], Math.round(height)));
}

// The corner mark: a rounded "┘", drawn mirrored for the left corner, and turned to each corner of a picture's crop
// (ImageCropDialog).
const CORNER = "M 14 0C 12.8955 0 12 0.895447 12 2L 12 12L 2 12C 0.895508 12 0 12.8954 0 14C 0 15.1046 0.895508 16 2 16L 14 16C 15.1045 16 16 15.1046 16 14L 16 2C 16 0.895447 15.1045 0 14 0Z";

export function CornerMark() {
  return <svg viewBox="0 0 16 16" aria-hidden="true"><path fillRule="evenodd" strokeWidth="1.5" d={CORNER} /></svg>;
}

type Grip = "left" | "right" | "cornerLeft" | "cornerRight" | "bottom";

/**
 * Which handles a framed block has: its corners; with "edges" a pill on each
 * side and one at its foot too; side pills alone; its foot's alone; or its
 * corners and its foot's.
 */
type Grips = "corners" | "edges" | "sides" | "foot" | "corners-foot";

/**
 * A framed block's size handle, pressed, ends the writing of the page's
 * text: its caption's or a line's caret goes and the text loses the focus,
 * so a key typed after the drag lands nowhere (a caption written to, its
 * picture's handle dragged, a typed "z" goes nowhere; the focus is then on
 * the page's body with no range).
 */
export function letGoOfTextForResize() {
  const held = document.activeElement;
  if (held instanceof HTMLElement && held !== document.body && (held.isContentEditable || held.matches("input, textarea"))) held.blur();
  window.getSelection()?.removeAllRanges();
}

/**
 * Handles in a framed block's lower corners: dragging one sizes the block's
 * width — both sides at once under the page, its end side alone inside
 * another block (frameDragShare) — and its box's height by the drag, kept as
 * it ends.
 * With "edges" grips, an embed block's, a pill on each side sizes the width
 * alone and one at the foot the height alone; with "sides", a video block's,
 * only the side pills; an uploaded document's embed takes some of them
 * (ManagedEmbedBlock).
 * Inside another block the side pills, and an embed's corners, stand at its
 * end side alone (data-grip-start hides the others there): in a column or a
 * toggle a picture's, a video's and an embed's at their right however
 * aligned; a PDF keeps both corners.
 */
export function BlockCornerHandles({ kind, figureRef, boxRef, fromRef, grips = "corners", onSize, onEnd }: {
  kind: ResizedBlockKind;
  grips?: Grips;
  figureRef: RefObject<HTMLElement | null>;
  /** The box whose height the drag sets. */
  boxRef: RefObject<HTMLElement | null>;
  /** What the drag counts its width from, where narrower than the box (frameDragShare). */
  fromRef?: RefObject<HTMLElement | null>;
  onSize(size: BlockBoxSize): void;
  onEnd(size: BlockBoxSize | null): void;
}) {
  function start(grip: Grip, event: ReactPointerEvent<HTMLButtonElement>) {
    const figure = figureRef.current, box = boxRef.current;
    if (!figure || !box || event.button !== 0) return;
    event.preventDefault();
    event.stopPropagation();
    letGoOfTextForResize();
    // Held by the handle, the drag keeps its moves over a frame's page too.
    event.currentTarget.setPointerCapture?.(event.pointerId);
    const startHeight = box.getBoundingClientRect().height, startY = event.clientY;
    let latest: BlockBoxSize | null = null;
    // "left" and "right" are its start and end grips: turned over where the page reads from the right.
    const outward = (grip === "right" || grip === "cornerRight") !== readsRightToLeft(figure) ? 1 : -1;
    const share = frameDragShare(event.currentTarget, figure, kind, outward, event.clientX, fromRef?.current);
    function sizeAt(x: number, y: number): BlockBoxSize {
      const height = steppedFrameHeight(startHeight + (grip === "left" || grip === "right" ? 0 : y - startY), kind);
      // The foot sizes the height alone, its width kept as it is.
      if (grip === "bottom") return { width: share.start, height };
      const width = share.at(x);
      return { width, height, block: share.blockOf(width), whole: share.whole(width), full: share.full(width) };
    }
    function move(next: PointerEvent) {
      latest = sizeAt(next.clientX, next.clientY);
      onSize(latest);
    }
    // Resizing from the press, at the size it has, so a frame's page under
    // the pointer lets it go even when the first move leaves the handle; a
    // press let go unmoved changes nothing. A picture has no page in it, and
    // one at its own size keeps its place until it moves — an embed's picture
    // narrower than its box too (its handles hug it).
    const hugged = kind === "embed" && (event.currentTarget.offsetParent?.getBoundingClientRect().width ?? Infinity)
      < figure.getBoundingClientRect().width - 1;
    if (kind !== "image" && !hugged) onSize({ width: share.start, height: startHeight, block: share.blockOf(share.start) });
    // A page scrolled by a finger from a block's side leaves the block its size.
    followPress({ moved: move, released: () => onEnd(latest), givenUp: () => onEnd(null) });
  }
  // No tip on a handle, which would cover what is being sized; the name stays for assistive tools,
  // which says the screen's side, not the block's kind — the same handles size a picture, a video,
  // a PDF, an embed and a diagram: the start grip is on the right read from the right.
  const sideName = (side: "left" | "right") => blockItemText((side === "left") !== readsRightToLeft() ? "common.resizeFromLeft" : "common.resizeFromRight");
  const startSide = readsRightToLeft() ? "right" : "left";
  // No handle takes the caret: drawn in an editable block (a diagram's code block), the browser put the caret
  // collapsing a selection at the code's end into its start grip, which the editor read as the code's start.
  return <>
    {grips === "edges" || grips === "sides" ? (["left", "right"] as const).map((side) => (
      <button key={side} type="button" className={`${styles.imageResizeHandle} ${side === "left" ? styles.imageResizeLeft : styles.imageResizeRight}`}
        contentEditable={false} tabIndex={-1} data-edit-control data-edge-handle={side} data-grip-start={side === startSide ? "" : undefined} aria-label={sideName(side)}
        onPointerDown={(event) => start(side, event)} />
    )) : null}
    {grips === "edges" || grips === "foot" || grips === "corners-foot" ? <button type="button" className={styles.bottomHandle} contentEditable={false} tabIndex={-1} data-edit-control
      data-edge-handle="bottom" aria-label={blockItemText("common.resize")} onPointerDown={(event) => start("bottom", event)} /> : null}
    {grips !== "sides" && grips !== "foot" ? (["left", "right"] as const).map((side) => (
      <button key={side} type="button" className={styles.cornerHandle} data-side={side} contentEditable={false} tabIndex={-1} data-edit-control
        data-grip-start={kind === "embed" && side === startSide ? "" : undefined} aria-label={sideName(side)}
        onPointerDown={(event) => start(side === "left" ? "cornerLeft" : "cornerRight", event)}>
        <CornerMark />
      </button>
    )) : null}
  </>;
}

/**
 * A framed block's box is its frame, 8 around; its handle and its chosen wash
 * go by that box, narrower than its column or wider, out past it (its "+" 52
 * before a 400 box's, a 963 embed's and a 1155 picture's alike, the wash
 * over the whole box). A picture at its own size as it came, never sized,
 * keeps the whole row whatever its alignment (a linked 240px or an API's
 * 400px picture washes across the column, set left or right too, the same
 * made narrower or uploaded washes round itself).
 * Its block's --picture-start and --picture-end say where that box stands in
 * from each side in reading order (negative out past it), and --picture-shift
 * how far the handle moves across the screen (framedPast).
 */
export function PictureHandlePlace({ align, hug = true }: { align: unknown; hug?: boolean }) {
  const mark = useRef<HTMLSpanElement>(null);
  useLayoutEffect(() => {
    if (!hug) return undefined;
    let stop = () => {};
    let waiting = 0, tries = 0;
    // The editor puts a block's view in its place after rendering it, so a
    // page opened with the picture in it finds its block a frame or two
    // later (2026-11-12: a reopened page's narrow picture washed the row).
    const attach = () => {
      const frame = mark.current?.parentElement, row = frame?.closest<HTMLElement>("[data-block-id]");
      if (!frame || !row) {
        if (frame && tries++ < 20) waiting = requestAnimationFrame(attach);
        return;
      }
      const clear = () => {
        for (const name of ["--picture-start", "--picture-end", "--picture-shift"]) row.style.removeProperty(name);
      };
      const place = () => {
        const box = frame.getBoundingClientRect(), around = row.getBoundingClientRect();
        // A frame not drawn keeps the block's own place.
        if (!box.width) return clear();
        // Only a frame wider than its block's own words' box stands out past it.
        const out = box.width > around.width - 2 * 8 + 0.5;
        const inset = (value: number) => out ? value : Math.max(0, value);
        const left = inset(box.left - 8 - around.left), right = inset(around.right - box.right - 8);
        const rtl = readsRightToLeft(row), start = rtl ? right : left;
        row.style.setProperty("--picture-start", `${start}px`);
        row.style.setProperty("--picture-end", `${rtl ? left : right}px`);
        row.style.setProperty("--picture-shift", `${rtl ? -start : start}px`);
      };
      place();
      const observer = new ResizeObserver(place);
      observer.observe(frame); observer.observe(row);
      stop = () => { observer.disconnect(); clear(); };
    };
    attach();
    return () => { cancelAnimationFrame(waiting); stop(); };
  }, [align, hug]);
  return <span ref={mark} hidden />;
}
