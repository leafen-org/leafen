// A code channel's tabs its agents set: a page of HTML, shown apart and kept to
// the addresses its agent named; a diff (the Code tab); blocks; a pull
// request's link. A canvas or a list opens as itself.
import { useEffect, useRef, useState } from "react";

import { callMethod } from "./api";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { Blocks } from "./kit/Blocks";
import { linkTarget } from "./mrkdwn";
import { unheard } from "./unheard";
import type { LiveEvent } from "./live";
import type { Words } from "./words";

export type AgentView = { view_id: string; type: string; view_key?: string; name?: string; canvas_id?: string; list_id?: string; pr_url?: string };
type Shown = AgentView & { content?: string; csp?: string[]; blocks?: unknown; base_branch?: string; head_branch?: string };

// What may change a channel's tabs, or what the reader is shown of them: the
// tabs themselves, a file deleted, a channel left — a page may be a file read
// there alone —, or any of it unheard while the line was down.
const TOLD = /^(agent_views_|file_|channel_left$|group_left$)/;
const changes = (event: LiveEvent, channel?: string) =>
  event.type === "agent_views_changed" ? event.channel_id === channel : /^(file_deleted|channel_left|group_left)$/.test(event.type) || unheard(event, TOLD);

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
    if (changes(event, channel)) read();
  });
  return views;
}

/** A tab's words: its name, else what it is. */
export function viewWords(t: Words, view: AgentView): string {
  if (view.view_id === "code") return t("agentCodeTab");
  return view.name || view.view_key || t(view.type === "pull_request" ? "agentPRTab" : view.type === "diff" ? "agentDiffTab" : "agentPageTab");
}

/** A tab's mark, by what it is. */
export const viewMark = (type: string) =>
  type === "canvas" ? I.Canvas : type === "list" ? I.ListTable : type === "html" ? I.Eye : type === "pull_request" ? I.PullRequest : I.Code;

/** Leads whoever looks at a page to the one that took its place: one made of another file is another tab, under the same key. */
export function useReplacedView(views: AgentView[], view: string | undefined, open?: (place: ReturnType<typeof viewPlace>) => void) {
  const known = useRef<AgentView[]>([]);
  useEffect(() => {
    const was = known.current.find((one) => view === `agent:${one.view_id}`);
    known.current = views;
    const now = was?.view_key && !views.some((one) => one.view_id === was.view_id) && views.find((one) => one.view_key === was.view_key && one.type === was.type);
    if (now) open?.(viewPlace(now));
  }, [views]);
}

/** Where a tab is opened, as the conversation's screen names its places. */
export const viewPlace = (view: AgentView) =>
  view.type === "canvas" && view.canvas_id ? `canvas:${view.canvas_id}` as const : view.type === "list" && view.list_id ? `list:${view.list_id}` as const : `agent:${view.view_id}` as const;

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
    if (changes(event, channel)) read();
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
