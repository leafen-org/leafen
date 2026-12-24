// The browser tab's title: where the reader is, the workspace, and how many
// items of their activity are unread, as the rail's badge says — each mention,
// a direct message's or a thread's conversation once —, so a tab behind others
// says so.
import { useEffect, useSyncExternalStore } from "react";

import { tellTab } from "@leafen/shared-web/tabState";

import { partWord, type AdminPart } from "./admin/parts";
import type { Conversation } from "./Frame";
import { useNamed } from "./hidePeople";
import type { PageState } from "./Pages";
import type { Word, Words } from "./words";

const PAGE_WORDS: Record<Exclude<PageState["kind"], "given">, Word> = {
  // No page of its own is named for it.
  directory: "home", threads: "threads", unreads: "unreadsTitle", huddles: "huddles", saved: "saved", compose: "newMessage", outbox: "recentOutbox", sessions: "agentSessions",
};

/** What the tab calls a page opened over a conversation, undefined for a conversation itself. */
export const pageWord = (t: Words, page: PageState | null) => (page && page.kind !== "given" ? t(page.kind === "compose" && page.closed ? "dms" : PAGE_WORDS[page.kind]) : undefined);

/** What the tab calls the admin pages while one of their parts is open over everything: that part. */
export const adminWord = (t: Words, part: AdminPart | "") => (part ? t(partWord(part)) : undefined);

// The name of a canvas or a list open on a page of its own: the tab is called
// by it ("Synthetic List - <workspace> - …").
let given = "";
const told = new Set<() => void>();
const tell = () => told.forEach((one) => one());

/** Calls the tab by a canvas's or a list's name while it is open alone, or by what a page over everything asks. */
export function useGivenTitle(title: string | undefined) {
  useEffect(() => {
    if (title === undefined) return;
    // One over another (an app asking to be let in) gives the name back as it goes.
    const under = given;
    given = title;
    tell();
    return () => {
      given = under;
      tell();
    };
  }, [title]);
}

/** The name of the canvas or the list open alone, "" for none. */
export const useGivenName = () => useSyncExternalStore((change) => (told.add(change), () => void told.delete(change)), () => given);

export function useTabTitle(o: { t: Words; language: string; workspace: string; current: Conversation | null; page: string | undefined; waiting: number }) {
  const { t, workspace, current, waiting } = o;
  // A conversation as its tab calls it: one the reader hid unnamed (hidePeople.tsx).
  const naming = useNamed(t, o.language);
  const named = useGivenName();
  const page = named || o.page;
  const place = page ?? (current ? t(current.kind === "channel" ? "titleChannel" : "titleDirect", { name: naming.conversation(current) }) : "");
  const title = [place, workspace, waiting > 0 ? t("titleWaiting", { count: waiting }) : "", t("appName")].filter(Boolean).join(" - ");
  useEffect(() => {
    document.title = title;
  }, [title]);
  useEffect(() => tellTab({ unread: waiting }), [waiting]);
}
