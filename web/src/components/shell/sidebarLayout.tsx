import { createContext, type ReactNode, useContext, useMemo, useSyncExternalStore } from "react";
import { followScreenKind, phoneScreen, touchScreen } from "@/lib/screenKind";

/** The screen the app's frame stands on, and what changes its sidebar (AppShell). */
export type SidebarLayoutContextValue = {
  mobile: boolean;
  /** Narrow touch devices use the phone's content as well as its drawer. */
  phone: boolean;
  /**
   * A touch screen with no pointer to hover with, a phone's or wider (a
   * tablet's, an opened fold's): what a wider touch screen shows as a phone does
   * (TouchSheetLayout) or leaves out goes by this.
   */
  touch: boolean;
  /** The screen stands in the app's frame, beside a sidebar it can open;
   * a published page, a share or a view link has none. */
  frame: boolean;
  toggleSidebarChrome: () => void;
  /** Collapses the desktop sidebar, as a panel that needs its room does. */
  collapseSidebar: () => void;
  /** Leaves Leafen's sidebar out while a screen takes the whole window, as
   * an app in its full window does. */
  setChromeHidden: (hidden: boolean) => void;
};

/** How the sidebar stands now (useSidebarRoom). */
export type SidebarRoom = {
  sidebarCollapsed: boolean;
  sidebarOpen: boolean;
  /** The desktop sidebar's width as it takes room now, 0 while collapsed. */
  sidebarWidth: number;
};

/**
 * How the sidebar stands, told to the few that read it as it folds and
 * opens, not handed down with the frame's layout: a new value of what the
 * frame hands down has React go through every component under it for the
 * ones that read it — every line of a page of 30,000 lines, some 60 ms at
 * CPU ×2 in the press that opened a side peek and folded the sidebar for it.
 */
export type SidebarRoomStore = {
  read: () => SidebarRoom;
  follow: (listener: () => void) => () => void;
  tell: (room: SidebarRoom) => void;
};

export function createSidebarRoomStore(first: SidebarRoom): SidebarRoomStore {
  let now = first;
  const listeners = new Set<() => void>();
  return {
    read: () => now,
    follow(listener) {
      listeners.add(listener);
      return () => { listeners.delete(listener); };
    },
    tell(room) {
      if (room.sidebarCollapsed === now.sidebarCollapsed && room.sidebarOpen === now.sidebarOpen && room.sidebarWidth === now.sidebarWidth) return;
      now = room;
      for (const listener of [...listeners]) listener();
    },
  };
}

/** What the app's frame hands down: its layout, and where its sidebar's room is read. */
export type SidebarShell = { layout: SidebarLayoutContextValue; room: SidebarRoomStore };

const SidebarShellContext = createContext<SidebarShell | null>(null);
export const SidebarShellProvider = SidebarShellContext.Provider;

const standaloneSidebarLayout: SidebarLayoutContextValue = {
  mobile: false,
  phone: false,
  touch: false,
  frame: false,
  toggleSidebarChrome: () => {},
  collapseSidebar: () => {},
  setChromeHidden: () => {},
};
// A screen outside the app's frame has no sidebar.
const standaloneRoom = createSidebarRoomStore({ sidebarCollapsed: false, sidebarOpen: false, sidebarWidth: 0 });

// A screen outside the app's frame — a published page, a share or view
// link — is a phone's by the frame's own rule (screenKind.ts), as a
// published database on a phone has its views behind one picker.
const standalonePhoneLayout: SidebarLayoutContextValue = { ...standaloneSidebarLayout, mobile: true, phone: true, touch: true };
const standaloneTouchLayout: SidebarLayoutContextValue = { ...standaloneSidebarLayout, touch: true };
const noSubscription = () => () => {};
function standaloneScreen() {
  if (!touchScreen()) return "desktop";
  return phoneScreen() ? "phone" : "touch";
}

export function useSidebarLayout(standalone = false) {
  const value = useContext(SidebarShellContext)?.layout;
  const outside = !value && standalone;
  const screen = useSyncExternalStore(outside ? followScreenKind : noSubscription,
    () => outside ? standaloneScreen() : "desktop", () => "desktop");
  if (outside) return screen === "phone" ? standalonePhoneLayout : screen === "touch" ? standaloneTouchLayout : standaloneSidebarLayout;
  if (!value) {
    throw Object.assign(new Error("The sidebar layout context is missing."), {
      code: "LEAFEN_SIDEBAR_LAYOUT_CONTEXT_MISSING" as const,
    });
  }
  return value;
}

/** How the sidebar stands now: folded, opened (a phone's drawer) and how wide; none outside the app's frame. */
export function useSidebarRoom(): SidebarRoom {
  const store = useContext(SidebarShellContext)?.room ?? standaloneRoom;
  return useSyncExternalStore(store.follow, store.read, store.read);
}

/**
 * Draws what it holds as a phone's on a touch screen wider than one, as
 * its share opens as the phone's "공유 설정" sheet: the windows inside read `phone`.
 */
export function TouchSheetLayout({ children }: { children: ReactNode }) {
  const layout = useSidebarLayout(true);
  const room = useContext(SidebarShellContext)?.room ?? standaloneRoom;
  const sheets = useMemo(() => ({ layout: layout.touch && !layout.phone ? { ...layout, phone: true } : layout, room }), [layout, room]);
  return <SidebarShellProvider value={sheets}>{children}</SidebarShellProvider>;
}
