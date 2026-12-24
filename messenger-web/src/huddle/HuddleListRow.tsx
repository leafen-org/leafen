// One huddle of the Huddles view, a card: its conversation's name, the day it
// began and how long it went on, how many replies its thread holds, the faces
// of who was in it, and ⋮ — its people, its thread, saved for later, its link
// copied, its topic edited, a huddle begun anew in its thread. Pressed, it
// opens its thread where someone replied, else its conversation at the huddle's
// message; one going on is joined.
import { useState, type MouseEvent } from "react";

import { MarkOf } from "../channelMark";
import { callMethod } from "../api";
import { conversationName, type Conversation } from "../Frame";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { MenuParts } from "../MenuParts";
import { Under } from "../Under";
import type { Words } from "../words";
import type { Room } from "./picks";
import { lasted } from "./HuddleBits";
import { HuddleFacesButton } from "./HuddlePeople";
import { useHuddles } from "./Huddles";

/** Its message saved for later ("나중을 위해 저장"): one saved already stays so. */
async function save(channel: string, ts: string) {
  const answer = await callMethod("stars.add", { channel, timestamp: ts });
  if (!answer.ok && answer.error !== "already_starred") broadcast({ type: "refused", why: answer.error });
}

export type ListedRoom = Room & { missed?: boolean; reply_count?: number };

/** A huddle's title on its card: its topic, else its conversation. */
export const huddleTitleOf = (room: Room, place: Conversation) => room.name || (place.kind === "channel" ? place.name : conversationName(place));

export function HuddleListRow(props: {
  t: Words;
  language: string;
  room: ListedRoom;
  place: Conversation;
  names: Record<string, string>;
  joined: { above: boolean; below: boolean };
  onPeople: () => void;
  onCopy: (link: string) => void;
  onTopic: () => void;
}) {
  const { t, room, place } = props;
  const { call, open } = useHuddles();
  const [menu, setMenu] = useState(false);
  const replies = room.reply_count ?? 0;
  const goes = !(place.kind === "channel" && place.archived);
  const thread = room.has_ended && replies > 0;
  const go = () => broadcast({ type: "open_message", channel: place.id, ts: room.thread_root_ts, thread: thread ? room.thread_root_ts : "" });
  const day = new Intl.DateTimeFormat(props.language, { month: "long", day: "numeric", weekday: "long" }).format(new Date(room.date_start * 1000));
  // A press on the card that no button of it took.
  const pressed = (event: MouseEvent) => {
    if (!(event.target as HTMLElement).closest("button, [role=menu]")) go();
  };
  const classes = ["m-huddles-card", props.joined.above && "m-huddles-joined-above", props.joined.below && "m-huddles-joined-below"];
  return (
    <div role="listitem" className="m-huddles-inset">
      <div className={classes.filter(Boolean).join(" ")} onClick={pressed} title={t(thread ? "huddlesGoThread" : "huddlesGoConversation")}>
        <span className={`m-huddles-icon${room.has_ended ? "" : " m-huddle-on"}`}>
          <I.Headphones size={20} />
          {room.missed && <i aria-label={t("huddlesMissed")} />}
        </span>
        <button type="button" className="m-huddles-what" onClick={go}>
          <strong>
            {place.kind === "channel" && !room.name && (place.archived ? <I.Archive size={15} /> : <MarkOf id={place.id} size={15} />)}
            <span>{huddleTitleOf(room, place)}</span>
          </strong>
          <small>
            {room.has_ended ? (
              <>
                <span>{day}</span>
                <i aria-hidden="true" />
                <span>{lasted(t, room)}</span>
              </>
            ) : (
              <span>{t("huddleNow")}</span>
            )}
          </small>
        </button>
        {replies > 0 && (
          <button type="button" className="m-huddles-replies" aria-label={t("huddlesThread", { count: replies })} onClick={go}>
            <I.Thread size={16} />
            <span>{replies}</span>
          </button>
        )}
        <HuddleFacesButton t={t} room={room} names={props.names} onOpen={props.onPeople} />
        {!room.has_ended && call?.room.id !== room.id && <button type="button" className="m-green m-small" onClick={() => open(place.id)}>{t("huddleJoin")}</button>}
        {room.has_ended && (
          <span className="m-menu-holder">
            <button type="button" className="m-huddles-more" aria-label={t("moreActions")} title={t("moreActions")} aria-expanded={menu} onClick={() => setMenu(!menu)}>
              <I.Kebab size={20} />
            </button>
            {menu && (
              <Under label={t("moreActions")} onClose={() => setMenu(false)}>
                <MenuParts t={t} menu="call" rows={{
                  "copy-link": (
                    <button type="button" role="menuitem" onClick={() => (setMenu(false), props.onCopy(`${window.location.origin}/messenger/huddle/${place.id}`))}>
                      <span>{t("huddleCopyLink")}</span>
                    </button>
                  ),
                  people: (
                    <button type="button" role="menuitem" onClick={() => (setMenu(false), props.onPeople())}>
                      <span>{t("huddlePeopleShow")}</span>
                      <small className="m-huddles-menu-count">{t("huddlesMembers", { count: room.participant_history.length })}</small>
                    </button>
                  ),
                  thread: (
                    <button type="button" role="menuitem" onClick={() => (setMenu(false), broadcast({ type: "open_message", channel: place.id, ts: room.thread_root_ts, thread: room.thread_root_ts }))}>
                      <span>{t("huddlesViewThread")}</span>
                      <small className="m-huddles-menu-count">{t("huddlesComments", { count: replies })}</small>
                    </button>
                  ),
                  save: (
                    <button type="button" role="menuitem" onClick={() => (setMenu(false), void save(place.id, room.thread_root_ts))}>
                      <span>{t("huddlesSaveLater")}</span>
                    </button>
                  ),
                  topic: goes && (
                    <button type="button" role="menuitem" onClick={() => (setMenu(false), props.onTopic())}>
                      <span>{t("huddlesEditTopic")}</span>
                    </button>
                  ),
                  call: goes && (
                    <button type="button" role="menuitem" onClick={() => (setMenu(false), open(place.id, room.thread_root_ts))}>
                      <span>{t("huddleStartInThread")}</span>
                    </button>
                  ),
                }} />
              </Under>
            )}
          </span>
        )}
      </div>
    </div>
  );
}
