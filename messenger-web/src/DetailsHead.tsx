// The buttons under a details window's name, as Slack's: the star with its
// sections' menu; a channel's and a group's notifications, or a person's
// muting and hiding; and a huddle.
import { closeConversation } from "./channelDrawn";
import { conversationName, type Channel, type Conversation, type FrameProps, type Group, type Person } from "./Frame";
import { StarButton } from "./HeaderMenus";
import { HuddleButton } from "./huddle/HuddleBits";
import * as I from "./icons";
import { NotifyMenu } from "./NotifyMenu";
import { movePlaces } from "./SectionDialogs";
import { mutedNow } from "./useNotifyPrefs";
import type { Sections } from "./useSections";
import { setVip, useVips } from "./vips";
import type { Words } from "./words";

/** What the windows' buttons need of the sidebar, from where it is kept. */
export type HeadSource = {
  lists: { channels: Channel[]; people: Person[]; groups: Group[] };
  onStar: (add: boolean) => void;
  notify: FrameProps["notify"];
  sections?: Sections;
};

export function DetailsButtons(o: { t: Words; current: Conversation; head?: HeadSource; onHidden?: () => void }) {
  const { t, current, head } = o;
  if (!head) return null;
  const starred = Boolean(
    current.kind === "channel"
      ? head.lists.channels.find((one) => one.id === current.id)?.starred
      : current.kind === "dm"
        ? head.lists.people.find((one) => one.id === current.person.id)?.starred
        : head.lists.groups.find((one) => one.id === current.id)?.starred,
  );
  const name = conversationName(current);
  const move = head.sections && movePlaces(t, head.sections, current.id, current.kind === "channel" ? `# ${name}` : name);
  const pref = head.notify?.prefs[current.id];
  const muted = mutedNow(pref);
  return (
    <div className="m-details-buttons">
      <StarButton t={t} starred={starred} onStar={head.onStar} move={move} pill />
      {current.kind === "dm" ? (
        <>
          <button type="button" className="m-details-pill" onClick={() => head.notify?.set(current.id, "muted", muted ? "false" : "true")}>
            {muted ? <I.BellOff size={14} /> : <I.Bell size={14} />}
            <span>{t(muted ? "dmUnmute" : "dmMute")}</span>
          </button>
          {/* One's own direct message, as Slack's: muting alone. */}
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
        head.notify && <NotifyMenu t={t} pref={pref} global={head.notify.global} onSet={(how, value, until) => head.notify?.set(current.id, how, value, until)} pill />
      )}
      {!(current.kind === "dm" && (current.person.bot || current.person.me)) && <HuddleButton t={t} channel={current.id} />}
    </div>
  );
}

/** A person put on the reader's VIP list, or taken off. */
function VipButton({ t, id }: { t: Words; id: string }) {
  const vips = useVips().ids;
  const vip = vips.includes(id);
  return (
    <button type="button" className="m-details-pill" aria-pressed={vip} aria-label={t(vip ? "vipRemove" : "vipAdd")} title={t(vip ? "vipRemove" : "vipAdd")}
      onClick={() => void setVip(id, !vip)}>
      <I.Vip size={14} filled={vip} />
      <span>VIP</span>
    </button>
  );
}
