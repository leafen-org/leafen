import { useEffect } from "react";
import { phoneTools, watchPhoneTools } from "./phoneTools";
import { softKeyboardShown, windowHeight } from "./softKeyboard";

/*
 * The room the notices at the screen's foot — the connection notice
 * (SyncStatusBadge) and the toasts (ToastStack) — keep over what stands at
 * the foot of what shows: a touch screen's editing tools while they stand
 * there, a phone's strip over its keyboard or a wider touch screen's where
 * the caret's line is low, and else a soft keyboard laid over the window's
 * foot. At the window's foot the notice lay over the tools, only their ends
 * left to press, and with a keyboard up it lay under the keyboard, unseen
 * (2026-12-09, a phone offline while editing, the server's data restored and
 * "나중에" too); a title's word the organization's policy turned back said
 * why in a toast under the keyboard, gone before the keyboard was (iPhone 17
 * Safari at 402: the toast at 580–686, what shows 384 high). iPhone Safari
 * keeps the window's height and lays its keyboard over its foot, so the
 * notices stand over the keyboard; Android Chrome shortens the window with
 * it, and the notices go up with the window's foot by themselves. Tools
 * standing higher, under a line in the middle of a wider screen, leave the
 * notices where the keyboard does. The room is set on each notice's own box,
 * not the page's root, so the tools and the keyboard moving restyle nothing
 * else.
 */

/** How far over the tools or the keyboard a notice stands. */
const GAP = 8;
/** Tools whose foot is within this of the foot of what shows stand where a notice at the foot does. */
const AT_FOOT = 64;

/** The distance from the window's foot a notice stands at to stay over the tools or the keyboard; null where they leave it room. */
export function phoneToolsRoom(): number | null {
  if (typeof window === "undefined") return null;
  const viewport = window.visualViewport;
  const foot = viewport ? viewport.offsetTop + viewport.height : window.innerHeight;
  const tools = phoneTools();
  if (tools && tools.bottom >= foot - AT_FOOT) return Math.max(0, Math.ceil(windowHeight() - tools.top + GAP));
  const covered = windowHeight() - foot;
  return covered > 0 && softKeyboardShown() ? Math.ceil(covered + GAP) : null;
}

// The round foot buttons of a phone's page and inbox while they stand
// (PhoneFoot.tsx), and what hears them come and go.
const feet = new Set<HTMLElement>();
const footWatchers = new Set<() => void>();

/** A phone's round foot buttons stand (true) or are gone (false). */
export function placePhoneFoot(foot: HTMLElement, standing: boolean) {
  if (standing === feet.has(foot)) return;
  if (standing) feet.add(foot); else feet.delete(foot);
  for (const watcher of footWatchers) watcher();
}

/** A phone's round foot buttons moved: they stand over the connection notice's room, which changed (offlineNoticeRoom.ts). */
export function phoneFootMoved() {
  if (!feet.size) return;
  for (const watcher of footWatchers) watcher();
}

/**
 * The distance from the window's foot the toasts stand at to stay over a
 * phone's round foot buttons (search, a new page) while they stand, null with
 * none: a toast at the foot lay over them, a page's held text's notice
 * covering both (2026-12-10, iPhone 17 Safari, the keyboard put away). With
 * a window open (`over`) only a foot in it counts: the window covers the
 * page's. The connection notice keeps none: the buttons stand over it
 * (offlineNoticeRoom.css).
 */
export function phoneFootRoom(over: Element | null): number | null {
  if (typeof window === "undefined") return null;
  let top = Infinity;
  for (const foot of feet) {
    if (over && !over.contains(foot)) continue;
    const box = foot.getBoundingClientRect();
    if (box.height > 0) top = Math.min(top, box.top);
  }
  return top === Infinity ? null : Math.max(0, Math.ceil(window.innerHeight - top + GAP));
}

/** Calls `moved` whenever the room may have changed: the tools or a phone's foot come, go or move, a keyboard comes or goes, or what shows scrolls. */
export function watchPhoneToolsRoom(moved: () => void): () => void {
  const viewport = typeof window === "undefined" ? undefined : window.visualViewport;
  const stopTools = watchPhoneTools(moved);
  footWatchers.add(moved);
  viewport?.addEventListener("resize", moved);
  viewport?.addEventListener("scroll", moved);
  return () => {
    stopTools();
    footWatchers.delete(moved);
    viewport?.removeEventListener("resize", moved);
    viewport?.removeEventListener("scroll", moved);
  };
}

/** Keeps `element`'s `--phone-tools-room` (its CSS keeps its foot at least that high) while the tools or a keyboard show; calls `moved` after. */
export function usePhoneToolsRoom(element: HTMLElement | null, moved?: () => void) {
  useEffect(() => {
    if (!element) return undefined;
    let written = "";
    const keep = () => {
      const room = phoneToolsRoom();
      const next = room === null ? "" : `${room}px`;
      if (next !== written) {
        written = next;
        if (next) element.style.setProperty("--phone-tools-room", next);
        else element.style.removeProperty("--phone-tools-room");
      }
      moved?.();
    };
    keep();
    const stop = watchPhoneToolsRoom(keep);
    return () => {
      stop();
      element.style.removeProperty("--phone-tools-room");
    };
  }, [element, moved]);
}
