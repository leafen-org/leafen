import scrollers from "@/components/VerticalScroller.module.css";

// End, Home, Page Down and the rest, pressed with the focus nowhere, scroll
// the document, which never scrolls here (globals.css): a screen that has the
// window to itself, as the sign-in does, stayed where it was, though it was
// longer than the window. It takes the focus as such a key goes down, and the
// browser scrolls it by its own rule for the key; Tab goes on to its first
// control as before.

const SCROLL_KEYS = new Set(["End", "Home", "PageDown", "PageUp", "ArrowDown", "ArrowUp", " "]);

export function scrollWindowScreensByKeys() {
  document.addEventListener("keydown", (event) => {
    if (!SCROLL_KEYS.has(event.key) || event.defaultPrevented) return;
    if (document.activeElement && document.activeElement !== document.body) return;
    const screen = document.querySelector<HTMLElement>(`main:is(.${scrollers.window}, .${scrollers.scroller})`);
    if (!screen || screen.scrollHeight <= screen.clientHeight || screen.closest("[inert]")) return;
    screen.tabIndex = -1;
    screen.focus({ preventScroll: true });
  });
}
