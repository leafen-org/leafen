import { onPeekRoomMotion } from "../shell/peekRoomMotion";
import { docMarginRoom } from "../comments/marginDiscussionLayout";

/**
 * A motion's glide: the page's width as it starts and ends, the text's start
 * without its discussions' shift then and the shift as it starts and ends,
 * and where it stands now (`at`).
 */
type Glide = { motion: Animation; from: number; to: number; base: number; shiftFrom: number; shiftTo: number; at: number };

/**
 * Where a page's text stands as a side peek's room moves beside it — the
 * peek opening, closing or turning between the centre and the side
 * (usePeekRoom), on a page with discussions beside its text or kept for
 * want of room: at the press the text stands where it
 * settles without its discussions, moved by as much as the discussions move
 * it now, and with the page's width that move goes, in step, to the one the
 * settled room gives them. At 1440, opening from 59: −63 at once, then 81,
 * 90 and 102 as the page narrowed from 1170 to 480; closing from 102: 231 at
 * once, the page's middle, then down by a quarter of each pixel the page
 * widened, to 59. At 1800 the text stands at its settled place from the
 * press, its discussions moving it none. Taken from each frame's width
 * instead, it went from 66 to 40 and then 102, and closing from 102 to 231
 * and then 66. A page with none to show keeps following the page's middle.
 * The text is let go once the motion has ended and its discussions show as
 * the settled room says (MarginDiscussions measures a frame or two after),
 * with the page's width it is placed by told again (`measure`,
 * usePageColumn's --page-width). For the motion its document keeps the
 * start it had in the page's layout and is moved by `translate`, which lays
 * nothing out again: moved by its start each frame, the page laid out its
 * blocks and tables anew each time (some 90 ms a frame on the NAS condition,
 * CPU ×2). Gives what follows each width the page passes through
 * (usePageColumn's measures), and what stops it.
 */
export function glideDocStartWithPeekRoom(doc: HTMLElement, measure: () => void) {
  let glide: Glide | null = null;
  // The start the document keeps in the page's layout for the glide, and which way its inline start runs.
  let kept = 0;
  let inline: 1 | -1 = 1;
  const place = (start: number) => {
    if (glide) glide.at = start;
    doc.style.setProperty("translate", `${Math.round((start - kept) * inline * 10) / 10}px`);
  };
  const letGo = () => {
    glide = null;
    measure();
    doc.style.removeProperty("translate");
    doc.style.removeProperty("margin-inline-start");
  };
  const stop = onPeekRoomMotion((motion, room) => {
    const page = doc.parentElement;
    const column = parseFloat(getComputedStyle(doc).maxWidth);
    // A full-width page's text stands at its start, its discussions taking its end.
    if (!page || !Number.isFinite(column) || !(glide || hasMarginDiscussions(doc))) return;
    const from = page.clientWidth;
    const to = Math.max(0, from - (room.to - room.from));
    // Read as the motion starts, before its first frame: where the text stands now.
    let now = glide?.at;
    if (now === undefined) {
      const style = getComputedStyle(doc);
      now = parseFloat(style.marginInlineStart) || 0;
      kept = now;
      inline = style.direction === "rtl" ? -1 : 1;
      doc.style.setProperty("margin-inline-start", `${kept}px`);
    }
    const shown = glide !== null || doc.dataset.marginDiscussions === "true";
    const shiftTo = docMarginRoom(doc, page, to).fits ? discussedStart(doc, to) - plainStart(column, to) : 0;
    glide = { motion, from, to, base: plainStart(column, to), shiftFrom: shown ? now - plainStart(column, from) : 0, shiftTo, at: now };
    place(glide.base + glide.shiftFrom);
    const end = () => { if (glide?.motion === motion) settle(motion); };
    motion.finished.then(end, end);
  });
  // Lets go once the discussions show as the settled room says they will.
  function settle(motion: Animation) {
    const page = doc.parentElement;
    const shown = () => doc.dataset.marginDiscussions === "true";
    const will = page && hasMarginDiscussions(doc) ? docMarginRoom(doc, page).fits : shown();
    if (will === shown()) {
      letGo();
      return;
    }
    const done = () => {
      watch.disconnect();
      window.clearTimeout(timer);
      if (glide?.motion === motion) letGo();
    };
    const watch = new MutationObserver(() => { if (shown() === will) done(); });
    watch.observe(doc, { attributes: true, attributeFilter: ["data-margin-discussions"] });
    // However they end, the text is let go.
    const timer = window.setTimeout(done, SETTLE_WAIT_MS);
  }
  return {
    /** Where the text stands as the page is `width` wide during the motion: what writes it, or none. */
    follow(width: number): (() => void) | null {
      const now = glide;
      if (!now) return null;
      const span = now.from - now.to;
      const progress = span === 0 ? 1 : Math.min(1, Math.max(0, (now.from - width) / span));
      return () => { if (glide === now) place(now.base + now.shiftFrom + (now.shiftTo - now.shiftFrom) * progress); };
    },
    stop() {
      stop();
      if (glide) {
        doc.style.removeProperty("translate");
        doc.style.removeProperty("margin-inline-start");
      }
      glide = null;
    },
  };
}

// How long the text waits for its discussions to come or go once the room has settled.
const SETTLE_WAIT_MS = 1000;

/** Where a page's document starts in a page this wide without discussions beside it: in its middle, or at its start (PageView .doc). */
function plainStart(column: number, width: number) {
  return Math.max(0, (width - column) / 2);
}

/**
 * Where a page's document starts in a page this wide with its discussions
 * beside it, as its stylesheet works it out (--doc-start,
 * pageColumn.module.css): read from a copy of it laid out nowhere.
 */
function discussedStart(doc: HTMLElement, width: number) {
  const copy = doc.cloneNode(false) as HTMLElement;
  copy.dataset.marginDiscussions = "true";
  copy.style.removeProperty("margin-inline-start");
  copy.style.removeProperty("translate");
  copy.style.setProperty("--page-width", `${width}px`);
  copy.style.display = "none";
  doc.after(copy);
  const start = parseFloat(getComputedStyle(copy).marginInlineStart) || 0;
  copy.remove();
  return start;
}

/**
 * Whether the page shows discussions beside its text, or has some to show
 * there: their column shown, the page told a render later, or kept for want
 * of room (MarginDiscussions).
 */
function hasMarginDiscussions(doc: HTMLElement) {
  return doc.dataset.marginDiscussions === "true"
    || Boolean(doc.querySelector(":scope > :is([data-margin-discussions], [data-margin-discussions-waiting])"));
}
