// A channel named in a message, as Slack's: "#name", a link that goes there
// as its address does; one the reader doesn't see says only that it is a
// private channel, never its ID, and leads nowhere.
import { useChannelName } from "./channelNames";
import { words } from "./words";

export function ChannelMention({ id, kept }: { id: string; kept?: string }) {
  const name = useChannelName(id);
  if (name === null) return <span className="m-mention m-mention-off">{words()("privateChannelMark")}</span>;
  const team = window.location.pathname.split("/")[3] ?? "";
  return <a className="m-mention m-channel-mention" href={`${window.location.origin}/messenger/client/${team}/${id}`}>#{name ?? kept}</a>;
}
