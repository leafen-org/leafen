// A message linked to in a message, named by whose it is and where; one the
// reader can't read, or that is gone, says no more than that it is private. In
// the box a pasted link is named the same.
import { AT, channelText, ChannelWordsOf } from "./channelMark";
import { useCovered } from "./hidePeople";
import * as I from "./icons";
import { messageAt, useLinkedMessages } from "./messageLinks";
import type { SharedOriginal } from "./Message";
import { words, type Words } from "./words";
import "./messageLinks.css";

const said = (t: Words, one: SharedOriginal, name: string) => (one.channelName ? t("messageLinkIn", { channel: `#${AT}`, name }) : t("messageLinkDirect", { name }));

/** A message linked to, said in plain words, as the box has it. */
export function linkedWords(t: Words, one: SharedOriginal | null, hidden: boolean): string {
  if (!one) return t("messageLinkShut");
  return channelText(said(t, one, hidden ? t("hiddenPerson") : one.authorName), one.channelName ?? "", one.private);
}

export function MessageMention({ url, names, me }: { url: string; names: Record<string, string>; me: string }) {
  const at = messageAt(url)!;
  const one = useLinkedMessages([at], names)[at.key];
  const covered = useCovered(me)(one?.author ?? "");
  const t = words();
  if (one === undefined) return <a href={url} dir="ltr" target="_blank" rel="noreferrer noopener">{url}</a>;
  if (!one) return <span className="m-message-link m-message-gone"><I.Thread size={14} />{t("messageLinkShut")}</span>;
  return (
    <a dir="auto" className="m-mention m-message-link" href={url}>
      <I.Thread size={14} />
      <ChannelWordsOf id={one.channelID} said={said(t, one, covered ? t("hiddenPerson") : one.authorName)} name={one.channelName ?? ""} known={one.private} size={13} />
    </a>
  );
}
