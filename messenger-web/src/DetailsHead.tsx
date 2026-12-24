// The buttons under a details window's name: the star with its sections' menu;
// a channel's and a group's notifications, or a person's muting and hiding; and
// a huddle — an archived channel's star bare (no ▾) and no huddle, one joined for
// a while no star, one seen from outside joining it alone.
import { useContext } from "react";

import { closeConversation } from "./channelDrawn";
import { conversationName, type Channel, type Conversation, type FrameProps, type Group, type Person } from "./Frame";
import { useFrontline } from "./guest";
import { StarButton } from "./HeaderMenus";
import { HuddleButton } from "./huddle/HuddleBits";
import * as I from "./icons";
import { JoinSplit } from "./JoinFor";
import { NotifyMenu } from "./NotifyMenu";
import { movePlaces } from "./SectionDialogs";
import { conversationInWords } from "./SectionNotice";
import { mutedNow } from "./useNotifyPrefs";
import { PeopleContext } from "./usePeople";
import type { Sections } from "./useSections";
import { setVip, useVips } from "./vips";
import type { Words } from "./words";

/** What the windows' buttons need of the sidebar, from where it is kept. */
export type HeadSource = {
  lists: { channels: Channel[]; talks: Person[]; groups: Group[] };
  onStar: (add: boolean) => void;
  onJoin: (until?: number) => void;
  notify: FrameProps["notify"];
  sections?: Sections;
};

export function DetailsButtons(o: { t: Words; current: Conversation; head?: HeadSource; onHidden?: () => void }) {
  const { t, current, head } = o;
  const frontline = useFrontline();
  if (!head) return null;
  const channel = current.kind === "channel" ? head.lists.channels.find((one) => one.id === current.id) : undefined;
  const starred = Boolean(
    current.kind === "channel"
      ? channel?.starred
      : current.kind === "dm"
        ? head.lists.talks.find((one) => one.id === current.person.id)?.starred
        : head.lists.groups.find((one) => one.id === current.id)?.starred,
  );
  const name = conversationName(current);
  const move = head.sections && movePlaces(t, head.sections, current.id, conversationInWords(name, current.kind === "channel" ? "channel" : undefined, Boolean(channel?.isPrivate)));
  const pref = head.notify?.prefs[current.id];
  // Seen from outside: joining it, alone.
  if (current.kind === "channel" && current.member === false && !current.archived) {
    return frontline ? null : <div className="m-details-buttons m-details-join"><JoinSplit t={t} label={t("joinChannel")} green onJoin={head.onJoin} /></div>;
  }
  const muted = mutedNow(pref);
  const archived = current.kind === "channel" && Boolean(current.archived);
  return (
    <div className="m-details-buttons">
      {/* One joined for a while keeps its place among the temporary channels: no star, as at its head. */}
      {!channel?.temporary && <StarButton t={t} starred={starred} onStar={head.onStar} move={move} pill bare={archived} dm={current.kind !== "channel"} />}
      {current.kind === "dm" ? (
        <>
          <button type="button" className="m-details-pill" onClick={() => head.notify?.set(current.id, "muted", muted ? "false" : "true")}>
            {muted ? <I.BellOff size={14} /> : <I.Bell size={14} />}
            <span>{t(muted ? "dmUnmute" : "dmMute")}</span>
          </button>
          {/* One's own direct message: muting alone. */}
          {!current.person.me && <VipButton t={t} id={current.person.id} />}
          {!current.person.me && (
            <button type="button" className="m-details-pill"
              onClick={() => void closeConversation(current.id).then((went) => went && o.onHidden?.())}>
              <I.EyeOff size={14} />
              <span>{t("dmHide")}</span>
            </button>
          )}
        </>
      ) : (
        head.notify && <NotifyMenu t={t} of={current} pref={pref} global={head.notify.global} onSet={(how, value, until) => head.notify?.set(current.id, how, value, until)} pill />
      )}
      {!archived && !(current.kind === "dm" && (current.person.bot || current.person.me)) && <HuddleButton t={t} channel={current.id} />}
    </div>
  );
}

/** A person put on the reader's VIP list, or taken off; none for who left. */
function VipButton({ t, id }: { t: Words; id: string }) {
  const vips = useVips().ids;
  const { users } = useContext(PeopleContext);
  if (users[id]?.deleted) return null;
  const vip = vips.includes(id);
  return (
    <button type="button" className="m-details-pill" aria-pressed={vip} aria-label={t(vip ? "vipRemove" : "vipAdd")} title={t(vip ? "vipRemove" : "vipAdd")}
      onClick={() => void setVip(id, !vip)}>
      <I.Vip size={14} filled={vip} />
      <span>VIP</span>
    </button>
  );
}
