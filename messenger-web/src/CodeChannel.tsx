// A code channel, as Slack's: an agent's channel for one session, whose
// header says its pull request's state, with the agent's bar of links and
// actions above the box — a link opens, an action tells the agent — and its
// commands among the box's.
import { useEffect, useState } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { SessionBar } from "./AgentSession";
import { useLive } from "./liveBus";
import type { Words } from "./words";
import { linkTarget } from "./mrkdwn";

export type CodeCommand = { command: string; description: string; usage_hint?: string; app_id: string; app_name: string };
type BarItem = { key: string; label: string; icon?: string; url?: string; item_type?: string };
export type CodeChannelInfo = { pr_status: string; context_bar_items: BarItem[]; commands: CodeCommand[] };

const known = new Map<string, CodeChannelInfo>();

/** A code channel's agents' commands, as last read. */
export function codeCommands(channel?: string): CodeCommand[] {
  return (channel && known.get(channel)?.commands) || [];
}

/** What a code channel shows, read and kept as it changes. */
export function useCodeChannel(channel?: string): CodeChannelInfo | null {
  const [info, setInfo] = useState<CodeChannelInfo | null>(channel ? (known.get(channel) ?? null) : null);
  useEffect(() => {
    if (!channel) return setInfo(null);
    void callMethod("agents.conversations.info", { channel_id: channel }).then((answer) => {
      // quiet: its bar is drawn once read, and as the live line tells of changes.
      if (!answer.ok) return;
      known.set(channel, answer.agent_channel as CodeChannelInfo);
      setInfo(answer.agent_channel as CodeChannelInfo);
    });
  }, [channel]);
  useLive((event) => {
    if (event.type !== "agent_channel_changed" || !channel || event.channel_id !== channel) return;
    const next = event as unknown as CodeChannelInfo;
    known.set(channel, next);
    setInfo(next);
  });
  return info;
}

/** The pull request's state in the header. */
const PR_WORDS = { open: "pr_open", draft: "pr_draft", merged: "pr_merged", closed: "pr_closed", blocked: "pr_blocked" } as const;

export function PRStatus({ t, status }: { t: Words; status?: string }) {
  const words = PR_WORDS[status as keyof typeof PR_WORDS];
  if (!words) return null;
  return <span className={`m-pr-status m-pr-${status}`}>{t(words)}</span>;
}

/** Above the box: the session's status, and the agent's bar. */
export function CodeChannelBar({ t, channel, info }: { t: Words; channel: string; info: CodeChannelInfo | null }) {
  return (
    <div className="m-code-channel">
      <SessionBar t={t} channel={channel} />
      {info && info.context_bar_items.length > 0 && (
        <div className="m-context-bar" role="toolbar" aria-label={t("contextBar")}>
          {info.context_bar_items.map((item) =>
            item.item_type === "action" ? (
              <button key={item.key} type="button" className="m-context-item" onClick={() => void act("agents.conversations.act", { channel_id: channel, key: item.key })}>
                {item.label}
              </button>
            ) : item.url && linkTarget(item.url) ? (
              <a key={item.key} className="m-context-item" href={linkTarget(item.url)!} target="_blank" rel="noreferrer">{item.label}</a>
            ) : (
              <span key={item.key} className="m-context-item">{item.label}</span>
            ),
          )}
        </div>
      )}
    </div>
  );
}
