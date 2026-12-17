// The band above a direct message's box while the other person has paused
// their notifications, as Slack's ("○○ 님이 알림을 일시 중지했습니다"), with
// "그래도 알리기" for the reader's newest message there: its notice goes now.
import { useState } from "react";

import { act } from "./act";
import * as I from "./icons";
import { usePersonDnd } from "./useDnd";
import type { Words } from "./words";

export function PausedBanner(props: { t: Words; user: string; name: string; channel: string; lastMine?: string }) {
  const { t } = props;
  const dnd = usePersonDnd(props.user);
  const [sent, setSent] = useState("");
  if (!dnd.paused) return null;
  return (
    <div className="m-paused-band" role="status">
      <I.BellOff size={14} />
      <span>{t("pausedBanner", { name: props.name })}</span>
      {props.lastMine && sent !== props.lastMine && (
        <button
          type="button"
          className="m-link-button"
          onClick={() => {
            const ts = props.lastMine ?? "";
            void act("chat.notifyAnyway", { channel: props.channel, ts }).then((went) => went && setSent(ts));
          }}
        >
          {t("notifyAnyway")}
        </button>
      )}
      {props.lastMine && sent === props.lastMine && <span>{t("notifiedAnyway")}</span>}
    </div>
  );
}
