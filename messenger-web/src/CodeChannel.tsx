// A code channel: an agent's channel for one session. Above its box stand, at
// its start, stopping the agent while it works (when it listens for that) and,
// at its end, the agent's links and actions — a link opens, an action tells
// the agent —, or that there is no branch yet; once the work is done, putting
// the channel away in their place. Its agent's commands are among the box's.
import { useEffect, useState, useSyncExternalStore } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { useSession } from "./AgentSession";
import { ArchiveAsk } from "./ArchiveAsk";
import { CodeStateMark } from "./CodeStateMark";
import { markOf, useCodeState } from "./codeStates";
import * as I from "./icons";
import { useLive } from "./liveBus";
import type { Words } from "./words";
import { linkTarget } from "./mrkdwn";
import "./codeChannel.css";

export type CodeCommand = { command: string; description: string; usage_hint?: string; app_id: string; app_name: string };
type BarItem = { key: string; label: string; icon?: string; url?: string; item_type?: string };
export type CodeChannelInfo = {
  pr_status: string; context_bar_items: BarItem[]; commands: CodeCommand[];
  // Its agent, and the message it was made from, where the reader may read it.
  agent_user_id?: string;
  origin_link?: { channel_id: string; ts: string };
};

let known: Record<string, CodeChannelInfo> = {};
const heard = new Set<() => void>();
const hear = (tell: () => void) => (heard.add(tell), () => void heard.delete(tell));
const keep = (channel: string, info: CodeChannelInfo) => {
  known = { ...known, [channel]: info };
  for (const tell of heard) tell();
};
const asking = new Set<string>();

// Read once for all that ask as it opens.
function ask(channel: string) {
  if (asking.has(channel)) return;
  asking.add(channel);
  void callMethod("agents.conversations.info", { channel_id: channel }).then((answer) => {
    asking.delete(channel);
    // quiet: what it shows is drawn once read, and as the live line tells of changes.
    if (answer.ok) keep(channel, answer.agent_channel as CodeChannelInfo);
  });
}

/** A code channel's agents' commands, as last read. */
export function codeCommands(channel?: string): CodeCommand[] {
  return (channel && known[channel]?.commands) || [];
}

/** What a code channel shows, read and kept as it changes. */
export function useCodeChannel(channel?: string): CodeChannelInfo | null {
  useEffect(() => {
    if (channel) ask(channel);
  }, [channel]);
  useLive((event) => {
    if (event.type !== "agent_channel_changed" || !channel || event.channel_id !== channel) return;
    keep(channel, { ...known[channel], ...(event as unknown as CodeChannelInfo) });
  });
  return useSyncExternalStore(hear, () => (channel ? (known[channel] ?? null) : null));
}

const ICONS: Record<string, typeof I.Code> = {
  branch: I.Branch, folder: I.Folder, hierarchy: I.Hierarchy, "life-ring": I.Lifebuoy, link: I.LinkIcon, globe: I.Globe, terminal: I.Terminal, code: I.Code, search: I.Search,
  lock: ({ size }) => <I.Lock size={size} />,
};

function BarEnd({ t, channel, items }: { t: Words; channel: string; items: BarItem[] }) {
  if (items.length === 0) return <span className="m-context-item">{t("codeNoBranch")}</span>;
  return (
    <div className="m-context-bar" role="toolbar" aria-label={t("contextBar")}>
      {items.map((item) => {
        const Icon = ICONS[item.icon ?? ""];
        const words = <>{Icon && <Icon size={16} />}<span>{item.label}</span></>;
        const target = item.url ? linkTarget(item.url) : null;
        if (item.item_type === "action") {
          return <button key={item.key} type="button" className="m-context-item" onClick={() => void act("agents.conversations.act", { channel_id: channel, key: item.key })}>{words}</button>;
        }
        return target ? <a key={item.key} className="m-context-item" href={target} target="_blank" rel="noreferrer">{words}</a> : <span key={item.key} className="m-context-item">{words}</span>;
      })}
    </div>
  );
}

/** Above the box: the agent's work at the start, its bar at the end. inside: whether the reader is in it. */
export function CodeChannelBar({ t, channel, info, inside }: { t: Words; channel: string; info: CodeChannelInfo | null; inside: boolean }) {
  const state = useCodeState(channel);
  const session = useSession(channel);
  const mark = state && markOf(state);
  // Closed once for this look at it: the work is still done, and the next look asks again.
  const [kept, setKept] = useState(false);
  const [asked, setAsked] = useState(false);
  const items = info?.context_bar_items ?? [];
  if (mark === "done" && inside && !kept) {
    return (
      <section className="m-code-finished" aria-label={t("codeDoneTitle")}>
        <strong><I.Broom size={16} />{t("codeDoneTitle")}</strong>
        <p>{t("codeDoneAbout")}</p>
        <button type="button" className="m-outline" onClick={() => setAsked(true)}>{t("codeDoneArchive")}</button>
        <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setKept(true)}><I.Close size={16} /></button>
        {asked && <ArchiveAsk t={t} channel={channel} onClose={() => setAsked(false)} />}
      </section>
    );
  }
  return (
    <div className="m-code-channel">
      {mark === "working" && state && (session?.stoppable && inside ? (
        <button type="button" className="m-code-working-now" onClick={() => void act("agents.sessions.stop", { channel_id: channel })}>
          <CodeStateMark t={t} state={state} />{t("codeStopAgent")}
        </button>
      ) : (
        <span className="m-code-working-now" role="status"><CodeStateMark t={t} state={state} />{t("sessionWorking")}</span>
      ))}
      <div className="m-code-channel-end">{info && <BarEnd t={t} channel={channel} items={items} />}</div>
    </div>
  );
}
