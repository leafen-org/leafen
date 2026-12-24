// What a person's profile and the card over their name offer to do with them:
// writing to them, a call with them — its ▾ begins or joins one, or copies its
// link — and having them among the reader's VIPs. One only invited has no
// account to be called on yet, and with one whose account is deactivated there
// is only what was said before to read, where anything was.
import { useState, type ReactNode } from "react";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { acted } from "./act";
import { useFrontline } from "./guest";
import { CallMenu } from "./huddle/CallMenu";
import { useHuddles } from "./huddle/Huddles";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { inUse } from "./personName";
import type { User } from "./usePeople";
import { setVip, useVips } from "./vips";
import type { Words } from "./words";

export function PersonButtons(o: {
  t: Words;
  user: User;
  me: string;
  // Their direct message with the reader, where there is one.
  talk?: string;
  // Their icons' size: the card's are small.
  icon: number;
  onMessage: () => void;
  onCopy: (text: string, said: string) => void;
  // As a call with them is begun, before its window opens.
  onCalled?: () => void;
  children?: ReactNode;
}) {
  const { t, user, icon } = o;
  const vip = useVips().ids.includes(user.id);
  // One's own, seen as others see it, is only written to.
  const other = user.id !== o.me && !user.is_bot;
  if (user.deleted) {
    return (o.talk || o.children) && (
      <div className="m-profile-buttons">
        {o.talk && <button type="button" className="m-outline" onClick={o.onMessage}><I.Thread size={icon} /> {t("pastMessages")}</button>}
        {o.children}
      </div>
    );
  }
  return (
    <div className="m-profile-buttons">
      <span className="m-profile-as-holder">
        <button type="button" className="m-outline" onClick={o.onMessage}><I.Thread size={icon} /> {t("messageWord")}</button>
      </span>
      {other && inUse(user) && <CallButton {...o} />}
      {other && (
        <button type="button" className="m-outline m-profile-vip" aria-label={t(vip ? "vipRemove" : "vipAdd")} title={t(vip ? "vipRemove" : "vipAdd")}
          onClick={() => void setVip(user.id, !vip)}>
          {vip ? <I.PersonMinus size={icon} /> : <I.PersonPlus size={icon} />} {t("vipPart")}
        </button>
      )}
      {o.children}
    </div>
  );
}

function CallButton(o: Parameters<typeof PersonButtons>[0]) {
  const { t, user, talk } = o;
  const [open, setOpen] = useState(false);
  const { rooms, call } = useHuddles();
  // A frontline member joins a call and begins none (guest.ts).
  const frontline = useFrontline();
  const here = Boolean(talk) && call?.channel === talk;
  const going = Boolean(talk && rooms[talk]);
  // Their direct message, opened first where there is none yet.
  const withTalk = (run: (id: string) => void) => {
    if (talk) return run(talk);
    void acted("conversations.open", { users: user.id }).then((answer) => answer.ok && answer.channel?.id && run(answer.channel.id));
  };
  if (frontline && !going && !here) return null;
  return (
    <span className="m-menu-holder m-profile-as-holder">
      <button type="button" className="m-outline" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
        <I.Headphones size={o.icon} /> <span className="m-profile-as-words">{t("huddle")}</span> <I.Caret size={14} />
      </button>
      {open && (
        <CallMenu t={t} word={here ? "huddleOpen" : going ? "huddleJoinThis" : "huddleStart"} onClose={() => setOpen(false)}
          onCall={() => withTalk((id) => (o.onCalled?.(), broadcast({ type: "open_huddle", channel: id })))}
          onCopy={() => withTalk((id) => o.onCopy(`${linkOrigin()}/messenger/huddle/${id}`, t("linkCopied")))} />
      )}
    </span>
  );
}
