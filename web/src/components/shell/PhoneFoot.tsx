import { useLayoutEffect, useSyncExternalStore, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { usePathname } from "@/lib/router";
import { softKeyboardShown } from "@/lib/softKeyboard";
import styles from "./PhoneFoot.module.css";

/**
 * A phone's foot, as the Notion Android app's on its inbox and its pages
 * (measured 2026-11-21 on the A90 at 411, light): two round 48 buttons, search
 * and a new page, 16 from each side and 4 over the window's foot; the app's
 * "AI에게 질문하기" bar between them is left out; a guest's is search
 * alone, a pill across it (seen 2026-12-02). The inbox holds it over its
 * list's end (`inbox`); a page has it over the page (`page`).
 */
export function PhoneFoot({ place, children }: { place: "inbox" | "page"; children: ReactNode }) {
  // A page's foot marks the root while it stands, so the page's scroll keeps
  // its room (PhoneFoot.module.css).
  useLayoutEffect(() => {
    if (place !== "page") return undefined;
    const root = document.documentElement;
    root.setAttribute("data-phone-page-foot", "");
    return () => root.removeAttribute("data-phone-page-foot");
  }, [place]);
  return <div className={styles.foot} data-phone-foot={place} data-inbox-phone-foot={place === "inbox" ? "" : undefined}>{children}</div>;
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
 */
export function PhonePageFoot({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const editing = useSyncExternalStore(watchFocus, editingNow, () => false);
  if (!pathname.startsWith("/p/") || editing) return null;
  return createPortal(<PhoneFoot place="page">{children}</PhoneFoot>, document.body);
}
