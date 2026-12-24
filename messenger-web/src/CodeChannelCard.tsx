// What the messages code channels were made from show of them: under its words,
// the line each session began with (whom it was handed to and where — the
// message's own words, kept as they are in every language) and then each
// channel's card — its icon or its pull request's, its name and how its work
// stands, "코드 채널", its newest message where the channel asks to be looked
// at, and who is in it and how many messages it has, or how long its agent has
// been at it. Pressed, the card opens the channel; one the reader doesn't see
// is only a private channel, as a message's mention of it is, and leads
// nowhere. Its row in the sidebar and its name in a message show the same card
// while the pointer rests on them (useCodeHover).
import { useEffect, useRef, useState, type CSSProperties, type PointerEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { callMethod, list } from "./api";
import { useChannelName } from "./channelNames";
import { CodeBoxMark, CodeStateLabel, CodeStateMark } from "./CodeStateMark";
import { ORIGIN_STATUS, type CodeChannel } from "./codeChannels";
import { markOf, stateOf, useCodeState, type CodeState } from "./codeStates";
import { agoWords } from "./DeletedFiles";
import * as I from "./icons";
import { broadcast, useLive } from "./liveBus";
import { MrkdwnText } from "./MessageText";
import { plainLines } from "./mrkdwn";
import type { RawChannel } from "./raw";
import { richBlocks, toText } from "./richtext";
import { useMinute } from "./threadTime";
import { Avatar } from "./ui";
import type { Words } from "./words";
import "./codeChannelCard.css";

type Block = { type?: string; block_id?: string; elements?: { type?: string; text?: string }[] };

/** The line of each, from the message's blocks: its words, the channel named by its card's name where the reader is told it. */
function lineOf(blocks: unknown, code: CodeChannel): string {
  const block = (Array.isArray(blocks) ? (blocks as Block[]) : []).find((one) => one.block_id === ORIGIN_STATUS + code.channel_id);
  const text = block?.elements?.find((one) => one.type === "mrkdwn")?.text ?? "";
  return !code.channel_name ? text : text.replace(`<#${code.channel_id}>`, `<#${code.channel_id}|${code.channel_name.replace(/[|>]/g, " ")}>`);
}

export function CodeChannelCards(props: { t: Words; language: string; channels: CodeChannel[]; blocks: unknown; names: Record<string, string>; me: string }) {
  const { t, names, me } = props;
  const lines = props.channels.map((code) => [code.channel_id, lineOf(props.blocks, code)] as const).filter(([, line]) => line);
  return (
    <div className="m-code-origin">
      {lines.map(([id, line]) => <div key={id} className="m-code-origin-line"><MrkdwnText text={line} names={names} me={me} /></div>)}
      {props.channels.map((code) => <OriginCard key={code.channel_id} t={t} language={props.language} code={code} names={names} />)}
    </div>
  );
}

/** One of them: a card to press, or one that says only that there is a private channel — while the reader doesn't see
 * it: the server gave no name, or none any more. */
function OriginCard({ t, language, code, names }: { t: Words; language: string; code: CodeChannel; names: Record<string, string> }) {
  const known = useChannelName(code.channel_id);
  if (known === null || !(known || code.channel_name)) {
    return (
      <div className="m-code-card">
        <span className="m-code-card-main">
          <span className="m-code-card-icon" aria-hidden="true"><CodeBoxMark /></span>
          <span className="m-code-card-words">
            <strong><I.Lock size={14} /><bdi>{t("privateChannelMark")}</bdi></strong>
            <small>{t("codeChannelKind")}</small>
          </span>
        </span>
      </div>
    );
  }
  return (
    <button type="button" className="m-code-card" onClick={() => broadcast({ type: "open_message", channel: code.channel_id })}>
      <CodeCard t={t} language={language} id={code.channel_id} name={known || code.channel_name} locked={code.is_private} names={names} />
    </button>
  );
}

// How soon after something changed in one its card is read again, in milliseconds.
const READ_AGAIN = 1000;

/** A code channel as its card tells it — itself with its newest message and how many it has (the server counts them
 * all), and who is in it —, read once it shows and again as it changes; nothing where the reader may not read it. */
function useInside(id: string) {
  const [inside, setInside] = useState<{ people: string[]; channel: RawChannel } | null>(null);
  const again = useRef(0);
  const alive = useRef(true);
  const read = () => {
    void Promise.all([callMethod("conversations.members", { channel: id, limit: "4" }), callMethod("conversations.info", { channel: id, include_num_messages: "true" })]).then(([members, info]) => {
      // quiet: the card says what it knows of the channel meanwhile.
      if (alive.current && members.ok && info.ok) setInside({ people: list<string>(members, "members") ?? [], channel: info.channel });
    });
  };
  useEffect(() => {
    alive.current = true;
    read();
    return () => {
      alive.current = false;
      window.clearTimeout(again.current);
    };
  }, [id]);
  useLive((event) => {
    if (!(event.type === "message" && event.channel === id) && !(event.type === "agent_session" && event.channel === id && !event.thread_ts)) return;
    window.clearTimeout(again.current);
    again.current = window.setTimeout(read, READ_AGAIN);
  });
  return inside;
}

/** The card's own inside, wherever it stands. */
function CodeCard({ t, language, id, name, locked, names }: { t: Words; language: string; id: string; name: string; locked?: boolean; names: Record<string, string> }) {
  const inside = useInside(id);
  const kept = useCodeState(id);
  const state = kept ?? (inside ? stateOf(inside.channel) : undefined);
  const mark = state && markOf(state);
  const last = inside?.channel.latest;
  // Where it is only being worked on or idle, its words can wait.
  const archived = Boolean(state?.archived);
  const asks = Boolean(mark && mark !== "idle" && mark !== "working" && !archived);
  const called = inside?.channel.name ?? name;
  const shown = asks && last && !last.subtype?.startsWith("channel_") ? last : undefined;
  // One the reader is known to see keeps its room while it is read, so what stands under it doesn't move.
  const waits = !inside && Boolean(kept);
  useMinute();
  const blocks = shown ? richBlocks(shown.blocks) : [];
  return (
    <>
      <span className="m-code-card-main">
        <span className="m-code-card-icon" aria-hidden="true"><CodeBoxMark state={state} /></span>
        <span className="m-code-card-words">
          <strong>
            {archived ? <I.Archive size={15} /> : locked ?? inside?.channel.is_private ? <I.Lock size={14} /> : <I.Hash size={15} />}
            <bdi>{archived ? t("archivedName", { channel: called }) : called}</bdi>
            {state && <CodeStateLabel t={t} state={state} />}
          </strong>
          <small>{t("codeChannelKind")}</small>
        </span>
      </span>
      {waits && asks && <span className="m-code-card-last" aria-hidden="true"><span>&nbsp;</span><span className="m-code-card-words-last">&nbsp;</span></span>}
      {shown && (
        <span className="m-code-card-last">
          <span>
            <Avatar id={shown.user ?? ""} name={names[shown.user ?? ""] ?? ""} size={20} />
            <strong>{names[shown.user ?? ""] ?? shown.username}</strong>
            {Date.now() / 1000 - Number(shown.ts) < 60 ? t("justNow") : agoWords(language, Number(shown.ts))}
          </span>
          <span className="m-code-card-words-last" dir="auto">{plainLines(blocks.length > 0 ? blocks.map((block) => toText(block.elements)).join("\n") : (shown.text ?? ""), names)}</span>
        </span>
      )}
      {state && mark === "working" && !archived ? (
        <span className="m-code-card-foot"><CodeStateMark t={t} state={state} /><WorkingFor t={t} state={state} /></span>
      ) : waits ? <span className="m-code-card-foot">&nbsp;</span> : inside && (
        <span className="m-code-card-foot">
          <span className="m-code-card-people">{inside.people.slice(0, 3).map((one) => <Avatar key={one} id={one} name={names[one] ?? ""} size={24} />)}</span>
          {t("codeChannelSaid", { count: inside.channel.num_messages ?? 0 })}
        </span>
      )}
    </>
  );
}

// An agent that says it is working counts as working for an hour: it said so an hour before that ends.
const WORKING_LASTS = 3600;

/** How long an agent has been working, counted as it goes. */
function WorkingFor({ t, state }: { t: Words; state: CodeState }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const tick = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(tick);
  }, []);
  const seconds = Math.max(0, Math.floor(now / 1000) - (state.until - WORKING_LASTS));
  return <>{seconds < 60 ? t("codeWorkingSeconds", { count: seconds }) : t("codeWorkingMinutes", { count: Math.floor(seconds / 60) })}</>;
}

// How long the pointer rests on a name before its card shows, in milliseconds.
const REST = 500;

/** A code channel's card shown while the pointer rests on what names it: after it as the screen reads (a row of the
 * sidebar), or over its middle (a name in a message), under it where there is no room above. */
export function useCodeHover(o: { t: Words; language: string; id: string; name: string; names: Record<string, string>; where: "after" | "over" } | null): {
  on: { onPointerEnter?: (event: PointerEvent<HTMLElement>) => void; onPointerLeave?: () => void; onPointerDown?: () => void };
  card: ReactNode;
} {
  const [at, setAt] = useState<DOMRect | null>(null);
  const timer = useRef(0);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  if (!o) return { on: {}, card: null };
  const away = () => (window.clearTimeout(timer.current), setAt(null));
  const on = {
    onPointerEnter: (event: PointerEvent<HTMLElement>) => {
      if (event.pointerType !== "mouse") return;
      const rect = event.currentTarget.getBoundingClientRect();
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => setAt(rect), REST);
    },
    onPointerLeave: away,
    onPointerDown: away,
  };
  if (!at) return { on, card: null };
  const { start, end } = sidesOf(at);
  const place: CSSProperties = o.where === "after"
    ? { insetInlineStart: Math.min(end, window.innerWidth - 436), ...(at.top > window.innerHeight / 2 ? { bottom: Math.max(8, window.innerHeight - at.bottom - 60) } : { top: at.top }) }
    : { insetInlineStart: Math.max(8, Math.min((start + end) / 2 - 170, window.innerWidth - 348)), ...(at.top > 240 ? { bottom: window.innerHeight - at.top + 4 } : { top: at.bottom + 4 }) };
  return {
    on,
    card: createPortal(<div className={`m-code-card m-code-hover${o.where === "after" ? " m-code-hover-after" : ""}`} role="tooltip" style={place}><CodeCard t={o.t} language={o.language} id={o.id} name={o.name} names={o.names} /></div>, document.body),
  };
}
