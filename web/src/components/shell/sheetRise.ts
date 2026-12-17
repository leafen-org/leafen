import { useLayoutEffect, type RefObject } from "react";
import { appleTouchDevice } from "@/lib/iosViewport";
import { softKeyboardShown } from "@/lib/softKeyboard";

/**
 * A whole sheet's rise from the screen's foot, growing from no height
 * (PhoneSheet.module.css riseWhole). A field of it focused as it opens is at
 * the foot of the screen meanwhile, under the keyboard to an iPhone, whose
 * Safari slid the window up by the keyboard's height to show it: risen, the
 * sheet stood that far over the screen's top, its field out of sight (the
 * link sheet's, nine openings in ten on an iPhone 17 at 402). So the rise
 * begins only once what opened with the sheet has taken the focus, in the
 * place where it will stand — after the commit that opens the sheet, before
 * it is drawn — and where Safari slides the window all the same, the window
 * goes back (holdWindow).
 */
export function useSheetRise(body: RefObject<HTMLDivElement | null>, rises: boolean) {
  useLayoutEffect(() => {
    const sheet = body.current?.parentElement;
    if (!rises || !sheet) return undefined;
    let open = true;
    const letGo = appleTouchDevice() ? holdWindow(sheet) : undefined;
    queueMicrotask(() => { if (open) sheet.dataset.rises = "true"; });
    return () => {
      open = false;
      letGo?.();
    };
    // Once, as it opens: a sheet that turns into a window or back doesn't rise again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
}

/**
 * Keeps the window at its top while a sheet opens: scrolled, with the focus in
 * the sheet, it goes back at once where the focused field shows over the
 * keyboard with the sheet risen — known once the keyboard is up, so a scroll
 * that comes before it waits for it. One too low for that is left as the
 * browser shows it, as any field in a sheet is (phoneWindowHold.ts), and so is
 * a page zoomed in and everything from the person's first touch on.
 */
function holdWindow(sheet: HTMLElement): () => void {
  const viewport = window.visualViewport;
  if (!viewport) return () => {};
  // Not risen yet, the sheet stands where it will.
  const risenTop = sheet.getBoundingClientRect().top + window.scrollY;
  const putBack = () => {
    const field = document.activeElement;
    if (window.scrollY === 0 || viewport.scale > 1.01 || !field || field === sheet || !sheet.contains(field) || !softKeyboardShown()) return;
    const foot = risenTop + field.getBoundingClientRect().bottom - sheet.getBoundingClientRect().top;
    if (foot <= viewport.height) window.scrollTo(window.scrollX, 0);
  };
  const letGo = () => {
    window.removeEventListener("scroll", putBack);
    viewport.removeEventListener("scroll", putBack);
    viewport.removeEventListener("resize", putBack);
    window.removeEventListener("touchstart", letGo, true);
  };
  window.addEventListener("scroll", putBack, { passive: true });
  viewport.addEventListener("scroll", putBack);
  viewport.addEventListener("resize", putBack);
  window.addEventListener("touchstart", letGo, { capture: true, passive: true });
  return letGo;
}
