import { pressNotAsKey } from "@/lib/lastPress";
import { topLayerTakesEscape } from "@/lib/overlayLayer";
import { phoneSheetOpen } from "./PhoneSheet";

/**
 * Android's back in the app, which asks the page before it goes back a page
 * or leaves the app (MainActivity, LeafenBack.java): what is open over the
 * page goes first, as in Notion's Android app, whose web client takes the
 * system back as a key of its own (read in that client, 2026-12-06) — a
 * window, menu, popup or sheet takes it as it takes Escape, and with none
 * of them open the phone's drawer closes on it, as a tap beside it does;
 * only with nothing open does back go on to the page before or out of the
 * app. Answers whether something here took it.
 */
export function deviceBack(): boolean {
  if (topLayerTakesEscape() || phoneSheetOpen()) {
    // The same Escape a key would press, from where the focus is: each layer
    // and sheet answers it as its own (overlayLayer.ts, PhoneSheet.tsx). Back
    // is no key typed, though: the focus goes back as after the last tap.
    const at = document.activeElement instanceof HTMLElement ? document.activeElement : document.body;
    pressNotAsKey(() => at.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", keyCode: 27, bubbles: true, cancelable: true, composed: true })));
    return true;
  }
  const close = closers.pop();
  close?.();
  return close !== undefined;
}

// What back closes when nothing is open over it, the last opened first: the
// phone's drawer while it is open (usePhoneDrawerShut). One back takes one.
const closers: Array<() => void> = [];

/** Back closes this until the returned release (or until it has once). */
export function closeOnDeviceBack(close: () => void) {
  const entry = () => close();
  closers.push(entry);
  return () => {
    const at = closers.indexOf(entry);
    if (at >= 0) closers.splice(at, 1);
  };
}

declare global {
  interface Window {
    /** Asked by the Android app at each system back (LeafenBack.java). */
    leafenDeviceBack?: () => boolean;
  }
}
if (typeof window !== "undefined") window.leafenDeviceBack = deviceBack;
