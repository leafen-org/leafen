// The rail's tabs as one, as Slack's: Home, DMs, Activity, Files, To-dos and
// Agents and tools —
// which is on, what stands in the sidebar's place and how wide, the
// badges, and moving between them (Home comes back to where it was before
// To-dos came on). The toast says something for a while (a reminder set:
// with the way to the to-dos).
import { useRef, useState } from "react";

import { whyWords } from "./FailedLine";
import { useLive } from "./liveBus";
import type { useActivityTab } from "./ActivityTab";
import type { useDmsTab } from "./DmsTab";
import type { useFilesTab } from "./FilesTab";
import type { Conversation } from "./Frame";
import type { RailTab } from "./Rail";
import type { useTodosTab } from "./TodosTab";
import type { useWorkflowsTab } from "./workflow/WorkflowsTab";
import type { Todo } from "./useTodos";
import type { Words } from "./words";

/** What other parts say to the reader at the corner: something asked of the
 * server that it refused (act.ts), a VIP put on or taken off. */
export function useTold(t: Words, names: Record<string, string>, say: (text: string) => void, failed: (text: string) => void) {
  useLive((event) => {
    if (event.type === "vip_changed" && typeof event.user === "string") say(t(event.on ? "vipAddedToast" : "vipRemovedToast", { name: names[event.user] ?? event.user }));
    if (event.type === "refused") failed(whyWords(t, String(event.why ?? "network"), String(event.detail ?? "")));
  });
}

export function useToast() {
  const [toast, setToast] = useState<{ text: string; view?: boolean; failed?: boolean } | null>(null);
  const timer = useRef(0);
  const show = (next: { text: string; view?: boolean; failed?: boolean }) => {
    setToast(next);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setToast(null), 6000);
  };
  return {
    toast,
    say: (text: string, view = false) => show({ text, view }),
    // What couldn't be done, with no mark of something done.
    sayFailed: (text: string) => show({ text, failed: true }),
    clear: () => setToast(null),
  };
}

export function useRail(o: {
  dms: ReturnType<typeof useDmsTab>;
  activity: ReturnType<typeof useActivityTab>;
  files: ReturnType<typeof useFilesTab>;
  todos: ReturnType<typeof useTodosTab>;
  tools: ReturnType<typeof useWorkflowsTab>;
  todoList: Todo[];
  current: () => Conversation | null;
  open: (conversation: Conversation) => void;
  clearPage: () => void;
  // What covers the whole client gives way to the tab pressed.
  uncover: () => void;
  // Opens the general channel, where none is open yet: the messenger was
  // opened at a page of its own (the to-dos, the admin pages).
  openSome: () => void;
}) {
  const { dms, activity, files, todos, tools } = o;
  // Where Home was when a tab with a view of its own came on, to come back to.
  const home = useRef<Conversation | null>(null);
  // To-dos, Files or the tools: its list in the sidebar's place, its own view beside.
  const views = { todos, files, tools };
  const hideViews = () => Object.values(views).forEach((view) => view.hide());
  const showView = (tab: keyof typeof views) => {
    if (!todos.on && !files.on && !tools.on) home.current = o.current();
    dms.hide();
    activity.hide();
    o.clearPage();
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
    if (files.on) o.clearPage();
    hideViews();
  };
  // DMs or Activity: its list in the sidebar's place, a conversation beside.
  const showList = (tab: "dms" | "activity") => {
    leave();
    (tab === "dms" ? activity : dms).hide();
    (tab === "dms" ? dms : activity).show();
    if (!o.current()) o.openSome();
  };
  // A tab asked for from elsewhere (a "/" line: all your DMs, mentions, files, apps).
  useLive((event) => {
    if (event.type !== "open_rail") return;
    if (event.tab === "dms" || event.tab === "activity") showList(event.tab);
    else if (event.tab === "files" || event.tab === "tools") showView(event.tab);
  });
  const showHome = () => {
    leave();
    dms.hide();
    activity.hide();
    const back = home.current;
    home.current = null;
    if (back && back.id !== o.current()?.id) o.open(back);
    else if (!o.current()) o.openSome();
  };
  const tab: RailTab = todos.on ? "todos" : tools.on ? "tools" : files.on ? "files" : activity.on ? "activity" : dms.on ? "dms" : "home";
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
    listWidth: dms.on || activity.on ? 520 : files.on || tools.on ? 300 : todos.width,
    onListWidth: todos.setWidth,
    onCloseView: todos.on ? todos.close : undefined,
  };
  return { showTodos, showList, showHome, hideViews, toGiven, frame };
}
