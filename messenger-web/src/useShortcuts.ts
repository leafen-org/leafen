// The messenger's keys that work anywhere, as Slack's: ⇧⌘K a new message,
// ⇧⌘L the channel browser, ⇧⌘E the directory, ⌥↑ ⌥↓ the conversation
// before or after in the sidebar, ⌘. the right pane (a thread) closed, ⌘/
// the keyboard shortcuts pane opened or closed, ⌥⇧↑ ⌥⇧↓ the unread
// conversation before or after, ⇧⌘A all unreads, ⇧Esc everything read, ⇧⌘\ a reaction to
// the last message, ⌘K the search box's places, ⌘[ ⌘] back and forward,
// ⌃Tab ⌃⇧Tab the next or the previous workspace, ⌘1~9 a workspace by its
// place, ⇧⌘S the workspace switcher (a browser keeps the first two for its
// tabs, so they come in the Leafen app), Esc the menu or window in front
// closed, else the open conversation read.
import { shortcutCode } from "./keyboardLayout";
import { useEffect, useRef } from "react";
import { broadcast } from "./liveBus";
import { prefNow } from "./myPrefs";

// ⌘ on a Mac, Ctrl elsewhere — where a Mac's Ctrl and a digit are another key's.
const MAC = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);

// Whether a key belongs to something else: a field being written in, or a
// window or menu open over the screen.
export function busy(target: EventTarget | null): boolean {
  const element = target instanceof HTMLElement ? target : null;
  if (element && (element.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(element.tagName))) return true;
  return Boolean(document.querySelector('[role="dialog"], [role="menu"]'));
}

// Closes the menu or window in front, as a press beside it does (so one
// that must not go on a stray press stays); whether there was one.
function closeFront(): boolean {
  const backs = [...document.querySelectorAll<HTMLElement>(".m-menu-catch, .m-modal-back")];
  const front = backs[backs.length - 1];
  if (!front) return false;
  front.dispatchEvent(new MouseEvent("mousedown", { bubbles: true }));
  front.click();
  return true;
}

export function useShortcuts(keys: {
  compose: () => void;
  browse: () => void;
  directory: () => void;
  step: (by: number) => void;
  closePane: () => void;
  shortcuts: () => void;
  stepUnread: (by: number) => void;
  allRead: () => void;
  // ⇧⌘A: every unread conversation, on the Unreads page.
  unreads: () => void;
  reactLast: () => void;
  quickSearch: () => void;
  // ⇧⌘Y: the reader's status.
  status: () => void;
  // The browser's history back and forward (⌘[ ⌘]).
  back: () => void;
  forward: () => void;
  // Esc on the screen itself: the open conversation read.
  markRead: () => void;
  // The workspaces: the next or the previous, one by its place (0 the first), their switcher.
  stepWorkspace: (by: number) => void;
  pickWorkspace: (at: number) => void;
  workspaceSwitcher: () => void;
}) {
  const latest = useRef(keys);
  latest.current = keys;
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const command = event.metaKey || event.ctrlKey;
      const run = (action: () => void) => {
        event.preventDefault();
        action();
      };
      if (command && event.shiftKey && shortcutCode(event) === "KeyK") run(latest.current.compose);
      // ⌘K the quick switcher, ⌘F the messenger's search, as the reader chose (환경설정 › 고급).
      else if (command && !event.shiftKey && !event.altKey && (shortcutCode(event) === "KeyK" || event.key === "k") && prefNow("cmd_k_switcher") !== "false") run(latest.current.quickSearch);
      else if (command && !event.shiftKey && !event.altKey && (shortcutCode(event) === "KeyF" || event.key === "f") && prefNow("cmd_f_search") === "true") run(() => broadcast({ type: "open_search", words: "" }));
      else if (command && !event.shiftKey && (event.code === "BracketLeft" || event.key === "[")) run(latest.current.back);
      else if (command && !event.shiftKey && (event.code === "BracketRight" || event.key === "]")) run(latest.current.forward);
      // ⌘← ⌘→ too, away from a field (where they move the caret).
      else if (command && !event.shiftKey && !event.altKey && (event.key === "ArrowLeft" || event.key === "ArrowRight") && !busy(event.target))
        run(event.key === "ArrowLeft" ? latest.current.back : latest.current.forward);
      else if (event.ctrlKey && !event.metaKey && !event.altKey && event.key === "Tab") run(() => latest.current.stepWorkspace(event.shiftKey ? -1 : 1));
      else if ((MAC ? event.metaKey && !event.ctrlKey : event.ctrlKey) && !event.shiftKey && !event.altKey && /^Digit[1-9]$/.test(event.code))
        run(() => latest.current.pickWorkspace(Number(event.code.slice(5)) - 1));
      else if (command && event.shiftKey && !event.altKey && shortcutCode(event) === "KeyS" && !event.defaultPrevented) run(latest.current.workspaceSwitcher);
      else if (command && event.shiftKey && shortcutCode(event) === "KeyL") run(latest.current.browse);
      else if (command && event.shiftKey && !event.altKey && shortcutCode(event) === "KeyA") run(latest.current.unreads);
      else if (command && event.shiftKey && shortcutCode(event) === "KeyY") run(latest.current.status);
      else if (command && event.shiftKey && shortcutCode(event) === "KeyE") run(latest.current.directory);
      else if (command && (event.code === "Period" || event.key === ".")) run(latest.current.closePane);
      else if (command && (event.code === "Slash" || event.key === "/")) run(latest.current.shortcuts);
      else if (command && event.shiftKey && (event.code === "Backslash" || event.key === "\\" || event.key === "|")) run(latest.current.reactLast);
      else if (event.altKey && event.shiftKey && !command && (event.key === "ArrowUp" || event.key === "ArrowDown"))
        run(() => latest.current.stepUnread(event.key === "ArrowUp" ? -1 : 1));
      else if (event.altKey && !command && (event.key === "ArrowUp" || event.key === "ArrowDown")) run(() => latest.current.step(event.key === "ArrowUp" ? -1 : 1));
      else if (event.shiftKey && !command && !event.altKey && event.key === "Escape") run(latest.current.allRead);
      else if (!event.shiftKey && !command && !event.altKey && event.key === "Escape" && !event.defaultPrevented && closeFront()) event.preventDefault();
      // A plain Esc nothing else took (no box, menu or window open to close).
      else if (!event.shiftKey && !command && !event.altKey && event.key === "Escape" && !event.defaultPrevented && !busy(event.target)) run(latest.current.markRead);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
}
