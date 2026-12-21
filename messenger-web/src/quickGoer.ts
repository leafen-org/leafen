// Where ⌘K's box leads: a conversation, the to-dos, a page or a search. On a
// phone a conversation chosen fills the screen, as one pressed in the list does.
import type { Conversation } from "./Frame";
import type { PageState } from "./Pages";
import { goIn } from "./phone";
import type { QuickPlace } from "./QuickSearch";

export const quickGoer = (o: { open: (conversation: Conversation) => void; todos: () => void; search: (text: string) => void; setPage: (page: PageState) => void }) => (place: QuickPlace) => {
  if (place.kind === "channel" || place.kind === "group" || place.kind === "person") goIn();
  if (place.kind === "todos") o.todos();
  else if (place.kind === "search") o.search(place.text);
  else if (place.kind === "page") o.setPage(place.page === "directory" ? { kind: "directory", tab: "people" } : { kind: place.page });
  else if (place.kind === "channel") o.open({ kind: "channel", id: place.channel.id, name: place.channel.name, members: 0 });
  else if (place.kind === "group") o.open({ kind: "group", id: place.group.id, people: place.group.people, name: place.group.name });
  else o.open({ kind: "dm", id: place.person.id, person: place.person });
};
