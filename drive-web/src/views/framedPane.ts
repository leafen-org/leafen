// A pane of the drive's beside an editor (Framed.tsx): its frame lies over the
// whole of the editor's page and shows only where the pane stands — the page
// says where that is and cuts the rest away (office-web DrivePane.tsx) —, so a
// window asked for in the pane stands on the page's middle at its own size, as
// the drive's own do, and a menu, a calendar or a tip goes past the pane's
// sides. While one does, the page is told and shows the frame whole.
import { useEffect, useState, type CSSProperties } from "react";

type Box = { left: number; top: number; width: number; height: number };

/** Those that stand where they were opened, past the pane's sides where they are longer than the room there. */
const PAST = ".picks, .menu, .expiry, .label-panel, .label-pick-list, .label-picker-list.over, .label-about-card, .label-bubble, .hover-card, .outside-said, .tip";

/** Whether something shows that the pane's place has no room for: a window — but for the card a pane asks in itself —, or one past its sides. */
const goesPast = (box: Box): boolean => document.querySelector(".scrim:not(.clear)") !== null
  || [...document.querySelectorAll(PAST)].some((one) => {
    const at = one.getBoundingClientRect();
    return at.width > 0 && (at.left < box.left || at.top < box.top || at.right > box.left + box.width || at.bottom > box.top + box.height);
  });

const isBox = (box: unknown): box is Box => typeof box === "object" && box !== null && ["left", "top", "width", "height"].every((side) => Number.isFinite((box as Record<string, unknown>)[side]));

/** Where the pane stands in the frame, null for all of it: a page that doesn't say, whose frame is the pane's size. `tell` tells the page. */
export function useFramedPane(open: boolean, tell: (message: Record<string, unknown>) => void): CSSProperties | undefined {
  const [box, setBox] = useState<Box | null>(null);
  useEffect(() => {
    const heard = (event: MessageEvent) => {
      if (event.origin !== window.location.origin || event.source !== window.parent) return;
      const told = event.data as { leafenDrive?: string; box?: unknown } | null;
      if (told?.leafenDrive === "place" && isBox(told.box)) setBox(told.box);
    };
    window.addEventListener("message", heard);
    return () => window.removeEventListener("message", heard);
  }, []);
  useEffect(() => {
    if (!open || !box) return;
    let was = false;
    const look = () => {
      const past = goesPast(box);
      if (past !== was) tell({ past });
      was = past;
    };
    look();
    const watcher = new MutationObserver(look);
    watcher.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ["style", "class"] });
    return () => {
      watcher.disconnect();
      if (was) tell({ past: false });
    };
  }, [open, box, tell]);
  return box ? { inset: "auto", ...box } : undefined;
}
