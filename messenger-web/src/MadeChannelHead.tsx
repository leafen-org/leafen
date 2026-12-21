// The beginning of a channel someone made, as Slack's: its name big, who made
// it and when ("the very beginning of" it), what it is for — its
// description with a link to edit it and buttons to add people and to choose
// a template of canvases, lists and workflows (channelTemplates); without a
// description, Slack's cards for those and for adding one (HeadCards.tsx).
// An archived one says it is, without either. Slack's other button and card,
// emailing the channel, stand for what Leafen doesn't have: a channel's own
// email address (the server takes in no mail).
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import type { ConversationObject } from "./conversationsWire.generated";
import * as I from "./icons";
import { useFrontline, useGuest } from "./guest";
import { HeadCard, HeadCards } from "./HeadCards";
import { broadcast, useLive } from "./liveBus";
import { SlackText } from "./mrkdwn";
import type { Words } from "./words";
import "./channelHead.css";

type Made = Pick<ConversationObject, "creator" | "created" | "is_private" | "purpose">;

/** When a channel was made, as Slack's beginning says it: "on December
 * 12th" (Korean "날짜: 12월 12일"), its year too when not this one. */
function madeWhen(t: Words, language: string, at: Date): string {
  if (at.toDateString() === new Date().toDateString()) return t("headMadeToday");
  const year = at.getFullYear() === new Date().getFullYear() ? {} : { year: "numeric" as const };
  let day = new Intl.DateTimeFormat(language, { ...year, month: "long", day: "numeric" }).format(at);
  if (language.startsWith("en")) {
    const n = at.getDate();
    const th = n % 10 === 1 && n !== 11 ? "st" : n % 10 === 2 && n !== 12 ? "nd" : n % 10 === 3 && n !== 13 ? "rd" : "th";
    day = day.replace(String(n), `${n}${th}`);
  }
  return t("headMadeOn", { date: day });
}

export function MadeChannelHead(props: { t: Words; language: string; id: string; name: string; me?: string; names: Record<string, string>; archived?: boolean }) {
  const { t, id } = props;
  const [made, setMade] = useState<Made | null>(null);
  const guest = useGuest();
  // A frontline member adds nobody and no template (guest.ts).
  const frontline = useFrontline();
  // quiet: who made it is said once read; its name shows meanwhile.
  const read = () => void callMethod("conversations.info", { channel: id }).then((answer) => answer.ok && setMade(answer.channel));
  useEffect(read, [id]);
  // A description set (here or elsewhere) shows at once.
  useLive((event) => {
    if (event.channel === id && event.type === "message" && event.subtype === "channel_purpose") read();
  });
  const mark = made?.is_private ? <I.Lock size={26} /> : <I.Hash size={26} />;
  const title = props.archived ? t("archivedName", { channel: props.name }) : props.name;
  const own = (
    <strong className="m-head-name">
      {props.archived ? <I.Archive size={18} /> : made?.is_private ? <I.Lock size={16} /> : <I.Hash size={16} />}
      {title}
    </strong>
  );
  const when = made?.created ? madeWhen(t, props.language, new Date(made.created * 1000)) : "";
  const mine = made?.creator === props.me;
  const line = t(mine ? "headMadeByYou" : "headMadeBy", { date: when, creator: props.names[made?.creator ?? ""] ?? "", name: "\u0000" });
  const [before, after = ""] = line.split("\u0000");
  const purpose = made?.purpose?.value?.trim();
  const cards = Boolean(made && !props.archived && !purpose);
  const people = () => broadcast({ type: "open_add_people", channel: id, alone: true });
  const templates = () => broadcast({ type: "open_channel_templates", channel: id });
  return (
    <div className="m-made-head">
      <h2 className="m-made-title">{props.archived ? <I.Archive size={26} /> : mark}{title}</h2>
      {made && (
        <p className="m-made-about">
          {before}{own}{after}{" "}
          {purpose && <SlackText text={purpose} names={props.names} me={props.me ?? ""} />}
          {purpose && !props.archived && (
            <>
              {" ("}
              <button type="button" className="m-link-button" onClick={() => broadcast({ type: "edit_about", what: "purpose", channel: id })}>{t("editDescription")}</button>
              {")"}
            </>
          )}
        </p>
      )}
      {cards && (
        <HeadCards>
          {!frontline && <HeadCard tone="purple" title={t("headAddPeople")} mark={<I.PersonPlus size={48} />} onClick={people} />}
          <HeadCard tone="teal" title={t("headAddDescription")} mark={<I.Edit size={48} />} onClick={() => broadcast({ type: "edit_about", what: "purpose", channel: id })} />
          {!guest && !frontline && <HeadCard tone="green" title={t("ctPick")} mark={<I.Copy size={48} />} onClick={templates} />}
        </HeadCards>
      )}
      {made && !props.archived && !cards && !frontline && (
        <div className="m-made-buttons">
          <button type="button" className="m-outline m-small" onClick={people}>
            <I.PersonPlus size={16} /> {t("headAddPeople")}
          </button>
          {!guest && (
            <button type="button" className="m-outline m-small" onClick={templates}>
              <I.Copy size={16} /> {t("ctPick")}
            </button>
          )}
        </div>
      )}
    </div>
  );
}
