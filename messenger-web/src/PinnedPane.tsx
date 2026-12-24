// A conversation's "고정" tab: "고정된 메시지" over a card for each pinned
// message — who wrote it, the day and time it was sent, its words and what it
// carries —, with none of the mark a pinned one has among the others. A card
// pressed where nothing of its own is opens the messages at it, a reply's its
// thread beside these.
import type { MouseEvent } from "react";

import { broadcast } from "./liveBus";
import { Message, when, type MessageActions, type ShownMessage } from "./Message";
import { clockShape } from "./myPrefs";
import "./pins.css";
import type { Words } from "./words";

export function PinnedPane(props: { t: Words; language: string; channel: string; pinned: ShownMessage[]; actions: MessageActions; names: Record<string, string> }) {
  const { t, language, pinned } = props;
  if (pinned.length === 0) return <div className="m-messages"><p className="m-empty">{t("noPins")}</p></div>;
  const day = new Intl.DateTimeFormat(language, { month: "long", day: "numeric" });
  const clock = new Intl.DateTimeFormat(language, clockShape());
  const pressed = (event: MouseEvent<HTMLElement>) => {
    const on = event.target as HTMLElement;
    const ts = on.closest<HTMLElement>("[data-ts]")?.dataset.ts;
    const reply = pinned.find((one) => one.ts === ts && one.thread && one.thread !== ts);
    if (ts && !on.closest("button, a, input, video, audio, .m-tools, .m-edit, [role=menu], [role=dialog], [role=presentation]") && !getSelection()?.toString()) {
      if (reply && props.actions.onThread) props.actions.onThread(reply.thread!);
      else broadcast({ type: "open_message", channel: props.channel, ts });
    }
  };
  const now = new Date();
  const ago = (days: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() - days).toDateString();
  const dayOf = (at: Date) => (at.toDateString() === ago(0) ? t("today") : at.toDateString() === ago(1) ? t("yesterday") : day.format(at));
  const sent = (ts: string) => `${dayOf(when(ts))}, ${clock.format(when(ts))}`;
  return (
    <div className="m-messages m-pins">
      <h3>{t("pinnedMessages")}</h3>
      <div role="list" onClick={pressed}>
        {pinned.map((message) => (
          <Message key={message.ts} t={t} language={language} message={message} follows={false} actions={props.actions} names={props.names} sent={sent(message.ts)} amongPins />
        ))}
      </div>
    </div>
  );
}
