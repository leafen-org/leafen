// An app's blocks drawn, the same in a message, a window and an app's home:
// sections with their fields and what stands beside them, headings,
// dividers, pictures, small lines, rows of buttons and menus, inputs, tables
// and videos, beside the messenger's own rich text.
import { useEffect, useState } from "react";

import { acted } from "../act";
import { callMethod } from "../api";
import { useCardFile } from "../cardFile";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { MrkdwnText, RichBlocks } from "../MessageText";
import { Picture as AnyPicture } from "../OutsidePicture";
import { linkTarget } from "../mrkdwn";
import { richBlocks, type RichBlock } from "../richtext";
import { linkTyped } from "../typedLinks";
import { useKit } from "./context";
import { OneElement } from "./Elements";
import { blocksOf, type Block, type Cell, type Element } from "./model";
import { fromMarkdown, plain, Said } from "./Words";
import { listed } from "../namesSaid";

export function Blocks({ blocks, words = true }: { blocks: unknown; words?: boolean }) {
  return (
    <div className="m-kit">
      {blocksOf(blocks).map((block, at) => (words || block.type !== "rich_text" ? <One key={block.block_id ?? at} block={block} /> : null))}
    </div>
  );
}

function One({ block }: { block: Block }) {
  const kit = useKit();
  const id = block.block_id ?? "";
  switch (block.type) {
    case "rich_text":
      return <RichBlocks blocks={richBlocks([block]) as RichBlock[]} names={kit.names} me={kit.me} />;
    case "header":
      return <h3 className="m-kit-header">{plain(block.text)}</h3>;
    case "divider":
      return <hr className="m-kit-divider" />;
    case "markdown":
      return <div className="m-kit-words"><MrkdwnText text={linkTyped(fromMarkdown(plain(block.text), true))} names={kit.names} me={kit.me} /></div>;
    case "section":
      return (
        <div className="m-kit-section">
          <div className="m-kit-words">
            {block.text && <div><Said text={block.text} /></div>}
            {block.fields && <div className="m-kit-fields">{block.fields.map((field, at) => <div key={at}><Said text={field} /></div>)}</div>}
          </div>
          {block.accessory && (block.accessory.type === "image" ? <Drawn className="m-kit-thumb" one={block.accessory} /> : <OneElement block={id} element={block.accessory} />)}
        </div>
      );
    case "context":
      return (
        <div className="m-block-context">
          {(block.elements ?? []).map((element, at) => (element.type === "image" ? <Drawn key={at} className="m-kit-tiny" one={element} /> : <span key={at}><Said text={element as never} /></span>))}
        </div>
      );
    case "actions":
    case "context_actions":
      return <div className={block.type === "actions" ? "m-block-actions" : "m-block-actions m-kit-quiet"}>{(block.elements ?? []).map((element, at) => <OneElement key={element.action_id ?? at} block={id} element={element} />)}</div>;
    case "image":
      return <Picture block={block} />;
    case "video":
      return <Video block={block} />;
    case "table":
      return <Table block={block} />;
    case "input":
      return <Input block={block} />;
    case "call":
      return <Meeting id={block.call_id ?? ""} />;
    case "task_card":
      return <Task block={block} />;
    case "plan":
      return (
        <div className="m-kit-plan">
          <strong>{plain(block.title)}</strong>
          {(block.tasks ?? []).map((task, at) => <Task key={task.task_id ?? at} block={task} />)}
        </div>
      );
  }
  return null;
}

type MeetingInfo = { title: string; join_url: string; date_start: number; date_end?: number; created_by?: string; users: { slack_id?: string; display_name?: string }[] };

/** A meeting an app holds elsewhere: what it is, who is in it, and the way
 * in while it goes on. */
function Meeting({ id }: { id: string }) {
  const { t, names, me, channel = "" } = useKit();
  const [call, setCall] = useState<MeetingInfo | null>(null);
  const [declined, setDeclined] = useState(false);
  useEffect(() => {
    let alive = true;
    void callMethod("calls.info", { id }).then((answer) => alive && answer.ok && setCall(answer.call as MeetingInfo));
    return () => {
      alive = false;
    };
  }, [id]);
  useLive((event) => {
    if (event.type === "call_changed" && (event.call as { id?: string }).id === id) setCall(event.call as MeetingInfo);
  });
  if (!call) return null;
  const who = call.users.map((one) => (one.slack_id ? names[one.slack_id] : one.display_name)).filter(Boolean);
  const join = linkTarget(call.join_url);
  return (
    <div className="m-kit-meeting">
      <I.Video size={20} />
      <span>
        <strong>{call.title || t("meeting")}</strong>
        <small className="m-dim">{call.date_end ? t("meetingOver") : who.length > 0 ? listed(who) : t("meetingOn")}</small>
      </span>
      {!call.date_end && join && !declined && <a className="m-green" href={join} target="_blank" rel="noreferrer noopener">{t("huddleJoin")}</a>}
      {/* Shared with one in a direct message, it may be declined (its app hears call_rejected). */}
      {!call.date_end && channel.startsWith("D") && call.created_by !== me && (declined ? <small className="m-dim">{t("meetingDeclined")}</small> : (
        <button type="button" className="m-block-button" onClick={() => void acted("calls.reject", { id, channel }).then((answer) => answer.ok && setDeclined(true))}>{t("meetingDecline")}</button>
      ))}
    </div>
  );
}

/** Something an app is doing or did: how far it has come, and, opened, what
 * it did and what came of it. */
function Task({ block }: { block: Block }) {
  const kit = useKit();
  const more = [block.details, block.output].filter(Boolean);
  const sources = (block.sources ?? []).filter((one) => linkTarget(one.url ?? ""));
  const mark = block.status === "complete" ? <I.CheckCircle size={16} /> : block.status === "error" ? <I.Close size={16} /> : <i className={block.status === "in_progress" ? "m-kit-turning" : "m-kit-waiting"} />;
  const name = <span>{plain(block.title)}</span>;
  const state = kit.t(block.status === "complete" ? "taskDone" : block.status === "error" ? "taskFailed" : block.status === "in_progress" ? "taskGoing" : "taskWaits");
  return (
    <div className={`m-kit-task m-kit-task-${block.status}`}>
      <span role="img" aria-label={state} title={state}>{mark}</span>
      {more.length > 0 || sources.length > 0 ? (
        <details>
          <summary>{name}</summary>
          {more.map((one, at) => <RichBlocks key={at} blocks={richBlocks([one]) as RichBlock[]} names={kit.names} me={kit.me} />)}
          {sources.map((one, at) => <a key={at} href={linkTarget(one.url ?? "") ?? undefined} target="_blank" rel="noreferrer noopener">{one.text || one.url}</a>)}
        </details>
      ) : name}
    </div>
  );
}

/** An app's picture: at its address, or a file of the messenger's, whose
 * address is asked for. */
function Drawn({ one, className, roomy }: { one: Pick<Element, "image_url" | "slack_file" | "alt_text">; className?: string; roomy?: boolean }) {
  const file = one.image_url ? undefined : one.slack_file?.id;
  const [address, setAddress] = useState(one.image_url ?? one.slack_file?.url ?? "");
  // Read the one way a file's address is (cardFile.ts): anew before it ends.
  const read = useCardFile(file ?? null);
  useEffect(() => {
    if (read?.url) setAddress(read.url);
  }, [read]);
  return <AnyPicture className={className} address={address} alt={one.alt_text ?? ""} loading="lazy" roomy={roomy} />;
}

function Picture({ block }: { block: Block }) {
  const { t } = useKit();
  const [shut, setShut] = useState(false);
  return (
    <figure className="m-kit-picture">
      <figcaption>
        {plain(block.title) || block.alt_text}
        <button type="button" className="m-icon-button" aria-expanded={!shut} aria-label={t(shut ? "kitShowPicture" : "kitHidePicture")} onClick={() => setShut(!shut)}><I.Caret size={12} /></button>
      </figcaption>
      {!shut && <Drawn one={block} roomy />}
    </figure>
  );
}

/** A video is its picture and its words; pressed, it opens where it is. */
function Video({ block }: { block: Block }) {
  const target = linkTarget(block.title_url ?? block.video_url ?? "") ?? undefined;
  return (
    <div className="m-kit-video">
      {(block.provider_name || block.author_name) && <small className="m-dim">{[block.provider_name, block.author_name].filter(Boolean).join(" · ")}</small>}
      <a href={target} target="_blank" rel="noreferrer noopener"><strong>{plain(block.title)}</strong></a>
      {block.description && <p>{plain(block.description)}</p>}
      {block.thumbnail_url && (
        <a href={target} target="_blank" rel="noreferrer noopener" className="m-kit-video-picture"><AnyPicture address={block.thumbnail_url} alt={block.alt_text ?? ""} loading="lazy" /><I.Play size={32} /></a>
      )}
    </div>
  );
}

function Table({ block }: { block: Block }) {
  const kit = useKit();
  const cell = (one: Cell) => (one?.type === "rich_text" ? <RichBlocks blocks={richBlocks([one]) as RichBlock[]} names={kit.names} me={kit.me} /> : (one?.text ?? ""));
  const [head, ...rows] = block.rows ?? [];
  // An app says left and right for a screen read from the left: a column's start and end.
  const look = (at: number) => ({ textAlign: ({ center: "center", right: "end" } as const)[block.column_settings?.[at]?.align as "center"] ?? ("start" as const) });
  return (
    <div className="m-kit-table">
      <table>
        <thead><tr>{(head ?? []).map((one, at) => <th key={at} style={look(at)}>{cell(one)}</th>)}</tr></thead>
        <tbody>{rows.map((row, index) => <tr key={index}>{row.map((one, at) => <td key={at} style={look(at)}>{cell(one)}</td>)}</tr>)}</tbody>
      </table>
    </div>
  );
}

function Input({ block }: { block: Block }) {
  const kit = useKit();
  const { t } = kit;
  const wrong = block.block_id ? kit.errors?.[block.block_id] : undefined;
  return (
    <div className="m-kit-input" role="group" aria-label={plain(block.label)} aria-invalid={wrong ? true : undefined}>
      <span className="m-kit-label">{plain(block.label)}{block.optional && <small> {t("optionalWord")}</small>}</span>
      {block.element && <OneElement block={block.block_id ?? ""} element={block.element} />}
      {wrong && <small className="m-kit-wrong m-kit-wrong-here" role="alert"><I.Warning size={14} /> {wrong}</small>}
      {block.hint && <small className="m-dim">{plain(block.hint)}</small>}
    </div>
  );
}
