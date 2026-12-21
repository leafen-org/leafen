// What the message a code channel was made from shows of it, as Slack's:
// under its words, the line its session began with ("Started a session with
// @agent in #channel" — the message's own words, kept as Slack writes them in
// every language), and the channel's card — its icon, "# its name", "코드
// 채널", and who is in it and how many messages it has. Pressed, the card
// opens the channel.
import { useEffect, useState } from "react";

import { callMethod, list } from "./api";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { MrkdwnText } from "./MessageText";
import { ORIGIN_STATUS, type CodeChannel } from "./codeChannels";
import { Avatar } from "./ui";
import type { Words } from "./words";
import "./codeChannelCard.css";

type Block = { type?: string; block_id?: string; elements?: { type?: string; text?: string }[] };

/** The line of each, from the message's blocks: its words, the channel named by its card's name. */
function lineOf(blocks: unknown, code: CodeChannel): string {
  const block = (Array.isArray(blocks) ? (blocks as Block[]) : []).find((one) => one.block_id === ORIGIN_STATUS + code.channel_id);
  const text = block?.elements?.find((one) => one.type === "mrkdwn")?.text ?? "";
  return text.replace(`<#${code.channel_id}>`, `<#${code.channel_id}|${code.channel_name.replace(/[|>]/g, " ")}>`);
}

export function CodeChannelCards(props: { t: Words; channels: CodeChannel[]; blocks: unknown; names: Record<string, string>; me: string }) {
  return (
    <>
      {props.channels.map((code) => (
        <div key={code.channel_id} className="m-code-origin">
          {lineOf(props.blocks, code) && <div className="m-code-origin-line"><MrkdwnText text={lineOf(props.blocks, code)} names={props.names} me={props.me} /></div>}
          <CodeChannelCard t={props.t} code={code} names={props.names} />
        </div>
      ))}
    </>
  );
}

/** Who is in it and how many messages it has (the server counts them all), read once it shows; nothing where the reader may not read it. */
function useInside(channel: string) {
  const [inside, setInside] = useState<{ people: string[]; said: number } | null>(null);
  useEffect(() => {
    let alive = true;
    void Promise.all([callMethod("conversations.members", { channel, limit: "4" }), callMethod("conversations.info", { channel, include_num_messages: "true" })]).then(([members, info]) => {
      if (!alive || !members.ok || !info.ok) return;
      setInside({ people: list<string>(members, "members") ?? [], said: info.channel.num_messages ?? 0 });
    });
    return () => {
      alive = false;
    };
  }, [channel]);
  return inside;
}

function CodeChannelCard({ t, code, names }: { t: Words; code: CodeChannel; names: Record<string, string> }) {
  const inside = useInside(code.channel_id);
  return (
    <button type="button" className="m-code-card" onClick={() => broadcast({ type: "open_message", channel: code.channel_id })}>
      <span className="m-code-card-main">
        <span className="m-code-card-icon" aria-hidden="true"><I.Code size={20} /></span>
        <span className="m-code-card-words">
          <strong>{code.is_private ? <I.Lock size={14} /> : "# "}{code.channel_name}</strong>
          <small>{t("codeChannelKind")}</small>
        </span>
      </span>
      {inside && (
        <span className="m-code-card-foot">
          <span className="m-code-card-people">{inside.people.slice(0, 3).map((id) => <Avatar key={id} id={id} name={names[id] ?? ""} size={24} />)}</span>
          {t("codeChannelSaid", { count: inside.said })}
        </span>
      )}
    </button>
  );
}
