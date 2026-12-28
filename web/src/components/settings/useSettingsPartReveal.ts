import { useEffect, type RefObject } from "react";

/** How long after the last change to what the panel holds a part found is no longer put back in its place. */
const SETTLED_AFTER = 3_000;
/** How long a part that isn't there yet is waited for. */
const WAITED_FOR = 30_000;

/**
 * A link to a part of a settings section (an organization's SSO, the
 * server's scheduled backups) opens the section at that part, its title in
 * sight while the parts above it load, until they settle or the person
 * scrolls: a list above it read late (a server far away, several of them)
 * moves it down, and it is put back where the link opened it. `again` names what shows it anew (the section, a phone's row
 * pressed again); `beforeReveal` puts the panel's own scroll start back first.
 */
export function useSettingsPartReveal(panelRef: RefObject<HTMLElement | null>, part: string | undefined, again: unknown, beforeReveal: () => void) {
  useEffect(() => {
    const panel = panelRef.current;
    if (!panel || !part) return undefined;
    let timer = 0;
    const reveal = () => {
      const target = panel.querySelector(`[data-settings-part="${part}"]`);
      if (!target) return;
      beforeReveal();
      target.scrollIntoView({ block: "start" });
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
  }, [panelRef, part, again, beforeReveal]);
}
