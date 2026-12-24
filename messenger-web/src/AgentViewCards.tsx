// What a code channel's line shows of the tabs its agent added: a diff's
// files with their first lines, as the tab has them now, and a page as a card;
// either opens its tab. One since taken away leaves the line's words alone.
import { useEffect, useState } from "react";

import { useAgentViews, viewWords, type AgentView } from "./AgentViews";
import { callMethod } from "./api";
import { diffFiles, type DiffFile } from "./diffFiles";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import type { Words } from "./words";

// The lines of a diff its card shows; the rest are in its tab.
const SHOWN = 12;

/** Opens a tab of the code channel shown. */
export const openAgentView = (channel: string, view: string) => broadcast({ type: "open_agent_view", channel, view });

function Counts({ added, removed }: { added: number; removed: number }) {
  return <span className="m-diff-counts"><span>+{added}</span> <span>-{removed}</span></span>;
}

/** A diff's files, each with its lines — the first of them, in a card. */
function DiffFiles({ files }: { files: DiffFile[] }) {
  let left = SHOWN;
  return files.map((file, at) => {
    const lines = file.lines.slice(0, Math.max(left, 0));
    left -= file.lines.length;
    if (at > 0 && lines.length === 0) return null;
    return (
      <div key={at} className="m-diff-file">
        <div className="m-diff-name">{file.name} <Counts added={file.added} removed={file.removed} /></div>
        {lines.map((line, n) => (
          <div key={n} className="m-diff-line" data-kind={line.kind}>
            <span>{line.before}</span><span>{line.after}</span>
            <code>{line.kind === "add" ? "+ " : line.kind === "del" ? "- " : "  "}{line.text}</code>
          </div>
        ))}
      </div>
    );
  });
}

function AddedDiff({ t, channel, view, onOpen }: { t: Words; channel: string; view: AgentView; onOpen: (view: string) => void }) {
  const [content, setContent] = useState<string>();
  useEffect(() => {
    void callMethod("agents.conversations.getView", { channel_id: channel, view_id: view.view_id }).then((answer) => {
      // quiet: with no card the line still names the tab, which opens it and says why.
      if (answer.ok) setContent(String((answer.view as { content?: string }).content ?? ""));
    });
  }, [channel, view]);
  if (content === undefined) return null;
  const files = diffFiles(content);
  return (
    <div className="m-diff-card">
      <div className="m-diff-card-head">
        <span>{t("diffFilesChanged", { count: files.length })}</span>
        <Counts added={files.reduce((sum, one) => sum + one.added, 0)} removed={files.reduce((sum, one) => sum + one.removed, 0)} />
        <button type="button" className="m-link-button" onClick={() => onOpen(view.view_id)}>{t("diffSeeAll")}</button>
      </div>
      <DiffFiles files={files} />
    </div>
  );
}

function AddedPage({ t, view, onOpen }: { t: Words; view: AgentView; onOpen: (view: string) => void }) {
  const name = viewWords(t, view);
  return (
    <button type="button" className="m-file-card m-file-opens m-added-page" onClick={() => onOpen(view.view_id)}>
      <span className="m-file-mark" data-kind="page"><I.Code size={20} /></span>
      <span className="m-attached-words">
        <strong>{/\.html?$/i.test(name) ? name : `${name}.html`}</strong>
        <small>HTML</small>
      </span>
    </button>
  );
}

/** The cards of a line's tabs, those still there: the diffs, then the pages; the other kinds are named in its words alone. */
export function AddedViews({ t, channel, views, onOpen }: { t: Words; channel: string; views: AgentView[]; onOpen: (view: string) => void }) {
  const now = useAgentViews(channel).filter((one) => views.some((said) => said.view_id === one.view_id));
  return [
    ...now.filter((one) => one.type === "diff").map((one) => <AddedDiff key={one.view_id} t={t} channel={channel} view={one} onOpen={onOpen} />),
    ...now.filter((one) => one.type === "html").map((one) => <AddedPage key={one.view_id} t={t} view={one} onOpen={onOpen} />),
  ];
}
