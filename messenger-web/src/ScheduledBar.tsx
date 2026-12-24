// The line over a box where a message waits to go — its conversation's, or its
// thread's: when it does, or how many do, and the way to all of them.
import * as I from "./icons";
import { whenLabel } from "./schedule";
import type { Words } from "./words";

export function ScheduledBar(props: { t: Words; language: string; at: Date; count: number; onSee?: () => void }) {
  const { t } = props;
  return (
    <div className="m-scheduled-bar">
      <I.Clock size={16} />
      <span>
        {props.count > 1 ? t("willSendMany", { count: props.count }) : t("willSend", { when: whenLabel(t, props.language, props.at) })}{" "}
        <button type="button" className="m-marker-link" onClick={props.onSee}>{t("seeScheduled")}</button>
      </span>
    </div>
  );
}
