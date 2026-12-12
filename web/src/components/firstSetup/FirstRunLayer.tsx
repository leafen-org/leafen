import { type ReactNode, type RefObject, useEffect, useRef } from "react";
import { createPortal } from "react-dom";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { useViewEntryFocus } from "@/lib/viewEntryFocus";
import css from "./FirstSetup.module.css";
import { FirstRunOffline } from "./FirstRunOffline";

/**
 * A first run's screen over the whole window as a modal layer of its own
 * (2026-10-28: the app it covered still took Tab, a screen reader and a
 * desktop's accessibility tree, and nothing in it had the focus): the app
 * behind is inert, Tab goes round inside, and focus enters as it opens and
 * again when what it shows changes (`view`) and the focus isn't in it — its
 * first control, which is the field where a view asks for one. Escape does
 * what the step's own way past it does ("나중에", or going on once it is
 * done), as a window's Escape closes it (2026-12-03: Escape did nothing on
 * the address and agents steps); a step with no way past it (the language,
 * the name) takes none. Over it a lost connection says "오프라인" as the top
 * bar does (FirstRunOffline): the bar is under it, and the notice at the
 * window's foot stands under every modal window. While it shows, a change
 * on it — every step of the agents step's moving guide — leaves the page
 * under it as painted, the page area stacking on its own (AppShell.module.css).
 * A fold opened on it shows what it opened (useShowOpenedFolds).
 */
export function FirstRunLayer({ view, data, onEscape, children }: {
  /** What the screen shows: a new one takes the focus in again. */
  view: string;
  /** Its data-* attributes, as the step's screen names itself. */
  data: Record<`data-${string}`, string>;
  /** The step's way past it, which Escape takes. */
  onEscape?: () => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useOverlayLayer(true, { kind: "dialog", ref, onEscape });
  useViewEntryFocus(ref, view);
  useShowOpenedFolds(ref);
  const layer = (
    <div ref={ref} className={css.screenLayer} role="dialog" aria-modal="true" {...data}>
      {children}
      <FirstRunOffline />
    </div>
  );
  return typeof document === "undefined" ? layer : createPortal(layer, document.body);
}

/**
 * A step's window is as tall as the window it stands in: a fold opened near
 * its foot ("다른 방법", "자세히", a token's field) opened below what it
 * shows, under the step's "나중에" standing there, and nothing moved — what
 * it opened was not seen. Once it opens the window scrolls as far as its end
 * shows over that "나중에", its summary kept in sight at the top.
 */
function useShowOpenedFolds(layer: RefObject<HTMLElement | null>) {
  useEffect(() => {
    const root = layer.current;
    if (!root) return undefined;
    let frame = 0;
    // A details' toggle does not bubble; it is caught on its way down.
    const opened = (event: Event) => {
      const fold = event.target;
      if (!(fold instanceof HTMLDetailsElement) || !fold.open) return;
      window.cancelAnimationFrame(frame);
      frame = window.requestAnimationFrame(() => showOpened(fold));
    };
    root.addEventListener("toggle", opened, true);
    return () => {
      window.cancelAnimationFrame(frame);
      root.removeEventListener("toggle", opened, true);
    };
  }, [layer]);
}

function showOpened(fold: HTMLDetailsElement) {
  const scroller = fold.closest("main");
  if (!fold.open || !scroller) return;
  const top = scroller.getBoundingClientRect().top + scroller.clientTop;
  // A "나중에" standing at the window's foot covers its last lines.
  const later = scroller.querySelector<HTMLElement>("[data-first-run-later][data-stuck]");
  const foot = later && !later.contains(fold) ? later.getBoundingClientRect().top : top + scroller.clientHeight;
  const place = fold.getBoundingClientRect();
  const hidden = place.bottom - foot;
  const room = place.top - top - SUMMARY_ROOM;
  if (hidden >= 1 && room > 0) scroller.scrollBy({ top: Math.min(hidden, room) });
}

// What stays above an opened fold's summary as the window scrolls to show it.
const SUMMARY_ROOM = 16;
