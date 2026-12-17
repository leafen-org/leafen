// What menus anywhere on the screen ask to open, opened by the App: a new
// message or channel, a place of late, another day, the search at some
// words.
import type { Address } from "./address";
import { callMethod, list } from "./api";
import type { Conversation } from "./Frame";
import { useLive } from "./liveBus";
import type { PageState } from "./Pages";
import type { Recent } from "./QuickSearch";
import type { RawMessage } from "./raw";
import type { useHistory } from "./useHistory";

export function useOpeners(o: {
  current: () => Conversation | null;
  history: ReturnType<typeof useHistory>;
  placeOf: (id: string) => Conversation | null;
  open: (conversation: Conversation) => void;
  setPage: (page: PageState | null) => void;
  newChannel: () => void;
  shortcuts: () => void;
  search: (words: string) => void;
  goTo: (channel: string, ts: string) => void;
  go: (address: Address) => void;
}) {
  // The first message of the open conversation from a time on, or its newest.
  const toDay = async (at: string) => {
    const channel = o.current()?.id;
    if (!channel) return;
    if (at === "newest") return void o.history.first(channel);
    const answer = await callMethod("conversations.history", { channel, oldest: at === "beginning" ? "0.000001" : `${Math.floor(Number(at))}.000000`, limit: "1" });
    const [first] = list<RawMessage>(answer, "messages") ?? [];
    if (o.current()?.id !== channel) return;
    if (first) o.goTo(channel, first.ts);
    else void o.history.first(channel);
  };
  useLive((event) => {
    if (event.type === "open_compose") o.setPage({ kind: "compose" });
    else if (event.type === "new_channel") o.newChannel();
    else if (event.type === "open_shortcuts") o.shortcuts();
    else if (event.type === "open_directory") o.setPage({ kind: "directory", tab: event.tab === "channels" || event.tab === "outside" ? event.tab : "people" });
    else if (event.type === "open_day") void toDay(String(event.at));
    else if (event.type === "open_search") o.search(String(event.words ?? ""));
    else if (event.type === "open_message") {
      const conversation = o.placeOf(String(event.channel));
      if (!event.ts) return conversation && o.open(conversation);
      o.go({ kind: "message", channel: String(event.channel), ts: String(event.ts), thread: String(event.thread ?? "") || undefined });
    } else if (event.type === "open_recent") {
      const place = event.place as Recent;
      if (place.kind === "page") return o.setPage(place.page === "directory" ? { kind: "directory", tab: "people" } : { kind: place.page });
      const conversation = o.placeOf(place.id);
      if (conversation) o.open(conversation);
    }
  });
}
