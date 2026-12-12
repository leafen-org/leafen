import { useEffect, useRef, type RefObject } from "react";
import { layerOpenOver } from "@/lib/overlayLayer";
import { imeComposing } from "@/lib/fieldKeyBoundary";

/**
 * A row's page: the window reading a value's threads stays open as its
 * property list is pressed — a value, its own line's too, or a property's
 * name — and what the press opens opens over it. A value's picker opened so
 * — a choice's, a date's — takes the window with it as Escape or a press
 * beside both closes it; chosen from, it stays, as it does as a text's box
 * is left by Escape or a property's menu is closed.
 *
 * `keeps` tells the window's outside press whether the press went on into
 * the list, the window staying.
 */
export function useThreadStaysForList(panelRef: RefObject<HTMLElement | null>, list: (() => Element | null) | undefined, open: boolean,
  onClose: () => void) {
  // The last press went on into the list.
  const pressedList = useRef(false);
  // The last press was on a value, whose picker may stand over the window.
  const pressedValue = useRef(false);
  const close = useRef(onClose); close.current = onClose;
  const listNow = useRef(list); listNow.current = list;
  const staying = Boolean(list) && open;
  useEffect(() => {
    if (!staying) return undefined;
    const pickerOver = () => {
      const panel = panelRef.current;
      return Boolean(panel?.isConnected && pressedValue.current && layerOpenOver(panel));
    };
    // Before the layers hear it: a capture on the window runs before theirs on the document.
    const press = (event: PointerEvent) => {
      const panel = panelRef.current, target = event.target;
      pressedList.current = false;
      if (event.button > 0 || !panel || !(target instanceof Element) || panel.contains(target)) {
        if (target instanceof Element && panel?.contains(target)) pressedValue.current = false;
        return;
      }
      // A line's "💬 N" opens its own discussion in its place, or closes this one, as before.
      if (listNow.current?.()?.contains(target) && !target.closest("[data-row-property-comments-chip]")) {
        pressedList.current = true;
        pressedValue.current = Boolean(target.closest("[data-row-property-value]"));
        return;
      }
      // Beside both the value's picker and the window: in no layer over the one it is in.
      if (pickerOver() && layerOpenOver(target)) queueMicrotask(() => close.current());
    };
    const key = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || imeComposing(event) || !pickerOver()) return;
      queueMicrotask(() => close.current());
    };
    window.addEventListener("pointerdown", press, true);
    window.addEventListener("keydown", key, true);
    return () => {
      window.removeEventListener("pointerdown", press, true);
      window.removeEventListener("keydown", key, true);
    };
  }, [panelRef, staying]);
  return { keeps: () => pressedList.current };
}
