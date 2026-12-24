// An agent's code channel's row in the sidebar, in its own section or one the
// reader moved it to: how its work stands and its name, its card beside it
// while the pointer rests there, and a ✕ that takes it off the reader's list —
// they stay in it, and it is back as they open it again.
import { memo, useContext } from "react";

import { CodeStateMark } from "./CodeStateMark";
import { useCodeHover } from "./CodeChannelCard";
import { useCodeState } from "./codeStates";
import type { Channel } from "./Frame";
import * as I from "./icons";
import { HuddleMark } from "./huddle/HuddleBits";
import { KitPlaceContext } from "./kit/screen";
import { menuOpeners } from "./SidebarMenu";
import { CloseMark, drag, picking, same, TREE_ROW, type RowShared } from "./SidebarRows";
import type { Words } from "./words";

export const CodeRow = memo(function CodeRow({ t, channel, open, muted, movable, onOpen, onMenu, picked, onPick }: RowShared & { t: Words; channel: Channel; muted: boolean }) {
  const place = useContext(KitPlaceContext);
  const state = useCodeState(channel.id);
  const unread = (!open || channel.marked) && !muted && (channel.unread ?? 0) > 0;
  const pick = picking(picked, onPick, channel.id, { kind: "channel", id: channel.id, name: channel.name, members: 0 }, onOpen);
  // The one open says all of it already.
  const hover = useCodeHover(open || picked !== undefined || !place ? null : { t, language: place.language, id: channel.id, name: channel.name, names: place.names, where: "after" });
  return (
    <button
      type="button"
      {...TREE_ROW}
      data-leads={picked === undefined || undefined} className={`m-row${unread ? " m-unread" : ""}${muted ? " m-muted" : ""}`}
      aria-current={picked ?? open}
      {...drag(movable && picked === undefined, channel.id)}
      onClick={pick.onClick}
      {...menuOpeners(onMenu, { kind: "channel", channel })}
      {...hover.on}
    >
      {pick.box}
      <span className="m-row-icon">{state ? <CodeStateMark t={t} state={state} /> : <I.Code size={15} />}</span>
      <span className="m-row-name">
        <bdi>{channel.name}</bdi>
        {channel.placeName && <span className="m-row-place">{channel.placeName}</span>}
      </span>
      <HuddleMark channel={channel.id} />
      {muted && <span className="m-row-muted" aria-label={t("muted")}><I.BellOff size={14} /></span>}
      {!open && channel.draft && <span className="m-row-draft"><I.Compose size={14} /></span>}
      {!open && (channel.badge ?? 0) > 0 && <span className="m-badge">{channel.badge}</span>}
      {picked === undefined && <CloseMark id={channel.id} />}
      {hover.card}
    </button>
  );
}, same);
