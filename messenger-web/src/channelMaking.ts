// What happens as a channel is made: it opens at once, whom to add to it
// asked over it (ChannelDialog.tsx), and as that window goes the sidebar is
// read again.
import type { Conversation } from "./Frame";
import type { ShownMessage } from "./Message";
import type { RawChannel } from "./raw";
import type { Words } from "./words";

/** A note to the maker of a new members' default channel, theirs alone: never stored, gone on the
 * next load. */
function defaultChannelNote(t: Words, workspace: string): ShownMessage {
  return { ts: (Date.now() / 1000).toFixed(6), user: "", name: "", text: t("madeDefault", { workspace }), subtype: "ephemeral" };
}

export const channelMaking = (o: {
  t: Words;
  workspace: string;
  draw: (channel: RawChannel) => void;
  open: (conversation: Conversation) => void;
  load: () => unknown;
  close: () => void;
  say: (note: ShownMessage) => void;
}) => ({
  made: (made: { id: string; name: string; isPrivate: boolean }) => {
    o.draw({ id: made.id, name: made.name, is_channel: true, is_private: made.isPrivate, is_member: true, num_members: 1 } as RawChannel);
    o.open({ kind: "channel", id: made.id, name: made.name, members: 1 });
    void o.load();
  },
  /** The window gone; everyone new comes into it, where that was chosen, said in it. */
  filled: (madeDefault: boolean) => {
    o.close();
    void o.load();
    if (madeDefault) window.setTimeout(() => o.say(defaultChannelNote(o.t, o.workspace)), 600);
  },
});
