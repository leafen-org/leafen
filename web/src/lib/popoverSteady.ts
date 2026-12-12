import type { PopoverPlacement, PopoverRequest, PopoverSize, PopoverViewport } from "./popoverRequest";

/** What a popover's place was worked out for: its opener, its side and the window. */
function placedFor(request: PopoverRequest, viewport: PopoverViewport) {
  const { top, bottom, left, right } = request.anchor;
  return `${top} ${bottom} ${left} ${right} ${request.placement} ${viewport.width} ${viewport.height}`;
}

/** How long after the person types in it a popover's new size is theirs (a search shortening its list). */
const TYPED_FOR = 300;

/**
 * A popover that holds a part filled in after it shows — a menu's foot that
 * names the last editor or counts the words once they are read
 * (`data-popover-fills-later`) — keeps its rows where they stand once it has
 * held still: grown or shortened while its opener and the window stay as
 * they were, its top stays and its foot goes down, cut to the window's room
 * and scrolling there. Its rows moved under the pointer as the count came:
 * a block menu at the window's foot went up 36px, and a press aimed at
 * 옮기기 landed on 삭제 (2026-12-06, a 30,000-line toggle's words). What the
 * person types in it is placed as before: the block menu, its list
 * shortened by its search, stands again on its handle.
 */
export function popoverSteadiness(root: HTMLElement) {
  let placed = "", typedAt = -Infinity;
  const typed = () => { typedAt = performance.now(); };
  root.addEventListener("input", typed, true);
  return {
    /** A place worked out anew, and what it was for. */
    placed(request: PopoverRequest, viewport: PopoverViewport) { placed = placedFor(request, viewport); },
    /** Where it stays, or null where it is placed anew. */
    hold(request: PopoverRequest, viewport: PopoverViewport, measured: PopoverSize, current: PopoverPlacement | null, still: boolean,
      margin: number): PopoverPlacement | null {
      if (!still || !current || performance.now() - typedAt < TYPED_FOR || placed !== placedFor(request, viewport)
        || !root.querySelector("[data-popover-fills-later]")) return null;
      // Whole where it stands less than a pixel past the margin, as whole
      // pixels slid it there (wholeShift): cut to the room floored, a menu
      // filled in as it stood whole lost its fraction and scrolled by it.
      const room = Math.max(0, viewport.height - margin - current.top);
      const cap = Math.min(request.options.cap ?? Infinity, measured.height < room + 1 ? Infinity : Math.floor(room));
      const kept: PopoverPlacement = { ...current };
      delete kept.maxHeight;
      return cap < measured.height || request.options.cap !== undefined ? { ...kept, maxHeight: cap } : kept;
    },
    stop() { root.removeEventListener("input", typed, true); },
  };
}
