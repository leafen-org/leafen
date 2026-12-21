// How a screen reader says a message one has gone to by the keys, as Slack's:
// its parts one after another — who sent it, its words, a picture's, when,
// how many reactions, replies, links and files it has, and how it stands —
// in the order the reader chose, those they turned off left out (환경설정 ›
// 접근성 › 스크린 리더 › "메시지 세부 정보 표시", ReadingPreferences.tsx).
import { useContext, useState, type FocusEvent, type HTMLAttributes } from "react";

import { KitPlaceContext } from "./kit/screen";
import { when, type ShownMessage } from "./Message";
import { plainLines } from "./mrkdwn";
import { clockShape, useMyPref } from "./myPrefs";
import { linksIn } from "./serviceLinks";
import type { Words } from "./words";

/** The parts, in the order they come. */
export const READ_PARTS = ["sender", "text", "alt", "time", "reactions", "replies", "links", "files", "draft", "pinned", "edited", "saved", "also", "root", "agent"] as const;
export type ReadPart = (typeof READ_PARTS)[number];
/** Those that may be moved and not turned off. */
export const FIXED_PARTS: readonly ReadPart[] = ["sender", "text"];

const isPart = (name: string): name is ReadPart => (READ_PARTS as readonly string[]).includes(name);

/** The reader's order, each part said or not: kept as the parts' names,
 * "-" before one not said; a part it doesn't name comes at its end. */
export function partsOf(kept: string): { part: ReadPart; said: boolean }[] {
  const named = kept.split(",").flatMap((one) => {
    const part = one.replace(/^-/, "");
    return isPart(part) ? [{ part, said: !one.startsWith("-") || FIXED_PARTS.includes(part) }] : [];
  });
  return [...named, ...READ_PARTS.filter((part) => !named.some((one) => one.part === part)).map((part) => ({ part, said: true }))];
}

/** Keeps an order, "" for the one it comes in. */
export function keptParts(parts: { part: ReadPart; said: boolean }[]): string {
  const line = parts.map((one) => (one.said ? "" : "-") + one.part).join(",");
  return line === READ_PARTS.join(",") ? "" : line;
}

/** What is known of a message beside itself. */
export type ReadOf = {
  t: Words;
  language: string;
  names: Record<string, string>;
  who: string;
  me: string;
  draft?: boolean;
  todo?: boolean;
  root?: ShownMessage;
  agent?: boolean;
};

const said: Record<ReadPart, (message: ShownMessage, of: ReadOf) => string> = {
  sender: (_, { who }) => `${who}:`,
  text: (message, { t, names }) => (message.subtype === "tombstone" ? t("deleted") : plainLines(message.text, names)),
  alt: (message, { t }) => (message.files ?? []).filter((file) => file.mimetype.startsWith("image/")).map((file) => t("readAltIs", { words: file.alt || t("readAltNone") })).join(" "),
  time: (message, { language }) => `${new Intl.DateTimeFormat(language, clockShape()).format(when(message.ts))}.`,
  reactions: (message, { t }) => counted(t, "readOneReaction", "readReactions", (message.reactions ?? []).reduce((sum, one) => sum + one.count, 0)),
  replies: (message, { t }) => counted(t, "readOneReply", "readReplies", message.replyCount ?? 0),
  links: (message, { t }) => counted(t, "readOneLink", "readLinks", linksIn(message.text, message.blocks).length),
  files: (message, { t }) => counted(t, "readOneFile", "readFiles", (message.files?.length ?? 0) + (message.shared ? 1 : 0)),
  draft: (_, { t, draft }) => (draft ? t("readDraft") : ""),
  pinned: (message, { t, me, names }) => (!message.pinnedBy ? "" : message.pinnedBy === me ? t("readPinnedByMe") : t("readPinnedBy", { name: names[message.pinnedBy] ?? "" })),
  edited: (message, { t }) => (message.edited ? t("readEdited") : ""),
  saved: (message, { t, todo }) => (message.saved || todo ? t("readSaved") : ""),
  also: (message, { t }) => (message.subtype === "thread_broadcast" ? t("readAlso") : ""),
  // As the line over it shows it (Broadcast.tsx): none of a first message deleted or hidden by a rule.
  root: (message, { t, names, root }) => (message.subtype === "thread_broadcast" && root && root.subtype !== "tombstone" && !root.hidden ? t("readRoot", { words: plainLines(root.text, names) }) : ""),
  agent: (_, { t, agent }) => (agent ? t("readAgent") : ""),
};

function counted(t: Words, one: "readOneReaction" | "readOneReply" | "readOneLink" | "readOneFile", many: "readReactions" | "readReplies" | "readLinks" | "readFiles", count: number): string {
  return count === 0 ? "" : count === 1 ? t(one) : t(many, { count });
}

/** The message as it is said, in the order kept. */
export const sayMessage = (message: ShownMessage, of: ReadOf, kept: string): string =>
  partsOf(kept).filter((one) => one.said).map(({ part }) => said[part](message, of)).filter(Boolean).join(" ");

/** What a message is called while the keys are on it, undefined while they
 * are not — worked out for that one alone —, and what hears them come and go. */
export function useMessageName(message: ShownMessage, of: ReadOf): [string | undefined, Pick<HTMLAttributes<HTMLElement>, "onFocus" | "onBlur">] {
  const kept = useMyPref("message_reading");
  const apps = useContext(KitPlaceContext)?.offers.apps ?? [];
  const [on, setOn] = useState(false);
  const own = (event: FocusEvent) => event.target === event.currentTarget;
  const agent = () => Boolean(message.bot) && apps.some((one) => one.bot_user === message.user && Boolean(one.agent));
  return [on ? sayMessage(message, { ...of, agent: agent() }, kept) : undefined, { onFocus: (event) => own(event) && setOn(true), onBlur: (event) => own(event) && setOn(false) }];
}
