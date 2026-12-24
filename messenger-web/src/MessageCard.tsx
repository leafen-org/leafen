// A message in a window about it (unsending, deleting, unpinning, taking a
// reply out of its channel), in a card: its writer's picture beside their name
// and when it was sent — "오늘", "어제" or its date, then its time —, over all
// it has, drawn as in the conversation: its words, what an app drew, its files,
// what it forwards and links to, its reactions. It is shown and nothing more.
import { useContext, type ReactNode } from "react";

import { KitPlaceContext } from "./kit/screen";
import type { MessageActions, ShownMessage } from "./Message";
import { serversCard } from "./askedCard";
import { drawnAs, MessageParts } from "./MessageParts";
import { MrkdwnText, RichBlocks } from "./MessageText";
import { clockShape } from "./myPrefs";
import { Reactions } from "./Reactions";
import { richBlocks } from "./richtext";
import { longDay } from "./threadTime";
import { Avatar } from "./ui";
import type { Words } from "./words";

/** When a message in a card was sent: its day in words, and its time. */
export function cardWhen(t: Words, language: string, at: Date, now = new Date()): string {
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  const day = at.toDateString() === now.toDateString() ? t("today") : at.toDateString() === yesterday.toDateString() ? t("yesterday") : longDay(language, at);
  return t("cardWhen", { day, time: new Intl.DateTimeFormat(language, clockShape()).format(at) });
}

const nothing = () => undefined;

export function MessageCard(props: {
  t: Words;
  language: string;
  name: string;
  at: Date;
  message: ShownMessage;
  names: Record<string, string>;
  me: string;
  // Its writer's picture as large as in the conversation, the window being of the message as it stands there.
  large?: boolean;
  // A line of the messenger's own: its mark in a picture's place, and what it says.
  mark?: ReactNode;
  said?: ReactNode;
}) {
  const { t, language, message, names, me } = props;
  const channel = useContext(KitPlaceContext)?.channel ?? "";
  const quiet: MessageActions = { me, onReact: nothing, onEdit: nothing, onDelete: nothing, onPin: nothing, onSave: nothing };
  const rich = richBlocks(message.blocks);
  const as = drawnAs(message);
  return (
    <div className={props.large ? "m-unsend-card m-unsend-large" : "m-unsend-card"}>
      {props.mark ? <span className="m-unsend-mark">{props.mark}</span> : <Avatar name={props.name} size={props.large ? 36 : 24} id={message.user} />}
      <div className="m-unsend-body">
        <strong className="m-sender">{props.name}</strong>
        <span className="m-time">{cardWhen(t, language, props.at)}</span>
        {props.said ? <div className="m-unsend-line">{props.said}</div> : (
          <>
            {as.words && (
              <div className="m-text">
                {rich.length > 0 ? <RichBlocks blocks={rich} names={names} me={me} card={serversCard(message)} /> : <MrkdwnText text={message.text} names={names} me={me} />}
                {message.edited && <span className="m-edited"> {t("edited")}</span>}
              </div>
            )}
            <MessageParts t={t} language={language} message={message} names={names} actions={quiet} channel={channel} sender={props.name} at={props.at}
              kit={as.kit} buttons={as.buttons} still />
          </>
        )}
        <div inert><Reactions t={t} message={message} actions={quiet} onMore={nothing} /></div>
      </div>
    </div>
  );
}
