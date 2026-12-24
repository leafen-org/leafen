// Someone wants the reader in a huddle: who, where, and a way in, with a
// soft ring while it waits — the sound the reader picked.
import { useEffect } from "react";

import { AT, ChannelWordsOf } from "../channelMark";
import * as I from "../icons";
import { prefNow } from "../myPrefs";
import { ringIn } from "../ringSounds";
import { Avatar } from "../ui";
import type { Words } from "../words";

const RINGS = 30_000;

export function Ring(props: { t: Words; who: string; user: string; channel: string; place: string; onClose: () => void; onJoin: () => void }) {
  const { t } = props;
  useEffect(() => {
    const over = setTimeout(props.onClose, RINGS);
    const context = new AudioContext();
    // The sound the reader picked (환경설정 › 알림), none while they muted huddles'.
    const ring = () => prefNow("mute_huddles") !== "true" && ringIn(context, prefNow("huddle_sound"));
    ring();
    const again = setInterval(ring, 2500);
    return () => {
      clearTimeout(over);
      clearInterval(again);
      void context.close();
    };
  }, []);
  return (
    <div className="m-huddle-ring" role="alertdialog" aria-label={t("huddleCalls", { name: props.who })}>
      <Avatar name={props.who} size={40} id={props.user} />
      <div>
        <strong>{props.who}</strong>
        <small>{props.place ? <ChannelWordsOf id={props.channel} said={t("huddleCallsIn", { channel: AT })} name={props.place} /> : t("huddleCallsYou")}</small>
      </div>
      <button type="button" className="m-plain m-small" onClick={props.onClose}>{t("huddleNotNow")}</button>
      <button type="button" className="m-green m-small" onClick={props.onJoin}><I.Headphones size={14} /> {t("huddleJoin")}</button>
    </div>
  );
}
