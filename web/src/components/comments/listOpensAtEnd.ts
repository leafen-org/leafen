import { useEffect, useRef, type RefObject } from "react";

// How many frames the list stays at its end while what it shows settles (its files' boxes, folded replies), about a
// quarter of a second; a wheel, a press or a key in it lets go at once.
const SETTLE_FRAMES = 15;

/**
 * "모든 토론" docked beside the page lists its threads oldest first and opens at
 * the end of the list, the newest in view, once they are read: as a chat's
 * list does, what was said last is what is read first. Opened at one thread
 * (an address, a notice), it opens there instead (CommentsPanel).
 */
export function useListOpensAtEnd(listRef: RefObject<HTMLElement | null>, opens: boolean, ready: boolean) {
  const done = useRef(false);
  useEffect(() => {
    const list = listRef.current;
    if (!opens || !ready || done.current || !list) return undefined;
    done.current = true;
    let frames = 0, frame = 0, held = false;
    const end = () => {
      if (held) return;
      list.scrollTop = list.scrollHeight;
      if (++frames < SETTLE_FRAMES) frame = window.requestAnimationFrame(end);
    };
    const hold = () => { held = true; window.cancelAnimationFrame(frame); };
    list.addEventListener("wheel", hold, { passive: true });
    list.addEventListener("pointerdown", hold);
    list.addEventListener("keydown", hold);
    end();
    return () => {
      window.cancelAnimationFrame(frame);
      list.removeEventListener("wheel", hold);
      list.removeEventListener("pointerdown", hold);
      list.removeEventListener("keydown", hold);
    };
  }, [listRef, opens, ready]);
}
