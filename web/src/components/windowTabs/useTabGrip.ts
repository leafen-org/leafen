import { useEffect, type RefObject } from "react";

/** Where the row's tabs are, home's with them, in the row's page's pixels from its top left. */
export type TabGrip = { x: number; y: number; right: number; bottom: number };

/**
 * Says where the row's tabs are, as they first show and each time they move or size: a window behind others takes a
 * press there at once, so that a tab of it drags as in the window in front, and its empty places still move it. `moved`
 * is what moves them without sizing them (the window's own buttons' room).
 */
export function useTabGrip(tabs: RefObject<HTMLElement | null>, say: ((grip: TabGrip) => void) | undefined, moved: unknown): void {
  useEffect(() => {
    const element = tabs.current;
    if (!element || !say) return;
    let told = "";
    const tell = () => {
      const box = element.getBoundingClientRect();
      const grip = { x: Math.floor(box.left), y: Math.floor(box.top), right: Math.ceil(box.right), bottom: Math.ceil(box.bottom) };
      const said = `${grip.x} ${grip.y} ${grip.right} ${grip.bottom}`;
      if (said === told) return;
      told = said;
      say(grip);
    };
    tell();
    const watch = new ResizeObserver(tell);
    watch.observe(element);
    return () => watch.disconnect();
  }, [tabs, say, moved]);
}
