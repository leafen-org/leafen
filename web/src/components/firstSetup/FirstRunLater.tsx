import { type ReactNode, type RefObject, useLayoutEffect, useRef } from "react";
import css from "./FirstSetup.module.css";

/**
 * A first run step's small "나중에" with what skipping costs under it, at the
 * step's end — the agents step and the outside-address step alike. On the
 * first run's window it also stays at the window's foot while the step's end
 * is out of sight: under their moving examples both stood below the fold of
 * a 1440×723 window, and the way past a step is to be seen
 * without scrolling. Standing there it draws a hairline over the step that
 * goes on under it, so the window shows it scrolls where its scroll bar
 * shows only while scrolled (the desktop app's WebKit, a Mac's trackpad).
 * Where the step is drawn elsewhere (`screen` false:
 * Settings' dialog shows the address step), it is the caller's own block
 * (`className`), where it stands.
 */
export function FirstRunLater({ screen = true, className, children }: {
  /** On the first run's window. */
  screen?: boolean;
  /** The block's class where it is not on the first run's window. */
  className?: string;
  children: ReactNode;
}) {
  const block = useRef<HTMLDivElement>(null);
  useStandingAtFoot(block, screen);
  if (!screen) return <div className={className}>{children}</div>;
  return (
    <div ref={block} className={css.screenLater} data-first-run-later>
      <div className={css.laterFoot}>{children}</div>
    </div>
  );
}

/**
 * Marks the block `data-stuck` while it stands at its window's foot over
 * the step, every engine alike: while its own place — the end of the step
 * it closes, its parent — lies below what the window shows. Looked at again
 * as the window scrolls and as the window or the step changes size (a fold
 * opened, the example's words wrapping anew).
 */
function useStandingAtFoot(block: RefObject<HTMLDivElement | null>, screen: boolean) {
  useLayoutEffect(() => {
    const later = block.current;
    const step = later?.parentElement;
    const scroller = later?.closest("main");
    if (!screen || !later || !step || !scroller) return undefined;
    let frame = 0;
    const look = () => {
      frame = 0;
      const end = step.getBoundingClientRect().bottom - (Number.parseFloat(getComputedStyle(step).paddingBlockEnd) || 0);
      const foot = scroller.getBoundingClientRect().top + scroller.clientTop + scroller.clientHeight;
      later.toggleAttribute("data-stuck", end - foot >= 1);
    };
    const soon = () => { if (!frame) frame = window.requestAnimationFrame(look); };
    look();
    scroller.addEventListener("scroll", soon, { passive: true });
    const watch = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(soon);
    watch?.observe(scroller);
    watch?.observe(step);
    return () => {
      window.cancelAnimationFrame(frame);
      scroller.removeEventListener("scroll", soon);
      watch?.disconnect();
    };
  }, [block, screen]);
}
