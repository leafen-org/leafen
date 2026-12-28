import { useLayoutEffect, useState, useSyncExternalStore, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { usePathname } from "@/lib/router";
import { placePhoneFoot } from "@/lib/phoneToolsRoom";
import { softKeyboardShown } from "@/lib/softKeyboard";
import { watchWholeWindow, wholeWindowTaken } from "@/lib/wholeWindowScreen";
import styles from "./PhoneFoot.module.css";
import { pagesPageAt } from "@/lib/pagesAddressSpace.mjs";

/**
 * A phone's foot on its inbox and its pages:
 * two round 48 buttons, search
 * and a new page, 16 from each side and 4 over the window's foot; a guest's is search
 * alone, a pill across it. The inbox holds it over its
 * list's end (`inbox`); a page has it over the page (`page`). The toasts
 * stand over it while it stands (phoneToolsRoom.ts).
 */
export function PhoneFoot({ place, children }: { place: "inbox" | "page"; children: ReactNode }) {
  const [foot, setFoot] = useState<HTMLDivElement | null>(null);
  useLayoutEffect(() => {
    if (!foot) return undefined;
    placePhoneFoot(foot, true);
    return () => placePhoneFoot(foot, false);
  }, [foot]);
  // The foot marks the root while it stands, so the page's scroll keeps its
  // room (PhoneFoot.module.css), and a card in the window's corner stands over it (cornerCardPlace.css).
  useLayoutEffect(() => {
    const root = document.documentElement, mark = `data-phone-${place}-foot`;
    root.setAttribute(mark, "");
    return () => root.removeAttribute(mark);
  }, [place]);
  return <div ref={setFoot} className={styles.foot} data-phone-foot={place} data-inbox-phone-foot={place === "inbox" ? "" : undefined}>{children}</div>;
}

/**
 * Whether a field takes typing now: a page's text, a title, an input; not a
 * table cell whose keyboard its strip put away, its box kept open
 * (data-keyboard-away, CellPhoneStrip), as the app's foot came back then.
 * Or the keyboard is still up: a press on a button over it — a comment's
 * send — takes the focus from the field as the finger comes down, and the
 * foot coming back then stood under that finger, its new page taking the
 * press from the send (2026-11-29 in Android Chrome: the reply unsent, the
 * keyboard put away). The foot comes back as the keyboard goes, as the app's
 * does.
 */
function editingNow() {
  const active = typeof document === "undefined" ? null : document.activeElement;
  return active instanceof HTMLElement && (active.isContentEditable || active.matches("input, textarea, select"))
    && !active.hasAttribute("data-keyboard-away") || typeof window !== "undefined" && softKeyboardShown();
}
// The keyboard going or coming resizes what shows: a field's keyboard put away is heard so.
function watchFocus(changed: () => void) {
  document.addEventListener("focusin", changed);
  document.addEventListener("focusout", changed);
  window.visualViewport?.addEventListener("resize", changed);
  return () => {
    document.removeEventListener("focusin", changed); document.removeEventListener("focusout", changed);
    window.visualViewport?.removeEventListener("resize", changed);
  };
}

/**
 * A page's foot on a phone, while nothing is being typed: the app's goes as a
 * line is edited, its caret tools standing on the keyboard instead, and
 * comes back as the keyboard goes (keyboardDownEndsEditing.ts), as seen on a
 * phone (2026-11-21, twice). Over the page, not in it: it scrolls with nothing.
 * A screen that takes the whole window — a page not theirs to open, or gone —
 * has none.
 */
export function PhonePageFoot({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const editing = useSyncExternalStore(watchFocus, editingNow, () => false);
  const taken = useSyncExternalStore(watchWholeWindow, wholeWindowTaken, () => false);
  if (pagesPageAt(pathname) === null || editing || taken) return null;
  return createPortal(<PhoneFoot place="page">{children}</PhoneFoot>, document.body);
}
