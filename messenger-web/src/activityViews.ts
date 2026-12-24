// What the activity's list is picked by: the kinds of its items, people or apps
// alone, the reader's VIPs, some conversations, unread or cleared ones; its own
// tabs, each picking some kinds, and the views the reader made beside them,
// kept with their preferences so every device of theirs has them.
import { randomUUID } from "@leafen/shared-web/browserCrypto";

import { setMyPref, useMyPref } from "./myPrefs";
import type { Section } from "./useSections";
import type { Word, Words } from "./words";

export type ViewFilter = { unread: boolean; from: "" | "people" | "apps"; kinds: string[]; vips: boolean; cleared: boolean; places: string[] };
export type ActivityView = ViewFilter & { id: string; name: string; emoji: string; made: "" | Suggested };
export type Suggested = "unread" | "reactions" | "starred";

const NONE: ViewFilter = { unread: false, from: "", kinds: [], vips: false, cleared: false, places: [] };

/** The filter's kinds, by the feed's own names; a mention's parts under it, the reader by name first. */
export const MENTION_PARTS: [string, Word | "", string[]][] = [
  ["at_user", "", ["at_user", "canvas_mention"]],
  ["at_channel", "mentionChannel", ["at_channel", "at_everyone"]],
  ["keyword", "keywords", ["keyword"]],
];
export const MENTION_KINDS = MENTION_PARTS.flatMap(([, , kinds]) => kinds);
export const KINDS: [string, Word, string[]][] = [
  ["dm", "dms", ["dm"]],
  ["mentions", "mentions", MENTION_KINDS],
  ["thread_v2", "threads", ["thread_v2"]],
  ["channel_post", "allPostsChannels", ["channel_post"]],
  ["message_reaction", "reactions", ["message_reaction"]],
  ["internal_channel_invite", "invitations", ["internal_channel_invite"]],
  ["app", "apps", ["app"]],
  ["reminder", "reminders", ["reminder"]],
];

/** The list's own tabs. */
export const TABS: { id: string; word: Word; filter: ViewFilter }[] = [
  { id: "all", word: "all", filter: NONE },
  { id: "dm", word: "dms", filter: { ...NONE, kinds: ["dm"] } },
  { id: "mentions", word: "mentions", filter: { ...NONE, kinds: MENTION_KINDS } },
  { id: "threads", word: "threads", filter: { ...NONE, kinds: ["thread_v2"] } },
];

const SUGGESTIONS: Record<Suggested, { word: Word; filter: ViewFilter }> = {
  unread: { word: "unreadOnly", filter: { ...NONE, unread: true } },
  reactions: { word: "reactions", filter: { ...NONE, kinds: ["message_reaction"] } },
  starred: { word: "starredSection", filter: { ...NONE, places: ["section:stars"] } },
};

/** Whether every one of some kinds is picked, and picking them or letting them go. */
export const hasKinds = (filter: ViewFilter, kinds: string[]) => kinds.every((kind) => filter.kinds.includes(kind));
export const withKinds = (filter: ViewFilter, kinds: string[], on: boolean): ViewFilter => {
  const rest = filter.kinds.filter((kind) => !kinds.includes(kind));
  return { ...filter, kinds: on ? [...rest, ...kinds] : rest };
};

const same = (one: string[], other: string[]) => one.length === other.length && one.every((each) => other.includes(each));
export const sameFilter = (one: ViewFilter, other: ViewFilter) =>
  one.unread === other.unread && one.from === other.from && one.vips === other.vips && one.cleared === other.cleared && same(one.kinds, other.kinds) && same(one.places, other.places);

/** How many choices a filter holds, as its button says. */
export const countOf = (filter: ViewFilter) =>
  [...KINDS.filter(([kind]) => kind !== "mentions"), ...MENTION_PARTS].filter(([, , kinds]) => hasKinds(filter, kinds)).length
  + [filter.from, filter.vips, filter.cleared].filter(Boolean).length + filter.places.length;

/** What the feed is asked for by a filter. A section's conversations are those in it now; one with none has no items. */
export function asked(filter: ViewFilter, sections: Section[]) {
  const channels = filter.places.flatMap((place) => {
    const id = place.startsWith("section:") ? place.slice(8) : "";
    return id ? (sections.find((one) => one.id === id || one.type === id)?.ids ?? []) : [place];
  });
  return {
    types: filter.kinds.join(","), unread_only: filter.unread ? "1" : "", cleared: filter.cleared ? "1" : "", from: filter.from, vips: filter.vips ? "1" : "",
    channels: filter.places.length ? [...new Set(channels)].join(",") || "none" : "",
  };
}

/** What a view is called: by its own name, or, never named, by what it was made from. */
export const viewName = (t: Words, view: Pick<ActivityView, "name" | "made">) => view.name || (view.made ? t(SUGGESTIONS[view.made].word) : "");

const keep = (views: ActivityView[]) => setMyPref("activity_views", views.length ? JSON.stringify(views) : "");

export function useActivityViews() {
  const kept = useMyPref("activity_views");
  let views: ActivityView[] = [];
  try {
    views = kept ? (JSON.parse(kept) as Partial<ActivityView>[]).map((one) => ({ ...NONE, id: "", name: "", emoji: "", made: "" as const, ...one, kinds: one.kinds ?? [], places: one.places ?? [] })) : [];
  } catch {
    // Not views; there are none to show.
  }
  return {
    views,
    /** Those offered, but for the ones made already. */
    offered: (["unread", "reactions", "starred"] as const).filter((made) => !views.some((one) => one.made === made)),
    /** Makes one, at the end; its ID, "" where it wasn't kept. */
    make: async (view: Omit<ActivityView, "id">) => {
      const id = randomUUID().slice(0, 8);
      return (await keep([...views, { ...view, id }])) ? id : "";
    },
    suggest: (made: Suggested): Omit<ActivityView, "id"> => ({ ...SUGGESTIONS[made].filter, name: "", emoji: "", made }),
    change: (id: string, change: Partial<ActivityView>) => keep(views.map((one) => (one.id === id ? { ...one, ...change } : one))),
    remove: (id: string) => keep(views.filter((one) => one.id !== id)),
  };
}

/** What a view being made starts from. */
export const newView = (filter: ViewFilter = NONE): Omit<ActivityView, "id"> => ({ ...filter, name: "", emoji: "", made: "" });
