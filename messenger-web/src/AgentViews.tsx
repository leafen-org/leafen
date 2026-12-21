// A code channel's tabs its agents set, as Slack's: a page of HTML, shown
// apart and kept to the addresses its agent named; a diff (the Code tab);
// blocks; a pull request's link. A canvas or a list opens as itself.
import { useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";
import { Blocks } from "./kit/Blocks";
import type { Words } from "./words";
import { linkTarget } from "./mrkdwn";

export type AgentView = { view_id: string; type: string; view_key?: string; name?: string; canvas_id?: string; list_id?: string; pr_url?: string };
type Shown = AgentView & { content?: string; csp?: string[]; blocks?: unknown; base_branch?: string; head_branch?: string };

/** A code channel's tabs, read and kept as they change. */
export function useAgentViews(channel?: string): AgentView[] {
  const [views, setViews] = useState<AgentView[]>([]);
  // One that couldn't be read keeps what was known, and is asked for again.
  const asked = useRef({ channel: "", again: 0 });
  const read = () => {
    window.clearTimeout(asked.current.again);
    if (asked.current.channel !== channel) setViews([]);
    asked.current.channel = channel ?? "";
    if (!channel) return;
    void callMethod("agents.conversations.views", { channel_id: channel }).then((answer) => {
      if (asked.current.channel !== channel) return;
      if (answer.ok) setViews((answer.session_views as AgentView[]) ?? []);
      else asked.current.again = window.setTimeout(read, 5000);
    });
  };
  useEffect(() => {
    read();
    return () => window.clearTimeout(asked.current.again);
  }, [channel]);
  useLive((event) => {
    if (event.type === "agent_views_changed" && event.channel_id === channel) read();
  });
  return views;
}

/** A tab's words: its name, else what it is. */
export function viewWords(t: Words, view: AgentView): string {
  if (view.view_id === "code") return t("agentCodeTab");
  return view.name || view.view_key || t(view.type === "pull_request" ? "agentPRTab" : view.type === "diff" ? "agentDiffTab" : "agentPageTab");
}

/** A page's own walls: nothing of the messenger's, and only the addresses its agent named. */
function walled(content: string, csp: string[]): string {
  const allowed = csp.join(" ");
  const policy = `default-src 'none'; script-src 'unsafe-inline' ${allowed}; style-src 'unsafe-inline' ${allowed}; img-src data: ${allowed}; font-src ${allowed}; connect-src ${allowed}`;
  return `<meta http-equiv="Content-Security-Policy" content="${policy.replace(/"/g, "&quot;")}">${content}`;
}

/** A diff, its lines marked as taken out or put in. */
function DiffLines({ text }: { text: string }) {
  return (
    <pre className="m-diff">
      {text.split("\n").map((line, at) => (
        <span key={at} className={line.startsWith("@@") ? "m-diff-hunk" : line.startsWith("+") && !line.startsWith("+++") ? "m-diff-add" : line.startsWith("-") && !line.startsWith("---") ? "m-diff-del" : undefined}>
          {line}
          {"\n"}
        </span>
      ))}
    </pre>
  );
}

export function AgentViewPane({ t, channel, view }: { t: Words; channel: string; view: string }) {
  const [shown, setShown] = useState<Shown | null>(null);
  const [why, setWhy] = useState("");
  const read = () =>
    void callMethod("agents.conversations.getView", { channel_id: channel, view_id: view }).then((answer) =>
      answer.ok ? (setShown(answer.view as Shown), setWhy("")) : setWhy(answer.error));
  useEffect(read, [channel, view]);
  useLive((event) => {
    if (event.type === "agent_views_changed" && event.channel_id === channel) read();
  });
  if (why) return <p className="m-empty">{t("agentViewGone")}</p>;
  if (!shown) return <p className="m-kit-none m-dim" role="status">{t("kitLoading")}</p>;
  return (
    <div className="m-agent-view">
      {shown.type === "html" ? (
        <iframe className="m-agent-page" title={viewWords(t, shown)} sandbox="allow-scripts" srcDoc={walled(shown.content ?? "", shown.csp ?? [])} />
      ) : shown.type === "diff" ? (
        <DiffLines text={shown.content ?? ""} />
      ) : shown.type === "block_kit" ? (
        <div className="m-kit-home"><Blocks blocks={shown.blocks} /></div>
      ) : shown.type === "pull_request" ? (
        <div className="m-agent-pr">
          <strong>{shown.name || shown.view_key}</strong>
          {linkTarget(shown.pr_url ?? "") ? <a href={linkTarget(shown.pr_url ?? "")!} target="_blank" rel="noreferrer">{shown.pr_url}</a> : <span>{shown.pr_url}</span>}
          <p className="m-dim">{t("agentPRElsewhere")}</p>
        </div>
      ) : null}
    </div>
  );
}
