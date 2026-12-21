// Words of an app's: plain ones, with its emoji names as emoji, or in
// Slack's format.
import type { ReactNode } from "react";

import { emojiChar } from "../emoji";
import { MrkdwnText } from "../MessageText";
import { linkTyped } from "../typedLinks";
import { useKit } from "./context";
import type { Text } from "./model";

/** Plain words with their :emoji: drawn. */
export function plain(text: Text | string | undefined | null): string {
  const given = typeof text === "string" ? { text } : (text ?? {});
  const words = given.text ?? "";
  if (typeof text === "object" && text?.emoji === false) return words;
  return words.replace(/:([a-z0-9_+'-]+(?:::skin-tone-[2-6])?):/g, (whole, name: string) => emojiChar(name) ?? whole);
}

export function Said({ text }: { text: Text | string | undefined }): ReactNode {
  const { names, me } = useKit();
  if (!text) return null;
  if (typeof text !== "string" && text.type === "plain_text") return <span className="m-kit-plain">{plain(text)}</span>;
  // Its addresses written as words are links, unless it asks to be kept verbatim (Slack's text object).
  const said = typeof text === "string" ? linkTyped(text) : text.verbatim ? (text.text ?? "") : linkTyped(text.text ?? "");
  return <MrkdwnText text={said} names={names} me={me} />;
}

/** Markdown as agents write it, in Slack's format: headings and **bold**
 * bold, *italic*, ~~struck~~, links and lists. */
export function fromMarkdown(words: string): string {
  const escape = (text: string) => text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  return words
    .split(/(```[\s\S]*?```|`[^`\n]+`)/)
    .map((part, at) => {
      if (at % 2 === 1) return escape(part.replace(/^```[a-z0-9]*\n/i, "```\n"));
      return escape(part)
        .replace(/!?\[([^\]\n]+)\]\((https?:[^\s)]+)\)/g, "<$2|$1>")
        .replace(/(^|[^*])\*([^*\n]+)\*(?!\*)/g, "$1_$2_")
        .replace(/\*\*([^*\n]+)\*\*/g, "*$1*")
        .replace(/~~([^~\n]+)~~/g, "~$1~")
        .replace(/^#{1,6}\s+(.+)$/gm, (_, title: string) => `*${title.replace(/\*/g, "")}*`)
        .replace(/^(\s*)[-*+]\s+/gm, "$1• ")
        .replace(/^&gt; ?/gm, "&gt; ");
    })
    .join("");
}
