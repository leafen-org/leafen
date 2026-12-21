// The browser tab's title, as Slack's: where the reader is, the workspace,
// and how many wait for them — mentions, and what was said to them directly
// —, so a tab behind others says so.
import { useEffect, useSyncExternalStore } from "react";

import { tellTab } from "@leafen/shared-web/tabState";

import { partWord, type AdminPart } from "./admin/parts";
import type { Channel, Conversation, Group, Person } from "./Frame";
import { useNamed } from "./hidePeople";
import type { PageState } from "./Pages";
import type { Word, Words } from "./words";

const PAGE_WORDS: Record<Exclude<PageState["kind"], "given">, Word> = {
  // Slack's names no page of its own for it.
  directory: "home", threads: "threads", unreads: "unreadsTitle", huddles: "huddles", saved: "saved", compose: "newMessage", outbox: "recentOutbox",
};

/** What the tab calls a page opened over a conversation, undefined for a conversation itself. */
export const pageWord = (t: Words, page: PageState | null) => (page && page.kind !== "given" ? t(PAGE_WORDS[page.kind]) : undefined);

/** What the tab calls the admin pages while one of their parts is open over everything: that part. */
export const adminWord = (t: Words, part: AdminPart | "") => (part ? t(partWord(part)) : undefined);

// The name of a canvas or a list open on a page of its own: the tab is called
// by it, as Slack's ("Synthetic List - <workspace> - …").
let given = "";
const told = new Set<() => void>();
const tell = () => told.forEach((one) => one());

/** Calls the tab by a canvas's or a list's name while it is open alone. */
export function useGivenTitle(title: string | undefined) {
  useEffect(() => {
    if (title === undefined) return;
    given = title;
    tell();
    return () => {
      given = "";
      tell();
    };
  }, [title]);
}

/** The name of the canvas or the list open alone, "" for none. */
export const useGivenName = () => useSyncExternalStore((change) => (told.add(change), () => void told.delete(change)), () => given);

export function useTabTitle(o: { t: Words; language: string; workspace: string; current: Conversation | null; page: string | undefined; channels: Channel[]; people: Person[]; groups: Group[] }) {
  const { t, workspace, current } = o;
  // A conversation as its tab calls it: one the reader hid unnamed, as Slack's (hidePeople.tsx).
  const naming = useNamed(t, o.language);
  const named = useGivenName();
  const page = named || o.page;
  const sum = (all: number[]) => all.reduce((count, one) => count + one, 0);
  const waiting = sum(o.channels.map((one) => one.mentions ?? 0)) + sum(o.people.map((one) => one.unread ?? 0)) + sum(o.groups.map((one) => one.unread ?? 0));
  const place = page ?? (current ? t(current.kind === "channel" ? "titleChannel" : "titleDirect", { name: naming.conversation(current) }) : "");
  const title = [place, workspace, waiting > 0 ? t(waiting === 1 ? "titleWaitingOne" : "titleWaiting", { count: waiting }) : "", t("appName")].filter(Boolean).join(" - ");
  useEffect(() => {
    document.title = title;
  }, [title]);
  useEffect(() => tellTab({ unread: waiting }), [waiting]);
}
