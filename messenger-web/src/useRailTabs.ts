// The rail's tabs together: each one's list and view, and which is on.
import { useActivityTab } from "./ActivityTab";
import type { Address } from "./address";
import { useDmsTab } from "./DmsTab";
import { useFilesTab } from "./FilesTab";
import type { Channel, Conversation, Group, Person } from "./Frame";
import { useTodosTab } from "./TodosTab";
import { useRail } from "./useRail";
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
  compose: () => void;
  clearPage: () => void;
  // The canvas or the list open as a page, "canvas:F…", or "".
  given: string;
  uncover: () => void;
  mute: (channel: string) => void;
  loadSaved: () => Promise<void>;
  say: (text: string) => void;
  offers: Offers;
}) {
  const { t, language, me, names, sidebar, placeName } = o;
  // The DMs tab: its list in the sidebar's place, the picked conversation beside.
  const dms = useDmsTab({ t, language, me, names, current: o.shown, groups: sidebar.groups, people: sidebar.people, open: o.open, onCompose: o.compose });
  const activity = useActivityTab({
    t,
    language,
    me: me?.id ?? "",
    names,
    placeName,
    goTo: (channel, ts, thread) => o.go(ts ? { kind: "message", channel, ts, thread } : { kind: "conversation", id: channel }),
    toast: o.say,
    mute: o.mute,
  });
  const todos = useTodosTab({ t, language, todos: o.todos, me, names, people: o.everyone, placeName, goTo: o.goTo, goHome: o.goTo, loadSaved: o.loadSaved, toast: o.say });
  const files = useFilesTab({ t, language, me: me?.id ?? "", names, open: o.given.slice(o.given.indexOf(":") + 1), clearPage: o.clearPage });
  const tools = useWorkflowsTab({ t, language, people: o.everyone, names, channels: sidebar.channels, picks: sidebar.picks, say: o.say, offers: o.offers, place: o.place,
    me: me?.id ?? "", team: o.team,
    onTalk: (bot, name) => o.open({ kind: "dm", id: bot, person: { id: bot, name: names[bot] ?? name, bot: true } }) });
  const rail = useRail({ dms, activity, files, todos, tools, todoList: o.todos.todos, current: o.current, open: o.open, clearPage: o.clearPage, uncover: o.uncover, openSome: () => o.go({ kind: "none" }) });
  return { activity, files, todos, tools, rail };
}
