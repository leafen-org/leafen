import { useEffect, useRef, type RefObject } from "react";

// What in the menu a press goes to itself: a row, a field or another control.
const PRESSED_PART = '[data-key], [role^="menuitem"], [role="option"], input, textarea, select, button, a[href], [contenteditable="true"]';

/**
 * A press on the menu a list beside a row opened from, on none of its rows
 * or fields — a section's head, the room between its rows, its foot — lets
 * the list go and gives the focus back as the pointer moving on to another
 * row does (useSubmenuOtherRowTakes: to `focusBack`, or to the row, which
 * hands it to the menu's owner), so the keys still go to the menu, as
 * Notion's block menu (seen 2026-12-06 in Chrome at 1440, in two tabs at
 * different times, judged after the press by ↓: "전환 ›" open, its head
 * "텍스트" pressed — the list went, the menu's search took the focus with
 * its ring and ↓ lit "색"). The press itself takes no focus: on a part that
 * takes none it dropped the focus from the list onto the page, the list and
 * the menu staying open with no key reaching them.
 */
export function useSubmenuMenuRoomPress(open: boolean, { parentMenuRef, submenuRef, triggerRef, focusBack, close }: {
  parentMenuRef: RefObject<HTMLElement | null>; submenuRef: RefObject<HTMLElement | null>; triggerRef: RefObject<HTMLElement | null>;
  focusBack?: () => void; close(): void;
}) {
  const ways = useRef({ focusBack, close });
  ways.current = { focusBack, close };
  useEffect(() => {
    if (!open) return undefined;
    const down = (event: MouseEvent) => {
      const menu = parentMenuRef.current, target = event.target;
      if (event.button !== 0 || !menu || !(target instanceof Element) || !menu.contains(target)
        || submenuRef.current?.contains(target) || target.closest(PRESSED_PART)) return;
      event.preventDefault();
      ways.current.close();
      if (ways.current.focusBack) ways.current.focusBack(); else triggerRef.current?.focus({ preventScroll: true });
    };
    document.addEventListener("mousedown", down, true);
    return () => document.removeEventListener("mousedown", down, true);
  }, [open, parentMenuRef, submenuRef, triggerRef]);
}
