// The rail's tabs together: each one's list and view, and which is on.
import { createElement, useEffect, useState } from "react";

import { useActivityTab } from "./ActivityTab";
import type { Address } from "./address";
import { useDmsTab } from "./DmsTab";
import { useFilesTab } from "./FilesTab";
import { openFile } from "./fileOpening";
import type { Channel, Conversation, Group, Person } from "./Frame";
import { broadcast } from "./liveBus";
import { ActivityPeek, DmsPeek, FilesPeek, TodosPeek, ToolsPeek, type Peek } from "./RailPeek";
import { useTodosTab } from "./TodosTab";
import type { ShownMessage } from "./Message";
import type { PageState } from "./Pages";
import { useRail } from "./useRail";
import type { Split } from "./useSplit";
import type { Offers } from "./kit/useOffers";
import type { useTodos } from "./useTodos";
import type { Words } from "./words";
import { useWorkflowsTab } from "./workflow/WorkflowsTab";

export function useRailTabs(o: {
  t: Words;
  language: string;
  me: Person | null;
  names: Record<string, string>;
  // Everyone who may be picked, and the sidebar's rows (and the channels a
  // picker offers).
  everyone: { id: string; name: string }[];
  sidebar: { channels: Channel[]; people: Person[]; groups: Group[]; picks: Channel[] };
  todos: ReturnType<typeof useTodos>;
  // The open conversation as shown, and as it is now.
  shown: Conversation | null;
  current: () => Conversation | null;
  placeName: (id: string) => string;
  // The workspace's name, and its ID.
  place: string;
  team: string;
  open: (conversation: Conversation) => void;
  go: (address: Address) => void;
  goTo: (channel: string, ts: string) => void;
  placeOf: (id: string) => Conversation | null;
  // The page in the conversation's place, and putting one there.
  page: PageState | null;
  setPage: (page: PageState | null) => void;
  uncover: () => void;
  split: Split;
  forward: (message: ShownMessage, channel: string) => void;
  mute: (channel: string) => void;
  loadSaved: () => Promise<void>;
  say: (text: string) => void;
  offers: Offers;
}) {
  const { t, language, me, names, sidebar, placeName } = o;
  // The canvas or the list open as a page, "canvas:F…", or "".
  const given = o.page?.kind === "given" ? o.page.view : "";
  // The DMs tab: its list in the sidebar's place, the picked conversation beside.
  const dms = useDmsTab({ t, language, me, names, current: o.shown, groups: sidebar.groups, people: sidebar.people, open: o.open, onCompose: () => o.setPage({ kind: "compose" }) });
  const activity = useActivityTab({
    t,
    language,
    me: me?.id ?? "",
    names,
    placeName,
    goTo: (channel, ts, thread) => o.go(ts ? { kind: "message", channel, ts, thread } : { kind: "conversation", id: channel }),
    toast: o.say,
    mute: o.mute,
    split: o.split,
    todos: o.todos,
    forward: o.forward,
  });
  const todos = useTodosTab({ t, language, todos: o.todos, me, names, people: o.everyone, placeName, goTo: o.goTo, goHome: o.goTo, loadSaved: o.loadSaved, toast: o.say });
  const files = useFilesTab({ t, language, me: me?.id ?? "", names, open: given.slice(given.indexOf(":") + 1), clearPage: () => o.setPage(null) });
  const tools = useWorkflowsTab({ t, language, people: o.everyone, names, channels: sidebar.channels, picks: sidebar.picks, say: o.say, offers: o.offers, place: o.place,
    me: me?.id ?? "", team: o.team,
    onTalk: (bot, name) => o.open({ kind: "dm", id: bot, person: { id: bot, name: names[bot] ?? name, bot: true } }) });
  const rail = useRail({ dms, activity, files, todos, tools, todoList: o.todos.todos, current: o.current, open: o.open, placeOf: o.placeOf, page: o.page, setPage: o.setPage, uncover: o.uncover,
    openSome: () => o.go({ kind: "none" }), alone: o.split.hide });
  // What a tab holds, over it while the pointer rests there; pressed, one of it opens on its tab.
  const { frame, showList, showView } = rail;
  // Opened once its tab is on, by the tab as it then is: where a thing opens
  // goes by the tab it is opened from.
  const [opening, setOpening] = useState<{ run: (now: { activity: typeof activity; todos: typeof todos }) => void } | null>(null);
  useEffect(() => opening?.run({ activity, todos }), [opening]);
  const peek: Peek = (tab, close) => {
    const at = (go: () => void, run: NonNullable<typeof opening>["run"]) => (close(), go(), setOpening({ run }));
    const shown = { t, language, me: me?.id ?? "", names, placeName };
    if (tab === "dms") return createElement(DmsPeek, { of: { t, language, me, names, groups: sidebar.groups, people: sidebar.people }, onOpen: (one) => (close(), rail.showDms(one)) });
    if (tab === "activity") return createElement(ActivityPeek, { ...shown, actions: { ...activity.actions, open: (feed) => at(() => showList("activity"), (now) => now.activity.actions.open(feed)) } });
    if (tab === "files") return createElement(FilesPeek, { t, language, onOpen: ({ id, kind, file }) => at(() => showView("files"), () =>
      kind !== "file" ? broadcast({ type: `open_${kind}`, file: id }) : file && openFile(file, names[file.user] ?? file.user, file.created ? new Date(file.created * 1000) : undefined)) });
    if (tab === "todos") return createElement(TodosPeek, { ...shown, todos: o.todos.todos, onOpen: (todo) => at(() => showView("todos"), (now) => now.todos.pickOne(todo)) });
    if (tab === "tools") return createElement(ToolsPeek, { t, onOpen: (id) => (close(), showView("tools"), tools.show(id)) });
    return null;
  };
  return { dms, activity, files, todos, tools, rail: { ...rail, frame: { ...frame, peek } } };
}
