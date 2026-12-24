// A channel named in a message: "#name", a private one's lock in the "#"'s place, a link that goes there as its address
// does; one the reader doesn't see says only that it is a private channel, a
// lock before it and set back, never its ID, and leads nowhere. An agent's code channel is named by its own
// mark and, after its name, how its work stands — once archived, only its
// name, set back —, its card over it while the pointer rests there.
import { useContext } from "react";

import { useChannelLocked, useChannelName } from "./channelNames";
import { useCodeHover } from "./CodeChannelCard";
import { CodeStateMark } from "./CodeStateMark";
import { useCodeState, type CodeState } from "./codeStates";
import * as I from "./icons";
import { KitPlaceContext } from "./kit/screen";
import { words } from "./words";

export function ChannelMention({ id, kept }: { id: string; kept?: string }) {
  const name = useChannelName(id);
  const state = useCodeState(id);
  const locked = useChannelLocked(id);
  if (name === null) return <span className="m-mention m-mention-off"><I.Lock size={13} />{words()("privateChannelMark")}</span>;
  const team = window.location.pathname.split("/")[3] ?? "";
  const href = `${window.location.origin}/messenger/client/${team}/${id}`;
  if (state) return <CodeMention id={id} name={name ?? kept ?? ""} href={href} state={state} />;
  return <a dir="auto" className="m-mention m-channel-mention" href={href}>{locked ? <I.Lock size={13} label={words()("privateChannelMark")} /> : "#"}{name ?? kept}</a>;
}

function CodeMention({ id, name, href, state }: { id: string; name: string; href: string; state: CodeState }) {
  const t = words();
  const place = useContext(KitPlaceContext);
  const { on, card } = useCodeHover({ t, language: place?.language ?? document.documentElement.lang, id, name, names: place?.names ?? {}, where: "over" });
  return (
    <a dir="auto" className={`m-mention m-channel-mention m-code-mention${state.archived ? " m-code-put-away" : ""}`} href={href} {...on}>
      <I.Code size={13} />{name}{!state.archived && <CodeStateMark t={t} state={state} />}{card}
    </a>
  );
}
