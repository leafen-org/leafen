// A conversation's two lists of workflows, as Slack's: those it features —
// its message box's buttons — and those bookmarked in its Workflows tab.
// Each is read once for every screen that shows it (the tab, the tab row,
// the message box, the details), kept for the conversation's next opening so
// its box is drawn at once as it was, and read again as the live line says
// it changed.
import { useEffect, useSyncExternalStore } from "react";

import { act } from "../act";
import { callMethod } from "../api";
import { listen } from "../liveBus";

export type ChannelList = "featured" | "bookmarked";

/** A workflow in a list; one of another server's is at its origin. */
export type Listed = { id: string; title: string; workflow_id: string; description: string; origin?: string; trigger?: string };

// Each list's methods and the key its answer comes under.
const METHODS: Record<ChannelList, [string, string]> = {
  featured: ["workflows.featured", "featured_workflows"],
  bookmarked: ["workflows.bookmarks", "bookmarked_workflows"],
};

/** How many workflows a list holds, as Slack's. */
export const MOST_LISTED = 15;

type Kept = { items: Listed[]; known: boolean; why: string };
const NONE: Kept = { items: [], known: false, why: "" };
const kept = new Map<string, Kept>();
const reading = new Map<string, Promise<void>>();
const watchers = new Set<() => void>();
let stop: (() => void) | null = null;

const keyOf = (list: ChannelList, channel: string) => `${list} ${channel}`;
const told = () => watchers.forEach((one) => one());

function read(list: ChannelList, channel: string): Promise<void> {
  const key = keyOf(list, channel);
  const going = reading.get(key);
  if (going) return going;
  const read = callMethod(`${METHODS[list][0]}.list`, { channel_ids: channel })
    .then((answer) => {
      const items = answer.ok ? (answer[METHODS[list][1]] as { triggers: Listed[] }[] | undefined)?.[0]?.triggers ?? [] : null;
      const old = kept.get(key) ?? NONE;
      kept.set(key, items ? { items, known: true, why: "" } : { ...old, why: String(answer.error ?? "network") });
    })
    .finally(() => {
      reading.delete(key);
      told();
    });
  reading.set(key, read);
  return read;
}

// What the live line says changed is read again where it is shown, and
// read when next shown elsewhere: a workflow's change (its name, it gone)
// may be in any list.
const shown = new Map<string, number>();
function stale(key: string) {
  const [list, channel] = key.split(" ") as [ChannelList, string];
  if (shown.get(key)) return void read(list, channel);
  const old = kept.get(key);
  if (old) kept.set(key, { ...old, known: false });
}

function heard(event: { type: string; channel?: unknown }) {
  for (const list of ["featured", "bookmarked"] as ChannelList[]) {
    const key = keyOf(list, String(event.channel));
    if (event.type === `${list}_workflows_changed` && kept.has(key)) stale(key);
  }
  if (event.type === "workflows_changed") [...kept.keys()].forEach(stale);
}

function watch(onChange: () => void) {
  watchers.add(onChange);
  stop ??= listen(heard);
  return () => void watchers.delete(onChange);
}

/** One of a conversation's lists, as it was last read, read when first
 * asked for; "" for none. */
export function useChannelList(list: ChannelList, channel: string): Kept & { again: () => void } {
  const key = channel ? keyOf(list, channel) : "";
  const now = useSyncExternalStore(watch, () => (key ? kept.get(key) ?? NONE : NONE));
  useEffect(() => {
    if (!key) return;
    shown.set(key, (shown.get(key) ?? 0) + 1);
    if (!kept.get(key)?.known) void read(list, channel);
    return () => void shown.set(key, (shown.get(key) ?? 1) - 1);
  }, [key, list, channel]);
  return { ...now, again: () => void read(list, channel) };
}

/** Changes a conversation's list — add, remove — shown at once, the server's
 * answer after it: refused, it goes back as it was. */
export async function changeList(list: ChannelList, channel: string, how: "add" | "remove", one: Listed): Promise<boolean> {
  const key = keyOf(list, channel);
  const before = kept.get(key);
  if (before?.known) {
    const items = how === "add" ? [...before.items.filter((item) => item.id !== one.id), one] : before.items.filter((item) => item.id !== one.id);
    kept.set(key, { ...before, items });
    told();
  }
  const went = await act(`${METHODS[list][0]}.${how}`, { channel_id: channel, trigger_ids: one.id });
  if (!went && before) {
    kept.set(key, before);
    told();
  }
  void read(list, channel);
  return went;
}
