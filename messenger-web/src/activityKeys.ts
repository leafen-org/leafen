// The activity's keys: ↓ ↑ go through its items, → or Enter open the one gone
// to beside the list and go on to its message there, ← comes back to the list
// from it and Esc closes
// it (⌘. too — useShortcuts.ts); ⌥↓ ⌥↑ open the next or the one before, with ⇧
// the next unread one; U marks one read or unread, C clears it, A adds it to
// the to-dos, M sets a reminder on it, S puts a reminder off, F forwards its
// message, X picks it — Space too while some are picked (the bulk action mode)
// —, and ⌥U and ⌥C mark read and clear every one picked. They are the list's
// while nothing is written in and no menu or window is open.
import { useEffect, useRef } from "react";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";

import type { FeedItem } from "./ActivityRow";
import { shortcutCode } from "./keyboardLayout";
import { busy } from "./useShortcuts";

export type RowKey = "read" | "clear" | "todo" | "remind" | "snooze" | "forward" | "pick";

const LETTERS: Record<string, RowKey> = { KeyU: "read", KeyC: "clear", KeyA: "todo", KeyM: "remind", KeyS: "snooze", KeyF: "forward", KeyX: "pick" };

const rows = () => [...document.querySelectorAll<HTMLElement>(".m-activity-list [data-key]")];
const rowOf = (key: string) => rows().find((one) => one.dataset.key === key);

/** Puts the focus on an item, once it is drawn. */
export function focusItem(key: string) {
  window.requestAnimationFrame(() => rowOf(key)?.focus());
}

export function useActivityKeys(o: {
  on: boolean;
  items: FeedItem[];
  // The item open beside the list, "" for none.
  opened: string;
  open: (feed: FeedItem) => void;
  // Opening one with the keys going to what it opens.
  into: (feed: FeedItem) => void;
  close: () => void;
  press: (feed: FeedItem, key: RowKey) => void;
  picked: (how: "read" | "clear") => void;
  // Whether some are picked (the bulk action mode): Space picks one too.
  picking?: boolean;
}) {
  const latest = useRef(o);
  latest.current = o;
  useEffect(() => {
    if (!o.on) return;
    const onKey = (event: KeyboardEvent) => {
      const { items, opened } = latest.current;
      if (event.defaultPrevented || event.isComposing || event.metaKey || event.ctrlKey) return;
      const target = event.target instanceof HTMLElement ? event.target : document.body;
      const took = (run: () => void) => {
        event.preventDefault();
        event.stopPropagation();
        run();
      };
      const at = items.findIndex((one) => one.key === (target.closest<HTMLElement>("[data-key]")?.dataset.key ?? opened));
      const by = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
      if (event.altKey && by) {
        if (document.querySelector('[role="dialog"], [role="menu"]')) return;
        const rest = by > 0 ? items.slice(at + 1) : items.slice(0, Math.max(at, 0)).reverse();
        const next = event.shiftKey ? rest.find((one) => one.is_unread) : rest[0];
        return took(() => next && (latest.current.open(next), focusItem(next.key)));
      }
      if (busy(target)) return;
      const code = shortcutCode(event);
      if (event.altKey && !event.shiftKey && (code === "KeyU" || code === "KeyC")) return took(() => latest.current.picked(code === "KeyU" ? "read" : "clear"));
      if (event.altKey || event.shiftKey) return;
      if (event.key === "Escape") return opened ? took(latest.current.close) : undefined;
      // On the rail's own tab too, just pressed: ↓ goes into the list from there.
      const here = target === document.body || Boolean(target.closest('.m-activity, .m-list-top, .m-rail-tab[aria-selected="true"]'));
      if (event.key === backKey() && !here && opened) return took(() => focusItem(opened));
      if (!here) return;
      if (by) {
        const next = items[at < 0 ? 0 : Math.min(Math.max(at + by, 0), items.length - 1)];
        return took(() => {
          const row = next && rowOf(next.key);
          row?.focus();
          row?.scrollIntoView({ block: "nearest" });
        });
      }
      const one = items[at];
      if (!one) return;
      // Enter on a button in the item is the button's own.
      if (event.key === aheadKey() || (event.key === "Enter" && !target.closest("button, a, input"))) return took(() => latest.current.into(one));
      const key = code === "Space" && latest.current.picking ? "pick" : LETTERS[code];
      if (key) took(() => latest.current.press(one, key));
    };
    // Before the app's own keys (useShortcuts.ts), where ⌥↓ goes to the next conversation.
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [o.on]);
}
