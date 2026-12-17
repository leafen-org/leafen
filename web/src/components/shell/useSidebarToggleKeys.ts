import { useEffect } from "react";
import { onDesktopMenuCommand } from "@/lib/desktopMenuCommands";
import { matchesKeyboardShortcut } from "@/lib/keyboardShortcuts";
import { windowOverProduct } from "@/lib/productWindows";

/**
 * Opens or folds the sidebar for its key — a key of the whole app
 * (keyboardShortcuts.ts "global"), wherever the focus is: a page's text or
 * title, a database's cell, a comment; not under search or another window
 * over the product (productWindows.ts) — and for the Mac app's
 * 보기 › 사이드바 표시/숨기기. On a phone's frame it opens the drawer.
 */
export function useSidebarToggleKeys(isMobile: boolean, toggleCollapsed: () => void, setSidebarOpen: (change: (open: boolean) => boolean) => void) {
  useEffect(() => {
    const toggle = () => {
      if (windowOverProduct()) return false;
      if (isMobile) setSidebarOpen((current) => !current);
      else toggleCollapsed();
      return true;
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (matchesKeyboardShortcut("toggleSidebar", event) && toggle()) event.preventDefault();
    };
    window.addEventListener("keydown", onKeyDown);
    const stopMenu = onDesktopMenuCommand("toggleSidebar", toggle);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      stopMenu();
    };
  }, [isMobile, setSidebarOpen, toggleCollapsed]);
}
