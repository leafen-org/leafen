// The whole screen's keys as the app answers them (useShortcuts.ts hears
// them): the pages, the panes, going up and down the sidebar, and marking
// read — Esc the open conversation (or it closes what is beside a search's
// results), ⇧Esc everything. The Unreads page opens
// by ⇧⌘A and by its row in the keyboard shortcuts pane (open_unreads).
import { sayAloud } from "./act";
import type { useAllRead } from "./AllRead";
import { focusBox } from "./focusPlaces";
import type { Conversation } from "./Frame";
import { broadcast, useLive } from "./liveBus";
import type { PageState } from "./Pages";
import type { RawChannel, Thread } from "./raw";
import { saySummary, sayRecent } from "./screenReaderKeys";
import { neighbour, type sidebarOf } from "./sidebar";
import { stepBeside } from "./sidebarStep";
import type { useHistory } from "./useHistory";
import type { useReading } from "./useReading";
import type { useReadStart } from "./useReadStart";
import { useShortcuts } from "./useShortcuts";
import type { Words } from "./words";

export function useAppShortcuts(o: {
  t: Words;
  page?: PageState["kind"];
  setPage: (page: PageState) => void;
  setThread: (thread: Thread | null) => void;
  setShortcutsOpen: (open: boolean | ((open: boolean) => boolean)) => void;
  // The right pane, whatever stands in it, and what is beside a list over the whole width.
  closePanes: () => void;
  // The rail's Home, what is open staying.
  home: () => void;
  // A new message, the DMs' list beside it.
  compose: () => void;
  // Whether something stands beside a list over the whole width: Esc closes it then.
  beside: () => boolean;
  setQuick: (open: boolean) => void;
  sidebar: ReturnType<typeof sidebarOf>;
  current: Conversation | null;
  currentRef: { current: Conversation | null };
  placeOf: (id: string) => Conversation | null;
  open: (place: Conversation) => Promise<void>;
  allRead: ReturnType<typeof useAllRead>;
  channels: RawChannel[];
  history: ReturnType<typeof useHistory>;
  reading: ReturnType<typeof useReading>;
  readStart: ReturnType<typeof useReadStart>;
  // What a screen reader is told (screenReaderKeys.ts).
  language: string;
  names: Record<string, string>;
  unread: Record<string, number>;
  mentioned: Record<string, number>;
  activity: () => number;
}) {
  const { sidebar, current, placeOf, history, reading } = o;
  // They stand in Home, wherever they are asked for.
  const unreads = () => (o.home(), o.setPage({ kind: "unreads" }));
  const closePane = () => {
    o.setThread(null);
    o.closePanes();
  };
  // A conversation gone to by a key has its box written in next.
  const goto = (place: Conversation) => {
    void o.open(place);
    focusBox();
  };
  useLive((event) => void (event.type === "open_unreads" && unreads()));
  useShortcuts({
    compose: o.compose,
    browse: () => o.setPage({ kind: "directory", tab: "channels" }),
    directory: () => o.setPage({ kind: "directory", tab: "people" }),
    closePane,
    shortcuts: () => o.setShortcutsOpen((open) => !open),
    stepUnread: (by) => {
      if (stepBeside(by, true)) return focusBox();
      const place = neighbour(sidebar, current, by, placeOf, true);
      if (place) goto(place);
    },
    // Every conversation read up to its newest message (⇧Esc).
    allRead: o.allRead.ask,
    unreads,
    reactLast: () => {
      const list = document.querySelectorAll<HTMLElement>(".m-view .m-messages .m-message");
      const target = document.activeElement?.closest<HTMLElement>(".m-message") ?? list[list.length - 1];
      if (!target) return;
      target.focus();
      target.dispatchEvent(new KeyboardEvent("keydown", { key: "r", bubbles: true }));
    },
    step: (by) => {
      if (stepBeside(by)) return focusBox();
      const place = neighbour(sidebar, current, by, placeOf);
      if (place) goto(place);
    },
    quickSearch: () => o.setQuick(true),
    status: () => broadcast({ type: "open_status" }),
    back: () => (window.history.back(), focusBox()),
    forward: () => (window.history.forward(), focusBox()),
    // Home and the DMs come to a conversation; the other tabs take the focus for their own.
    railTab: (at) => (broadcast({ type: "rail_key", at }), at > 0 && focusBox()),
    readRecent: (count) => sayRecent({ t: o.t, language: o.language, messages: history.messages, names: o.names, count }),
    readSummary: () => saySummary({ t: o.t, unread: o.unread, mentioned: o.mentioned, activity: o.activity() }),
    jumpUnread: () => {
      const open = o.currentRef.current;
      if (open) o.readStart.toLine(open.id);
    },
    // The workspace menu keeps the workspaces and their switcher (WorkspaceMenu.tsx); where it isn't drawn, the rail's mark.
    stepWorkspace: (by) => broadcast({ type: "step_workspace", by }),
    pickWorkspace: (at) => broadcast({ type: "pick_workspace", at }),
    workspaceSwitcher: () => broadcast({ type: document.querySelector(".m-workspace-name") ? "open_workspace_switcher" : "open_workspace_mark" }),
    // Esc: what is beside a list closed, else the open conversation read up to
    // its newest message.
    markRead: () => {
      if (o.beside()) return closePane();
      // On the page of everything unread, the conversation at its top.
      if (o.page === "unreads") return broadcast({ type: "unreads_read_current" });
      const open = o.currentRef.current;
      // Its newest, not the newest shown: the list may be at an older message.
      const newest = o.channels.find((one) => one.id === open?.id)?.latest_ts ?? (history.behind ? undefined : history.messages.at(-1)?.ts);
      if (open && newest) reading.toEnd(open.id, newest);
      if (open?.kind === "channel") sayAloud(o.t("readAloud", { channel: open.name }));
      o.readStart.clearLine();
    },
  });
}
