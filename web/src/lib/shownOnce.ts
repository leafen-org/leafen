import { useCallback, useEffect, useSyncExternalStore } from "react";

// What a screen shows once and can't show again — a key just made, a
// webhook's secret, the backups' recovery code — kept beside the screen while
// it is open. The settings are drawn anew once the server answers after a
// change whose outcome wasn't known (settings/useSettingsReadAgain.ts), and
// what is shown once must outlive that: a webhook's secret went before it was
// ever seen (2026-11-06), and a key just made went as its person reached for
// its copy button. It goes with the last screen showing it.
const shown = new Map<string, unknown>();
const screens = new Map<string, number>();
const listeners = new Set<() => void>();
// A section drawn anew may show its part only once it has read, so what it
// showed waits for it as long as the section is the one open.
let drawnAnew = false;

function letGoUnshown() {
  if (drawnAnew) return;
  for (const key of [...shown.keys()]) if (!screens.get(key)) shown.delete(key);
}

/** The section open is drawn anew: what it shows once stays for it. */
export function keepShownOnce() {
  drawnAnew = true;
}

/** The section drawn anew was left: what no screen shows goes. */
export function leaveShownOnce() {
  drawnAnew = false;
  window.setTimeout(letGoUnshown, 0);
}

/**
 * A value shown once, by a key of its own (what it is, and whose), and the
 * function that keeps another or, given null, lets it go. One that arrives
 * after its screen has closed isn't kept.
 */
export function useShownOnce<T>(key: string): [T | null, (value: T | null) => void] {
  useEffect(() => {
    screens.set(key, (screens.get(key) ?? 0) + 1);
    return () => {
      const left = (screens.get(key) ?? 1) - 1;
      if (left) screens.set(key, left);
      else screens.delete(key);
      // Drawn anew, the next screen is open again by now.
      window.setTimeout(letGoUnshown, 0);
    };
  }, [key]);
  const value = useSyncExternalStore(listen, () => shown.get(key) ?? null) as T | null;
  const keep = useCallback((next: T | null) => {
    if (next === null) shown.delete(key);
    else if (screens.get(key) || drawnAnew) shown.set(key, next);
    listeners.forEach((listener) => listener());
  }, [key]);
  return [value, keep];
}

function listen(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}
