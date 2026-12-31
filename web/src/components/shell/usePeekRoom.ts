import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type RefObject } from "react";
import { afterNextPaint } from "@/lib/afterPress";
import { SIDE_PEEK_CLOSE_EASING, SIDE_PEEK_CLOSE_MS, SIDE_PEEK_OPEN_EASING, SIDE_PEEK_OPEN_MS, SIDE_PEEK_SWITCH_MS, lessMotion, takePeekSwitch } from "@/lib/sidePeekMotion";
import { SIDE_ROW_PEEK_LAYOUT_EVENT, sideRowPeekLayoutFromEvent } from "@/lib/sideRowPeekLayout";
import { tellPageBarUnderPeek } from "./pageBarUnderPeek";
import { tellPeekRoomMotion } from "./peekRoomMotion";
import { holdsMoreElementsThan } from "@/lib/elementCount";

/** A side peek's place as the page is told it: whether one is open and how wide. */
export type PeekPlace = { open: boolean; width?: number };

// Elements in the page above which laying it out again outlasts a frame
// (2026-11-13: 85–130 ms a frame for a page of 38,000 elements).
const LARGE_PAGE_ELEMENTS = 6_000;
const SIDE_PEEK_ROOM = "side-peek-room";

// The parts whose styles follow that room carry its mark themselves (takesPeekRoom).
const roomParts = new Set<Element>();

function markRoom(open: boolean) {
  const root = document.documentElement;
  if (open) root.dataset.sideRowPeekRoom = "true";
  else delete root.dataset.sideRowPeekRoom;
  for (const part of roomParts) markRoomPart(part, open);
}

function markRoomPart(part: Element, open: boolean) {
  if (open) part.setAttribute("data-side-row-peek-room", "true");
  else part.removeAttribute("data-side-row-peek-room");
}

/**
 * A part laid out by the room the page gives a side peek — a page's scroll
 * and its column of blocks, a row's page opened whole — which carries the
 * document's mark of it (data-side-row-peek-room) from now on, for its styles
 * (PageView.module.css, pageColumn.module.css). Asked of the document's
 * root, every element of the page was gone through for those parts as a side
 * peek opened and closed, some 25 ms on a page of 30,000 lines at CPU ×2.
 */
export function takesPeekRoom(part: Element) {
  roomParts.add(part);
  markRoomPart(part, document.documentElement.dataset.sideRowPeekRoom === "true");
  return () => {
    roomParts.delete(part);
    markRoomPart(part, false);
  };
}

/** The side peek beside the page now, as it tells its place (sideRowPeekLayout.ts). */
export function useSidePeekBeside(): PeekPlace {
  const [peek, setPeek] = useState<PeekPlace>({ open: false });
  useLayoutEffect(() => {
    function onSideRowPeekLayout(event: Event) {
      const { open, width } = sideRowPeekLayoutFromEvent(event);
      setPeek((current) => current.open === open && current.width === width ? current : { open, width });
    }
    window.addEventListener(SIDE_ROW_PEEK_LAYOUT_EVENT, onSideRowPeekLayout);
    return () => window.removeEventListener(SIDE_ROW_PEEK_LAYOUT_EVENT, onSideRowPeekLayout);
  }, []);
  return peek;
}

/** What a page area giving a side peek its room carries (pageArea.module.css): its mark, and the peek's own width once known. */
export function peekRoomGiven(room: PeekPlace, phone: boolean) {
  const open = room.open && !phone;
  const style: CSSProperties | undefined = open && room.width ? { marginInlineEnd: `min(${room.width}px, 100vw)` } : undefined;
  return { mark: open ? "true" as const : undefined, style };
}

function roomOf(peek: PeekPlace) {
  return peek.open ? `${Math.min(peek.width ?? 564, window.innerWidth)}px` : "0px";
}

/**
 * The room the page area (AppShell's, PublicPageArea's) gives the side peek
 * beside it: the peek's place, or the place the page still keeps while a
 * large page waits.
 *
 * A page gives that room as the peek slides in and takes it back as it
 * slides out or opens whole, in the same frames quicker as the peek turns to the
 * center or back (sidePeekMotion.ts); a width dragged follows at once.
 *
 * A large page is laid out anew once instead. Each frame of that motion laid
 * all of it out again and its tables measured and wrote again after it,
 * 85–130 ms a frame for a page of 38,000 elements, so the
 * peek's slide showed two frames and the page jumped. The peek slides in over
 * it and the page makes its room once the peek is in; it takes the room back
 * as soon as the press that closed or turned the peek is drawn, the peek
 * sliding out over it.
 */
export function usePeekRoom(mainRef: RefObject<HTMLElement | null>, peek: PeekPlace, phone: boolean): PeekPlace {
  // The room a large page keeps meanwhile; none when it follows the peek.
  const [kept, setKept] = useState<PeekPlace | null>(null);
  // The peek as last drawn here, and whether its opening or closing found a
  // large page: decided in the render that brings it, so such a page is
  // never drawn giving the room and taking it back in the same press — each
  // gave the page's shell, main, scroll and column marks and styles that the
  // browser worked out again for all of the page, some 85 ms at CPU ×2 in the
  // press that opened a side peek beside a page of 30,000 lines.
  const [seen, setSeen] = useState({ peek, large: false });
  let keeps = kept;
  if (seen.peek !== peek) {
    const large = seen.peek.open !== peek.open && !phone && holdsMoreElementsThan(mainRef.current, LARGE_PAGE_ELEMENTS);
    setSeen({ peek, large });
    if (large) {
      keeps = kept ?? seen.peek;
      setKept(keeps);
    }
  }
  const room = keeps ?? peek;
  const before = useRef(peek);
  const waiting = useRef<(() => void) | null>(null);
  // The motion giving that room, which one turning it back starts from: kept
  // here, as asking the page for its motions worked out its styles first,
  // some 35 ms in the press that opened a peek.
  const motion = useRef<Animation | null>(null);
  useLayoutEffect(() => {
    const was = before.current;
    before.current = peek;
    const main = mainRef.current;
    if (!main || was.open === peek.open || phone) return;
    const switched = takePeekSwitch();
    if (seen.large) {
      // The room it keeps meanwhile was kept as the peek changed (`seen`).
      waiting.current?.();
      // The peek starts sliding in the frame after its own (DatabaseRowPage's `entered`).
      const slidesIn = peek.open && !switched && !lessMotion();
      let timer: ReturnType<typeof setTimeout> | undefined;
      const letGo = () => {
        waiting.current = null;
        setKept(null);
      };
      const callOff = afterNextPaint(() => {
        if (slidesIn) timer = setTimeout(letGo, SIDE_PEEK_OPEN_MS);
        else letGo();
      });
      waiting.current = () => {
        callOff();
        clearTimeout(timer);
      };
      return;
    }
    if (lessMotion()) return;
    const moving = motion.current?.playState === "running" ? motion.current : null;
    const from = moving ? getComputedStyle(main).marginInlineEnd : roomOf(was);
    moving?.cancel();
    motion.current = main.animate([{ marginInlineEnd: from }, { marginInlineEnd: roomOf(peek) }], switched
      ? { id: SIDE_PEEK_ROOM, duration: SIDE_PEEK_SWITCH_MS, easing: SIDE_PEEK_CLOSE_EASING }
      : peek.open ? { id: SIDE_PEEK_ROOM, duration: SIDE_PEEK_OPEN_MS, easing: SIDE_PEEK_OPEN_EASING }
        : { id: SIDE_PEEK_ROOM, duration: SIDE_PEEK_CLOSE_MS, easing: SIDE_PEEK_CLOSE_EASING });
    tellPeekRoomMotion(motion.current, { from: parseFloat(from) || 0, to: parseFloat(roomOf(peek)) || 0 });
    // `seen` changes with `peek`, in the same render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mainRef, peek, phone]);
  // The page keeps its own column (PageView.module.css) while it gives the
  // room and until a peek closing has slid out: let go as the
  // page started widening, its text was laid out again into the room still
  // taken for some frames and the blocks above the one read grew by hundreds
  // of pixels.
  // The document's root says so, and the parts that follow it (takesPeekRoom),
  // as a page laid over the main column outside the shell (a row page open
  // whole) gives a docked panel's room to the peek too
  // (DatabaseRowProperties.module.css); a phone gives none.
  useLayoutEffect(() => {
    if (!mainRef.current) return undefined;
    if (room.open && !phone) {
      markRoom(true);
      return undefined;
    }
    const going = motion.current?.playState === "running" ? motion.current : null;
    if (!going || phone) {
      markRoom(false);
      return undefined;
    }
    let live = true;
    const letGo = () => { if (live) markRoom(false); };
    going.finished.then(letGo, letGo);
    return () => { live = false; };
  }, [mainRef, phone, room.open]);
  // The page's bar lies under the peek with the room given, as the page area says (data-side-row-peek-open).
  useLayoutEffect(() => tellPageBarUnderPeek(room.open && !phone), [phone, room.open]);
  useEffect(() => () => {
    waiting.current?.();
    markRoom(false);
    tellPageBarUnderPeek(false);
  }, []);
  return room;
}
