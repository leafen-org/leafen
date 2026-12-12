import { useEffect, useRef } from "react";
import { keyCameLast, lastPressedControl } from "./lastPress";
import { besideListOf, SUBMENU_SETTLE_MS } from "./submenuHoverHold";

/**
 * A list beside a row that the pointer opened by resting on the row goes once
 * the pointer has left the row for neither the list nor the menu — out over
 * the page — without having come into the list: the menu stays, its search or
 * its rows keeping the keys, and one Escape then closes it (a block menu's
 * "전환 ›", a page "⋯"'s "테마와 레이아웃 ›" and "알림 받기 ›"; moved into the
 * list first and then onto the page, the list stays and the first Escape
 * closes only it). A list
 * opened by a press on its row
 * or by the keys stays wherever the pointer goes, as before; one the pointer
 * came into stays too. The pointer passing over another row of the menu is
 * that row's to decide (useSubmenuSettledClose, useSubmenuHover).
 *
 * `row` is the open list's row (null while none is open), `list` the list,
 * `keysOpened` whether the keys opened it, `close` closes it at once.
 */
export function useBesideListLeftUnused(row: HTMLElement | null, { list, keysOpened, close }: {
  list: () => Element | null; keysOpened: () => boolean; close: () => void;
}) {
  const latest = useRef({ list, keysOpened, close });
  latest.current = { list, keysOpened, close };
  useEffect(() => {
    if (!row) return undefined;
    const pressed = lastPressedControl();
    if (latest.current.keysOpened() || pressed && row.contains(pressed)) return undefined;
    let used = false, timer: number | undefined;
    const listNow = () => latest.current.list() ?? besideListOf(row);
    const wait = () => { window.clearTimeout(timer); timer = undefined; };
    const over = (event: PointerEvent) => {
      if (used || event.pointerType !== "mouse" || !(event.target instanceof Node)) return;
      // A list not known by its row (none noted, or not drawn yet) is left as it is.
      const target = event.target, menu = row.closest("[data-native-menu], [role=menu]"), list = listNow();
      if (!list) return;
      if (list.contains(target)) { used = true; wait(); return; }
      if (row.contains(target) || menu?.contains(target)) { wait(); return; }
      if (timer !== undefined) return;
      timer = window.setTimeout(() => {
        timer = undefined;
        if (used || keyCameLast() || row.matches(":hover") || listNow()?.matches(":hover")) return;
        latest.current.close();
      }, SUBMENU_SETTLE_MS);
    };
    // A press on its row since makes it the press's.
    const press = (event: PointerEvent) => { if (event.target instanceof Node && row.contains(event.target)) { used = true; wait(); } };
    document.addEventListener("pointerover", over, true);
    document.addEventListener("pointerdown", press, true);
    return () => {
      wait();
      document.removeEventListener("pointerover", over, true);
      document.removeEventListener("pointerdown", press, true);
    };
  }, [row]);
}
