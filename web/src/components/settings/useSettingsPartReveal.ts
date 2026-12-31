import { useEffect, type RefObject } from "react";
import { scrollStartsNow, showInScreen } from "@/lib/scrollStartBeforePaint";

/** How long after the last change to what the panel holds a part found is no longer put back in its place. */
const SETTLED_AFTER = 3_000;
/** How long a part that isn't there yet is waited for. */
const WAITED_FOR = 30_000;

const partOf = (panel: HTMLElement, part: string) => panel.querySelector(`[data-settings-part="${part}"]`);
const topIn = (panel: HTMLElement, target: Element) => target.getBoundingClientRect().top - panel.getBoundingClientRect().top;

/**
 * A link to a part of a settings section (an organization's SSO, the
 * server's scheduled backups) opens the section at that part, its title in
 * sight while the parts above it load, until they settle or the person
 * scrolls: a list above it read late (a server far away, several of them)
 * moves it down, and it is put back where the link opened it. `again` names what shows it anew (the section, a phone's row
 * pressed again). With `top` the part goes that far from the panel's own top
 * instead, where it stood as another screen took its place (settingsSteps.ts)
 * — or, with no part, the panel is scrolled there.
 */
export function useSettingsPartReveal(panelRef: RefObject<HTMLElement | null>, part: string | undefined, again: unknown, top?: number) {
  useEffect(() => {
    const panel = panelRef.current;
    if (!panel || (!part && top === undefined)) return undefined;
    let timer = 0;
    const reveal = () => {
      const target = part ? partOf(panel, part) : panel;
      if (!target) return;
      if (top === undefined) showInScreen(target, "start");
      else {
        scrollStartsNow(target);
        panel.scrollTop = part ? panel.scrollTop + topIn(panel, target) - top : top;
      }
      window.clearTimeout(timer);
      timer = window.setTimeout(stop, SETTLED_AFTER);
    };
    const observer = new MutationObserver(reveal);
    const stop = () => observer.disconnect();
    timer = window.setTimeout(stop, WAITED_FOR);
    reveal();
    observer.observe(panel, { childList: true, subtree: true });
    const events = ["wheel", "touchstart", "keydown", "pointerdown"] as const;
    for (const name of events) panel.addEventListener(name, stop, { passive: true });
    return () => {
      stop();
      window.clearTimeout(timer);
      for (const name of events) panel.removeEventListener(name, stop);
    };
  }, [panelRef, part, again, top]);
}
