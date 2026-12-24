// An app's card, at its bot's name: what it is, the way to what it says of
// itself and — for whoever looks after it — to its settings, putting it in the
// open channel or another or taking it out, the reader's VIP list, the commands
// it offers, and its own conversation.
import { useContext, useEffect, useState } from "react";

import { act } from "./act";
import { callMethod, list } from "./api";
import { AppMark } from "./apps/AppMark";
import "./appCard.css";
import { AT, channelChoice, ChannelWordsOf } from "./channelMark";
import { Confirm } from "./Confirm";
import { wantAppTab } from "./kit/AppHome";
import { KitPlaceContext } from "./kit/screen";
import { broadcast } from "./liveBus";
import { PeoplePicker } from "./PeoplePicker";
import { calledName } from "./personName";
import { PresenceMark } from "./Presence";
import type { User } from "./usePeople";
import { setVip, useVips } from "./vips";
import type { Words } from "./words";

export function AppCard({ t, user, onMessage, onClose }: { t: Words; user: User; onMessage: () => void; onClose: () => void }) {
  const place = useContext(KitPlaceContext);
  const id = user.profile?.api_app_id ?? "", name = calledName(user);
  const app = place?.offers.apps.find((one) => one.id === id);
  const channel = place?.channels.find((one) => one.id === place.channel);
  const vip = useVips().ids.includes(user.id);
  const [adding, setAdding] = useState(false);
  const [picked, setPicked] = useState("");
  // Whether it is in the open channel, unknown until read.
  const [inside, setInside] = useState<boolean>();
  useEffect(() => {
    if (!channel) return;
    let alive = true;
    void callMethod("conversations.members", { channel: channel.id }).then((answer) => alive && answer.ok && setInside((list<string>(answer, "members") ?? []).includes(user.id)));
    return () => {
      alive = false;
    };
  }, [channel?.id, user.id]);
  const row = (words: React.ReactNode, run: () => void, danger = false) => (
    <button type="button" className={danger ? "m-app-card-row m-danger" : "m-app-card-row"} onClick={run}>{words}</button>
  );
  const add = (to: string) => void act("conversations.invite", { channel: to, users: user.id }).then((went) => went && onClose());
  const commands = place?.offers.commands.filter((one) => one.app_id === id) ?? [];
  if (adding) return (
    <Confirm t={t} title={t("appCardAddTitle", { app: name })} yes={t("add")} off={!picked} onClose={onClose} onYes={() => add(picked)}>
      <PeoplePicker t={t} label={t("appCardAddTitle", { app: name })} placeholder={t("appAsksChannelFind")} choices={(place?.channels ?? []).map(channelChoice)} picked={picked ? [picked] : []}
        onPick={(ids) => setPicked(ids.at(-1) ?? "")} />
    </Confirm>
  );
  return (
    <div className="m-app-card">
      <div className="m-app-card-head">
        <AppMark app={app} size={48} />
        <span>
          <strong>{app?.name ?? name} <span className="m-bot-word">{t("appWord")}</span> <PresenceMark t={t} id={user.id} /></strong>
          {app?.description && <small>{app.description}</small>}
        </span>
      </div>
      <div className="m-app-card-rows">
        {row(t("appCardAbout"), () => (wantAppTab(id, "about"), onMessage()))}
        {(app?.can_manage || app?.settings_kept) && row(t("appCardSettings"), () => (onClose(), broadcast({ type: "open_tools", open: id })))}
        {row(t("appCardAdd"), () => setAdding(true))}
        {channel && inside === true && row(<ChannelWordsOf said={t("appCardTakeOut", { channel: `#${AT}` })} id={channel.id} name={channel.name} />,
          () => void act("conversations.kick", { channel: channel.id, user: user.id }).then((went) => went && onClose()), true)}
        {row(t(vip ? "vipRemove" : "vipAdd"), () => void setVip(user.id, !vip, name))}
      </div>
      {commands.length > 0 && (
        <ul className="m-app-card-commands" aria-label={t("appCommands")}>
          {commands.map((one) => <li key={one.command}><strong>{one.command}</strong> {one.usage_hint} {one.description && <small>{one.description}</small>}</li>)}
        </ul>
      )}
      <div className="m-app-card-foot"><button type="button" className="m-outline" onClick={onMessage}>{t("appCardGo")}</button></div>
    </div>
  );
}
