// What a message has under its words: an app's blocks and cards, a
// workflow's buttons, what it forwards, the contact or section it shares, its files,
// and the cards of what it links to. All of it is drawn here, each part in a boundary of its own: a
// value no part knew to expect leaves that part alone undrawn, the message's
// words and the conversation around it as they were.
import { type ReactNode } from "react";

import { CodeChannelCards } from "./CodeChannelCard";
import { withoutOrigin } from "./codeChannels";
import { ContactCard } from "./ContactCard";
import { SharedCard } from "./Forward";
import { GivenCards } from "./GivenCards";
import { givenIn } from "./givenLinks";
import { drawn } from "./kit/model";
import { MessageKit } from "./kit/MessageKit";
import { LinkCards } from "./LinkPreview";
import type { MessageActions, ShownMessage } from "./Message";
import { MessageLinkCard } from "./MessageLinkCards";
import { messagesIn } from "./messageLinks";
import { saysAsked, serversCard } from "./askedCard";
import { MessageButtons } from "./MessageButtons";
import { MessageFiles } from "./MessageFiles";
import { setMyPref, useMyPref } from "./myPrefs";
import { ScreenBoundary } from "./ScreenBoundary";
import { ServiceLinkCards } from "./ServiceLinkCards";
import { linksIn } from "./serviceLinks";
import { SharedSectionCard } from "./SharedSectionCard";
import { WorkObjectCard } from "./WorkObject";
import type { Words } from "./words";

export function MessageParts(props: {
  t: Words;
  language: string;
  message: ShownMessage;
  names: Record<string, string>;
  actions: MessageActions;
  channel: string;
  // Whose it is, and when, as its files say it.
  sender: string;
  at: Date;
  // Whether its blocks are an app's to draw whole, or buttons the messenger
  // itself answers.
  kit: boolean;
  buttons: boolean;
  // Only shown, as in a window about the message: nothing in them is to press.
  still?: boolean;
}) {
  const { t, language, message, names, actions, channel, still } = props;
  const me = actions.me;
  const parts: [string, ReactNode][] = [];
  if (props.kit) {
    const blocks = withoutOrigin(message.blocks);
    parts.push(["kit", <MessageKit channel={channel} ts={message.ts} ephemeral={message.ephemeral} blocks={drawn(blocks) ? blocks : undefined} cards={message.cards} language={language} />]);
  }
  if (props.buttons) parts.push(["buttons", <MessageButtons blocks={message.blocks} names={names} me={me} card={serversCard(message)}
    onPress={actions.onPress && ((value) => actions.onPress!(message.ts, value))} />]);
  if (message.codeChannels) parts.push(["code", <CodeChannelCards t={t} language={language} channels={message.codeChannels} blocks={message.blocks} names={names} me={me} />]);
  for (const one of message.shared ?? []) parts.push([`shared ${one.channelID} ${one.ts}`, <SharedCard t={t} language={language} shared={one} names={names} me={me} />]);
  if (message.contact) parts.push(["contact", <ContactCard t={t} contact={message.contact} />]);
  if (message.section) parts.push([`section ${message.section}`, <SharedSectionCard t={t} id={message.section} />]);
  if (message.files) parts.push(["files", <MessageFiles t={t} language={language} files={message.files} me={message.sending ? "" : me} sender={props.sender} at={props.at}
    channel={channel} ts={message.sending ? undefined : message.ts} thread={message.thread} still={still} onThread={actions.onThread && (() => actions.onThread!(message.thread ?? message.ts))} />]);
  for (const one of givenIn(linksIn(message.text, message.blocks))) parts.push([`given ${one.id}`, <GivenCards t={t} language={language} given={[one]} names={names} me={me} />]);
  for (const one of messagesIn(message.text, message.blocks)) parts.push([`message ${one.key}`, <MessageLinkCard t={t} language={language} at={one} names={names} me={me}
    onRemove={message.user === me && !still && actions.onRemoveCard ? (url) => actions.onRemoveCard!(message.ts, url) : undefined} />]);
  parts.push(["services", <ServiceLinkCards t={t} text={message.text} blocks={message.blocks} />]);
  for (const one of message.previews ?? []) {
    if (one.entity) parts.push([`entity ${one.id}`, <WorkObjectCard t={t} place={{ channel, ts: message.ts, url: one.url, entity: one.entity, app: one.app }} />]);
  }
  if (message.previews) {
    parts.push(["links", (
      <LinkCards t={t} previews={message.previews.filter((one) => !one.entity)} mine={message.user === me} me={me}
        onRemove={(id, block) => actions.onRemovePreview?.(message.ts, id, block)} />
    )]);
  }
  return <>{parts.map(([key, part]) => <ScreenBoundary key={key} t={t} card of={message}>{still ? <div inert>{part}</div> : part}</ScreenBoundary>)}</>;
}

// The bot's line with buttons (a request to invite someone, to an administrator).
const hasButtons = (blocks: unknown) => Array.isArray(blocks) && blocks.some((block) => (block as { type?: string })?.type === "actions");

/** How a message is drawn: an app's blocks in place of its words (kit), or the buttons the messenger answers itself; words says
 * whether its words stand over what it has. */
export function drawnAs(message: ShownMessage): { kit: boolean; buttons: boolean; words: boolean } {
  const workflow = message.bot?.startsWith("Wf");
  // Another service's bot telling of a request for access, with its buttons (links.requests.decide).
  const asks = message.bot?.startsWith("BACC") || (message.user === "USLACKBOT" && (hasButtons(message.blocks) || saysAsked(message.blocks)));
  // Blocks beyond words stand whoever the message is by: an app may write as
  // the person who let it.
  const blocks = drawn(withoutOrigin(message.blocks));
  const kit = !workflow && !asks && (blocks || Boolean(message.cards));
  return { kit, buttons: Boolean(workflow || asks), words: !(kit && blocks) && Boolean(message.text.trim() || !(message.shared || message.contact || message.section || message.files || kit)) };
}

/** The line whoever invited someone gets as they come (its subtype). */
export const ARRIVED = "joiner_notification_for_inviter";

/** At its end, for whoever it is told to: no more of these. */
export function NoMoreArrivals({ t }: { t: Words }) {
  if (useMyPref("invite_arrivals") === "false") return null;
  return <>{" "}<button type="button" className="m-link-button" onClick={() => void setMyPref("invite_arrivals", "false")}>{t("arrivalsNoMore")}</button></>;
}
