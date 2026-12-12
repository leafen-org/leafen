import { useEffect, useSyncExternalStore } from "react";
import "./offlineNoticeRoom.css";
import { watchPhoneTools } from "./phoneTools";
import { phoneFootMoved } from "./phoneToolsRoom";

/*
 * The room the connection notice (SyncStatusBadge) takes at the screen's
 * foot, kept clear by what a phone draws there: a window or a sheet keeps it
 * at its own foot and the page's round foot buttons stand over it
 * (offlineNoticeRoom.css). A phone's bar has no "오프라인" and its drawer's
 * cloud is under whatever covers the page, so over a whole-screen window —
 * settings, a page's export, a sheet — the notice is what says the
 * connection is lost; it covers none of their buttons. The room is the
 * notice's height from its top to the screen's foot and 8px over it, kept up
 * to date as the notice's words wrap; it goes with the notice.
 */
const GAP = 8;

/** Keeps the room of the notice drawn as `notice` while it is drawn (null: none). */
export function useOfflineNoticeRoom(notice: HTMLElement | null) {
  useEffect(() => {
    if (!notice || typeof window === "undefined") return undefined;
    const root = document.documentElement;
    let kept = "";
    const measure = () => {
      const top = notice.getBoundingClientRect().top;
      const room = `${Math.max(0, Math.ceil(window.innerHeight - top + GAP))}px`;
      // Set only as it changes: the page's root restyles all it holds.
      if (room === kept) return;
      kept = room;
      root.style.setProperty("--offline-notice-room", room);
      root.setAttribute("data-offline-notice-room", "");
      phoneFootMoved();
    };
    measure();
    const sizes = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(measure);
    sizes?.observe(notice);
    window.addEventListener("resize", measure);
    // The notice stands over a touch screen's editing tools while they show at the foot (phoneToolsRoom.ts): measured once it moved.
    let frame = 0;
    const stopTools = watchPhoneTools(() => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(measure);
    });
    return () => {
      sizes?.disconnect();
      stopTools();
      cancelAnimationFrame(frame);
      window.removeEventListener("resize", measure);
      root.removeAttribute("data-offline-notice-room");
      root.style.removeProperty("--offline-notice-room");
      phoneFootMoved();
    };
  }, [notice]);
}

function subscribeModal(listener: () => void) {
  if (typeof MutationObserver === "undefined" || typeof document === "undefined") return () => {};
  const watch = new MutationObserver(listener);
  watch.observe(document.body, { attributes: true, attributeFilter: ["data-modal-open"] });
  return () => watch.disconnect();
}

/**
 * Whether a modal window covers the page now: the body is marked so while it
 * is open (modalFocus.ts). What the page draws under it — a phone's open
 * drawer with its cloud — shows nothing meanwhile.
 */
export function useModalOverPage() {
  return useSyncExternalStore(subscribeModal, () => document.body.hasAttribute("data-modal-open"), () => false);
}
