// The beginning of a channel someone made: its name big, who made it and when
// ("the very beginning of" it), what it is for — its description with a link to
// edit it and buttons to add people and to choose a template of canvases, lists
// and workflows (channelTemplates); without a description, cards for those and
// for adding one (HeadCards.tsx). An archived one says it is, without either.
// There is no button to email the channel: a channel has no address of its own,
// as the server takes in no mail.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { acts, useChannelRules } from "./channelRules";
import type { ConversationObject } from "./conversationsWire.generated";
import * as I from "./icons";
import { mayAddAndLeave, useFrontline, useGuest } from "./guest";
import { HeadCard, HeadCards } from "./HeadCards";
import { broadcast, useLive } from "./liveBus";
import { SlackText } from "./mrkdwn";
import { longDay } from "./threadTime";
import { UserMention } from "./UserMention";
import type { Words } from "./words";
import "./channelHead.css";

type Made = Pick<ConversationObject, "creator" | "created" | "is_private" | "purpose">;

/** When a channel was made, as the beginning says it: "on December 12th" (Korean "날짜: 12월
 * 12일"), its year too when not this one. */
function madeWhen(t: Words, language: string, at: Date): string {
  if (at.toDateString() === new Date().toDateString()) return t("headMadeToday");
  return t("headMadeOn", { date: longDay(language, at) });
}

export function MadeChannelHead(props: { t: Words; language: string; id: string; name: string; me?: string; names: Record<string, string>; archived?: boolean;
  // Whether the reader is in it and may post there: a template is laid out by who may.
  posts?: boolean;
}) {
  const { t, id } = props;
  const [made, setMade] = useState<Made | null>(null);
  const guest = useGuest();
  // A frontline member adds nobody and no template; a guest no template and no description, and adds people only
  // to a private channel they are in, as a guest of many (guest.ts).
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
    <strong className="m-head-name" dir="auto">
      {props.archived ? <I.Archive size={18} /> : made?.is_private ? <I.Lock size={16} /> : <I.Hash size={16} />}
      {title}
    </strong>
  );
  const when = made?.created ? madeWhen(t, props.language, new Date(made.created * 1000)) : "";
  const mine = made?.creator === props.me;
  const maker = made?.creator && !mine ? <UserMention id={made.creator} name={props.names[made.creator] ?? made.creator} me={props.me ?? ""} /> : null;
  const purpose = made?.purpose?.value?.trim();
  const people = () => broadcast({ type: "open_add_people", channel: id, alone: true });
  const adds = mayAddAndLeave(guest, { is_private: made?.is_private }, frontline);
  const rules = useChannelRules(id);
  const describes = !guest && acts(rules, "can_set_purpose");
  // The cards while it has no description, where any of them is the reader's to press.
  const cards = Boolean(made && !props.archived && !purpose && (adds || !guest));
  const picks = !guest && !frontline && props.posts !== false;
  const templates = () => broadcast({ type: "open_channel_templates", channel: id });
  return (
    <div className="m-made-head">
      <h2 className="m-made-title">{props.archived ? <I.Archive size={26} /> : mark}<bdi>{title}</bdi></h2>
      {made && (
        <p className="m-made-about">
          {sentencePlaces({ name: own, creator: maker }, (at) => t(mine ? "headMadeByYou" : "headMadeBy", { date: when, ...at }))}{" "}
          {purpose && <bdi><SlackText text={purpose} names={props.names} me={props.me ?? ""} /></bdi>}
          {purpose && !props.archived && describes && (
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
          {adds && <HeadCard tone="purple" title={t("headAddPeople")} mark={<I.PersonPlus size={48} />} onClick={people} />}
          {describes && <HeadCard tone="teal" title={t("headAddDescription")} mark={<I.Edit size={48} />} onClick={() => broadcast({ type: "edit_about", what: "purpose", channel: id })} />}
          {picks && <HeadCard tone="green" title={t("ctPick")} mark={<I.Copy size={48} />} onClick={templates} />}
        </HeadCards>
      )}
      {made && !props.archived && !cards && (adds || picks) && (
        <div className="m-made-buttons">
          {adds && (
            <button type="button" className="m-outline m-small" onClick={people}>
              <I.PersonPlus size={16} /> {t("headAddPeople")}
            </button>
          )}
          {picks && (
            <button type="button" className="m-outline m-small" onClick={templates}>
              <I.Copy size={16} /> {t("ctPick")}
            </button>
          )}
        </div>
      )}
    </div>
  );
}
