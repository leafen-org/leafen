/** The keys a browser scrolls by, pressed with the focus nowhere. */
export const SCROLL_KEYS: ReadonlySet<string> = new Set(["End", "Home", "PageDown", "PageUp", "ArrowDown", "ArrowUp", " "]);

/** Whether the focus is on nothing, the browser then giving a scrolling key to whatever was pressed last. */
export function focusNowhere() {
  const active = document.activeElement;
  return !active || active === document.body || active === document.documentElement;
}

/**
 * Keeps the page under a window still when the window leaves the focus off
 * itself: with the focus nowhere the browser scrolls the page pressed last,
 * behind the window (a picture shown large, Space or Page Down pressed: the
 * page had gone on by a screen once it closed). What the window does with
 * the key comes first. Returns what ends it.
 */
export function holdPageUnderKeys() {
  const hold = (event: KeyboardEvent) => {
    if (event.defaultPrevented || !focusNowhere()) return;
    const withShortcut = event.metaKey || event.ctrlKey;
    // A wide table pressed last goes sideways; ⌘← is the browser's way back, ⌃PageDown its next tab.
    const sideways = (event.key === "ArrowLeft" || event.key === "ArrowRight") && !withShortcut && !event.altKey;
    const others = withShortcut && (event.key === " " || event.key === "PageDown" || event.key === "PageUp");
    if (sideways || SCROLL_KEYS.has(event.key) && !others) event.preventDefault();
  };
  window.addEventListener("keydown", hold);
  return () => window.removeEventListener("keydown", hold);
}
