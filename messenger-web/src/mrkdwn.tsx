// A message's text in mrkdwn: &, < and > escaped, people named as <@U…>,
// everyone as <!here> and <!channel>, links as <https://…|label>. The composer
// writes it; a message shows it.
import type { ReactNode } from "react";
import { typedValues } from "@leafen/shared-web/typedValues";

import { ChannelMention } from "./ChannelMention";
import { channelWords, useChannelNames } from "./channelNames";
import { emojiChar, ownEmojiPicture } from "./emoji";
import { EmojiFace } from "./EmojiFace";
import { EMOJI_LETTER, emojiWritten } from "./emojiNames";
import { prefNow } from "./myPrefs";
import { GroupMention } from "./GroupMention";
import { messageAt } from "./messageLinks";
import { MessageMention } from "./MessageMention";
import { useMentionNames } from "./quick";
import { handleOf, inGroup, useUsergroups } from "./usergroups";
import { unseenName, UserMention } from "./UserMention";

/** The words a person typed, escaped as mrkdwn is, with the @names they picked from the list as its
 * mentions. */
export function toSlackText(typed: string, picked: Record<string, string>): string {
  let text = typed.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  // Longest names first, so "@Ada Admin" wins over "@Ada".
  const names = Object.keys(picked).sort((a, b) => b.length - a.length);
  for (const name of names) {
    const escaped = name.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
    text = text.split(`@${escaped}`).join(picked[name]);
  }
  return text;
}

function unescape(text: string): string {
  return withEmoji(text.replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&"));
}

/** Text with its :name: emoji shown as their characters. */
export function withEmoji(text: string): string {
  if (prefNow("emoji_plain") === "true") return text;
  return text.replace(emojiWritten(), (whole, name: string) => emojiChar(name) ?? whole);
}

const WRITTEN = new RegExp(`(:${EMOJI_LETTER}+:)`, "u");

/** Words with the workspace's own emoji in them drawn. */
export function Faces({ text }: { text: string }): ReactNode {
  return text.split(WRITTEN).map((part, at) =>
    at % 2 === 1 && ownEmojiPicture(part.slice(1, -1)) ? <EmojiFace key={at} name={part} /> : <Swatches key={at} text={part} />,
  );
}

/** A colour's hex value with a swatch of it beside (환경설정 › 메시지 및 미디어, on as it
 * comes). */
function Swatches({ text }: { text: string }): ReactNode {
  if (prefNow("color_swatches") === "false" || !/#[0-9a-fA-F]{6}\b/.test(text)) return text;
  return text.split(/(#[0-9a-fA-F]{6})\b/).map((part, at) =>
    at % 2 === 1 ? <span key={at} className="m-hex">{part}<span className="m-hex-swatch" style={{ background: part }} aria-hidden="true" /></span> : part,
  );
}

/** Whether a message's text calls on the reader: by name, by a group they
 * are in, everyone — but where they turned that off (everyone false) —, or
 * one of their keywords (환경설정 › 알림 — they act as mentions do: the
 * channel's badge counts them). */
export function mentions(text: string, user: string, everyone = true): boolean {
  if (text.includes(`<@${user}>`) || (everyone && /<!(here|channel|everyone)(\|[^>]*)?>/.test(text))) return true;
  if ([...text.matchAll(/<!subteam\^([^>|]+)/g)].some(([, group]) => inGroup(group, user))) return true;
  const lower = text.toLowerCase();
  return typedValues(prefNow("highlight_words")).some((word) => lower.includes(word.toLowerCase()));
}

/** A message's text drawn: mentions as chips (the reader's own and
 * everyone's highlighted), links as links. */
export function SlackText({ text, names: authors, me }: { text: string; names: Record<string, string>; me: string }): ReactNode {
  // A mention shows the name mentions do (admin › settings).
  const names = useMentionNames(authors);
  const parts: ReactNode[] = [];
  const pattern = /<([@#!])?([^>|]+)(?:\|([^>]*))?>/g;
  let last = 0;
  let key = 0;
  for (const match of text.matchAll(pattern)) {
    const index = match.index ?? 0;
    if (index > last) parts.push(<Faces key={key++} text={unescape(text.slice(last, index))} />);
    const [, sigil, target, label] = match;
    if (sigil === "@") {
      parts.push(<UserMention key={key++} id={target} name={names[target] ?? label ?? target} me={me} />);
    } else if (sigil === "!" && target.startsWith("subteam^")) {
      parts.push(<GroupMention key={key++} id={target.slice("subteam^".length)} kept={label} me={me} />);
    } else if (sigil === "!") {
      const word = target.split("^")[0];
      parts.push(
        <span key={key++} dir="auto" className="m-mention m-mention-me">
          @{label ?? word}
        </span>,
      );
    } else if (sigil === "#") {
      parts.push(<ChannelMention key={key++} id={target} kept={label || undefined} />);
    } else if (!label && messageAt(target)) {
      parts.push(<MessageMention key={key++} url={target} names={names} me={me} />);
    } else if (linkTarget(target)) {
      // Its & is written escaped, as the words around it are.
      parts.push(
        <a key={key++} href={target.replace(/&amp;/g, "&")} dir={label && label !== target ? undefined : "ltr"} target="_blank" rel="noreferrer noopener">
          <Faces text={unescape(label ?? target)} />
        </a>,
      );
    } else {
      parts.push(unescape(match[0]));
    }
    last = index + match[0].length;
  }
  if (last < text.length) parts.push(<Faces key={key++} text={unescape(text.slice(last))} />);
  return parts;
}

/** Where a link in a message may lead: http, https and mailto addresses,
 * as the message's own words draw them — the one rule for every way a link
 * comes (text, rich text, the link window); anything else is no link. */
export function linkTarget(url: string): string | null {
  return /^(https?|mailto):/i.test(url.trim()) ? url.trim() : null;
}

/** Where a file's own address may lead: one of the messenger's own (a path
 * here), or by the same rule as a link's. */
export function fileTarget(url: string): string | null {
  return /^\/(?![/\\])/.test(url.trim()) ? url.trim() : linkTarget(url);
}

/** A message's text as it reads, in one line of plain words: links, people
 * and channels by their names — one whose name isn't known as a private user or private channel,
 * never by their ID —, without the format's marks. What draws such lines draws them again as the
 * names come (useNamesInLines). */
export function plainText(text: string, names: Record<string, string>): string {
  return plainLine(text.split("\n")[0]!, names);
}

/** The same of all of its lines. */
export const plainLines = (text: string, names: Record<string, string>): string => text.split("\n").map((line) => plainLine(line, names)).join("\n");

function plainLine(line: string, names: Record<string, string>): string {
  return line
    .replace(/<([@#!]?)([^>|]+)(?:\|([^>]*))?>/g, (_whole, sigil: string, target: string, label?: string) =>
      sigil === "@"
        ? `@${names[target] ?? unseenName()}`
        : sigil === "!" && target.startsWith("subteam^")
          ? `@${handleOf(target.slice("subteam^".length), label)}`
          : sigil === "!"
            ? `@${label ?? target}` : sigil === "#" ? channelWords(target, label || undefined) : (label ?? target),
    )
    .replace(/(^|\s)[*_~`]+|[*_~`]+(?=\s|$)/g, "$1")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&amp;/g, "&");
}

/** The same for a list's row, its emoji as they are drawn: Faces draws the
 * workspace's own. */
export const lineText = (text: string, names: Record<string, string>): string => withEmoji(plainText(text, names));

/** Has what draws lines of plain words (plainText, lineText) draw them again
 * as the groups and the channels they name are known. */
export function useNamesInLines() {
  useUsergroups();
  useChannelNames();
}
