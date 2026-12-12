import { useEffect, type RefObject } from "react";

/**
 * A link to a part of a settings section (an organization's SSO, the
 * server's scheduled backups) opens the section at that part, its title in
 * sight while the parts above it load, until they settle or the person
 * scrolls. `again` names what shows it anew (the section, a phone's row
 * pressed again); `beforeReveal` puts the panel's own scroll start back first.
 */
export function useSettingsPartReveal(panelRef: RefObject<HTMLElement | null>, part: string | undefined, again: unknown, beforeReveal: () => void) {
  useEffect(() => {
    const panel = panelRef.current;
    if (!panel || !part) return undefined;
    const reveal = () => {
      const target = panel.querySelector(`[data-settings-part="${part}"]`);
      if (!target) return;
      beforeReveal();
      target.scrollIntoView({ block: "start" });
    };
    const observer = new MutationObserver(reveal);
    const stop = () => observer.disconnect();
    reveal();
    observer.observe(panel, { childList: true, subtree: true });
    const timer = window.setTimeout(stop, 3000);
    const events = ["wheel", "touchstart", "keydown", "pointerdown"] as const;
    for (const name of events) panel.addEventListener(name, stop, { passive: true });
    return () => {
      stop();
      window.clearTimeout(timer);
      for (const name of events) panel.removeEventListener(name, stop);
    };
  }, [panelRef, part, again, beforeReveal]);
}
