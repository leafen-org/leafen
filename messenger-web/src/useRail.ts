// The rail's tabs as one, as Slack's: Home, DMs, Activity, Files, To-dos and
// Agents and tools —
// which is on, what stands in the sidebar's place and how wide, the
// badges, and moving between them (Home comes back to where it was before
// To-dos came on). The toast says something for a while (a reminder set:
// with the way to the to-dos).
import { useEffect, useRef, useState } from "react";

import { whyWords } from "./FailedLine";
import { keep, kept, keptJSON } from "./kept";
import { useLive } from "./liveBus";
import type { useActivityTab } from "./ActivityTab";
import type { useDmsTab } from "./DmsTab";
import type { useFilesTab } from "./FilesTab";
import type { Conversation } from "./Frame";
import type { RailTab } from "./Rail";
import type { useTodosTab } from "./TodosTab";
import { keptPage, type PageState } from "./Pages";
import type { useWorkflowsTab } from "./workflow/WorkflowsTab";
import type { Todo } from "./useTodos";
import type { Words } from "./words";

/** What other parts say to the reader at the corner: something asked of the
 * server that it refused, or that couldn't be done (act.ts), a VIP put on or
 * taken off. */
export function useTold(t: Words, names: Record<string, string>, say: (text: string) => void, failed: (text: string) => void) {
  useLive((event) => {
    if (event.type === "vip_changed" && typeof event.user === "string") say(t(event.on ? "vipAddedToast" : "vipRemovedToast", { name: names[event.user] ?? String(event.name ?? event.user) }));
    if (event.type === "done") say(String(event.words));
    if (event.type === "refused") failed(typeof event.words === "string" ? event.words : whyWords(t, String(event.why ?? "network"), String(event.detail ?? "")));
  });
}

export function useToast() {
  const [toast, setToast] = useState<{ text: string; view?: boolean; done?: boolean; failed?: boolean } | null>(null);
  const timer = useRef(0);
  const show = (next: { text: string; view?: boolean; done?: boolean; failed?: boolean }) => {
    setToast(next);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setToast(null), 6000);
  };
  return {
    toast,
    // view: with the way to the to-dos; done: a to-do's, marked as what was done rather than what is to come.
    say: (text: string, view = false, done = false) => show({ text, view, done }),
    // What couldn't be done, with no mark of something done.
    sayFailed: (text: string) => show({ text, failed: true }),
    clear: () => setToast(null),
  };
}

// Where Home and the DMs were left, to come back to: kept in this browser, so a reload comes back there too.
const HOME_AT = "home-at";
const DMS_AT = "dms-at";

export function useRail(o: {
  dms: ReturnType<typeof useDmsTab>;
  activity: ReturnType<typeof useActivityTab>;
  files: ReturnType<typeof useFilesTab>;
  todos: ReturnType<typeof useTodosTab>;
  tools: ReturnType<typeof useWorkflowsTab>;
  todoList: Todo[];
  current: () => Conversation | null;
  open: (conversation: Conversation) => void;
  placeOf: (id: string) => Conversation | null;
  // The page in the conversation's place, and putting one there.
  page: PageState | null;
  setPage: (page: PageState | null) => void;
  // What covers the whole client gives way to the tab pressed.
  uncover: () => void;
  // Opens the general channel, where none is open yet: the messenger was
  // opened at a page of its own (the to-dos, the admin pages).
  openSome: () => void;
  // What is beside a list over the whole width closes (useSplit.ts).
  alone: () => void;
}) {
  const { dms, activity, files, todos, tools } = o;
  const tab: RailTab = todos.on ? "todos" : tools.on ? "tools" : files.on ? "files" : activity.on ? "activity" : dms.on ? "dms" : "home";
  const clearPage = () => o.setPage(null);
  // Where Home was when another tab came on: its conversation, and the page
  // over it — nothing yet as the messenger opens at that tab.
  const leaveHome = () => {
    if (tab === "home" && (o.current() || o.page)) keep(HOME_AT, JSON.stringify({ at: o.current()?.id, page: keptPage(o.page) }));
  };
  // To-dos, Files or the tools: its list in the sidebar's place, its own view beside.
  const views = { todos, files, tools };
  const hideViews = () => Object.values(views).forEach((view) => view.hide());
  const showView = (tab: keyof typeof views) => {
    leaveHome();
    dms.hide();
    activity.hide();
    clearPage();
    hideViews();
    views[tab].show();
  };
  const showTodos = () => showView("todos");
  // A canvas or a list opens beside the files where they are on, else over
  // what is.
  const toGiven = () => {
    if (!files.on) hideViews();
  };
  // The canvas or the list open among the files stays with them.
  const leave = () => {
    o.uncover();
    if (files.on) clearPage();
    hideViews();
  };
  // DMs: its list in the sidebar's place, beside it the conversation it was
  // left at — as Slack's, across visits —, or a new message before any.
  const showDms = (at: Conversation | null, page?: PageState) => {
    leaveHome();
    leave();
    activity.hide();
    dms.show();
    if (at && at.id !== o.current()?.id) o.open(at);
    if (page || at) o.setPage(page ?? null);
    else if (!o.current() || o.current()?.kind === "channel") o.setPage({ kind: "compose" });
  };
  // The activity over the whole width, alone until something in it is opened beside.
  const showList = (tab: "dms" | "activity") => {
    if (tab === "dms") {
      const left = kept(DMS_AT);
      return dms.on ? leave() : showDms(left ? o.placeOf(left) : null);
    }
    leaveHome();
    leave();
    dms.hide();
    activity.show();
    clearPage();
    o.alone();
  };
  useEffect(() => {
    const at = o.current();
    if (dms.on && at && at.kind !== "channel" && !o.page) keep(DMS_AT, at.id);
  }, [dms.on, o.current()?.id, o.page]);
  // A tab asked for from elsewhere (a "/" line: all your DMs, mentions, files, apps).
  useLive((event) => {
    if (event.type !== "open_rail") return;
    if (event.tab === "home") showHome();
    else if (event.tab === "dms" || event.tab === "activity") showList(event.tab);
    else if (event.tab === "files" || event.tab === "tools") showView(event.tab);
  });
  // Home's own list in the sidebar's place, whatever is beside it.
  const atHome = () => {
    hideViews();
    dms.hide();
    activity.hide();
    keep(HOME_AT, null);
  };
  const showHome = () => {
    const back = tab === "home" ? null : keptJSON<{ at?: string; page?: PageState } | null>(HOME_AT, null);
    const at = back?.at ? o.placeOf(back.at) : null;
    leave();
    atHome();
    if (at && at.id !== o.current()?.id) o.open(at);
    else if (!o.current()) o.openSome();
    if (back) o.setPage(back.page ?? null);
  };
  const due = o.todoList.filter((one) => !one.done && one.due && one.due * 1000 <= Date.now()).length;
  // What the frame takes of the rail.
  const frame = {
    tab,
    onTodos: showTodos,
    onHome: showHome,
    onDms: () => showList("dms"),
    onActivity: () => showList("activity"),
    onFiles: () => showView("files"),
    onTools: () => showView("tools"),
    badges: { activity: activity.unread, todos: due },
    list: todos.list ?? tools.list ?? files.list ?? activity.list ?? dms.list,
    listWidth: dms.on ? 520 : files.on || tools.on ? 300 : todos.width,
    onListWidth: todos.setWidth,
    onCloseView: todos.on ? todos.close : undefined,
  };
  return { showTodos, showDms, showList, showView, showHome, atHome, hideViews, toGiven, frame };
}
