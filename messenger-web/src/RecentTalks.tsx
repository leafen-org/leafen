// The conversations the reader has with someone, at the foot of their profile:
// their direct message and the groups both are in, the last written in first;
// pressed, opened. None said anything in: nothing is there.
import { useContext } from "react";

import { peopleNames } from "./sidebar";
import type { RawChannel } from "./raw";
import { Avatar } from "./ui";
import { calledName } from "./personName";
import { noted } from "./namesSaid";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";

const MOST = 5;

/** The reader's direct message with someone, by its ID; none, "". */
export const talkWith = (channels: RawChannel[], id: string): string => channels.find((one) => one.is_im && one.user === id)?.id ?? "";

export function RecentTalks({ t, id, me, channels, onOpen }: { t: Words; id: string; me: string; channels: RawChannel[]; onOpen: (channel: string) => void }) {
  const { users } = useContext(PeopleContext);
  const named = (one: string) => (users[one] ? calledName(users[one]) : one);
  const talks = channels
    .filter((one) => Number(one.latest_ts ?? 0) > 0 && (one.is_im ? one.user === id : one.is_mpim && one.is_member && one.members?.includes(id)))
    .sort((a, b) => Number(b.latest_ts) - Number(a.latest_ts))
    .slice(0, MOST);
  if (talks.length === 0) return null;
  return (
    <section className="m-profile-section">
      <div className="m-profile-section-head"><h3>{t("recentDms")}</h3></div>
      {talks.map((one) => {
        const others = (one.members ?? []).filter((member) => member !== me);
        return (
          <button key={one.id} type="button" className="m-profile-talk" onClick={() => onOpen(one.id)}>
            {one.is_im ? <Avatar name={named(id)} size={20} id={id} /> : <span className="m-group-avatar">{others.length}</span>}
            <span>{one.is_im ? (users[id]?.deleted ? noted(named(id), t("kindDeactivated")) : named(id)) : one.name || peopleNames(others.map((other) => ({ id: other, name: named(other) })))}</span>
          </button>
        );
      })}
    </section>
  );
}
