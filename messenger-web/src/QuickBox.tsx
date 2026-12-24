// ⌘K's box as the app opens it: the sidebar's places, the installed apps,
// the to-dos past their time and the conversation open now, what is searched
// beginning with what a press asked for.
import type { ReactNode } from "react";

import { conversationName, type Conversation, type Person } from "./Frame";
import type { Offers } from "./kit/useOffers";
import { QuickSearch, type QuickPlace } from "./QuickSearch";
import { archivedPicks, type sidebarOf } from "./sidebar";
import type { Slash } from "./slash";
import type { Todo } from "./useTodos";
import type { Words } from "./words";

export function QuickBox(props: {
  t: Words;
  language: string;
  names: Record<string, string>;
  writers: Person[];
  placeName: (conversation: string) => string;
  sidebar: ReturnType<typeof sidebarOf>;
  apps: Offers["apps"];
  workflows: Slash[];
  todos: Todo[];
  current: Conversation | null;
  // null as ⌘K opens it, to go somewhere.
  start: string | null;
  // Whether what is found in the open conversation may show beside it.
  beside: boolean;
  below: (typed: string) => ReactNode;
  onOpen: (place: QuickPlace) => void;
  onClose: () => void;
}) {
  const { t, current, sidebar } = props;
  return (
    <QuickSearch
      t={t}
      language={props.language}
      names={props.names}
      writers={props.writers}
      placeName={props.placeName}
      channels={sidebar.channels}
      archived={archivedPicks()}
      people={sidebar.talks}
      groups={sidebar.groups}
      workflows={props.workflows}
      apps={props.apps.flatMap((app) => (app.is_installed && app.bot_user ? [{ id: app.bot_user, name: app.name, bot: true }] : []))}
      here={current ? {
        value: `<#${current.id}>`,
        label: t("searchInPlace", { place: conversationName(current) }),
        said: [`<#${current.id}>`, ...(current.kind === "channel" ? [`#${current.name}`, current.name] : current.kind === "dm" ? [`<@${current.person.id}>`] : [])],
      } : undefined}
      overdue={props.todos.filter((todo) => !todo.done && todo.due && todo.due * 1000 < Date.now()).length}
      currentID={current ? (current.kind === "dm" ? current.person.id : current.id) : undefined}
      start={props.start ?? undefined}
      jumps={props.start === null}
      beside={props.beside}
      below={props.below}
      onOpen={props.onOpen}
      onClose={props.onClose}
    />
  );
}
