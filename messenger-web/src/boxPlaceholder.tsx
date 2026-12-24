// The words an empty box shows: a reply's; a channel's with its mark — "#name"
// in them, a private channel's lock drawn among them where the language puts it
// (BoxWords), its label the name alone —; a person's, one's own space; a
// group's by its name or its people's (one the reader hid unnamed). And a
// reply's "Also send to" its channel, marked the same.
import type { ReactNode } from "react";

import { AT, BoxWords, ChannelWords, channelText, useChannelLocked } from "./channelMark";
import type { Conversation } from "./Frame";
import { useNamed } from "./hidePeople";
import type { Words } from "./words";

export function useBoxPlaceholder(o: { t: Words; language: string; current?: Conversation; thread: boolean; own?: string }): { text: string; drawn: ReactNode; also: ReactNode } {
  const { t, current } = o;
  const named = useNamed(t, o.language);
  const channel = current?.kind === "channel" ? current : null;
  const locked = useChannelLocked(channel?.id ?? "");
  const said = t("messageTo", { channel: AT });
  const name = channel?.name ?? "";
  const text =
    o.own ??
    (o.thread
      ? t("replyPlaceholder")
      : channel
        ? channelText(said, name, locked)
        : current?.kind === "dm"
          ? t(current.person.me ? "ownSpaceWrite" : "messageToPerson", { name: named.name(current.person) })
          : // A group not made yet, as in a new message; one that is, by its name.
            t(current?.id ? "messageToPerson" : "messageToGroup", { name: current ? named.conversation(current) : "", names: current ? named.conversation(current) : "" }));
  return {
    text,
    drawn: o.own === undefined && !o.thread && locked && channel ? <BoxWords said={said} name={name} /> : null,
    also: <ChannelWords said={t("alsoSend", { channel: AT })} name={name} locked={locked} />,
  };
}
