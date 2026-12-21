// The parts of a canvas drawn by a component: cards of files, people,
// messages and pages, pictures, and what stands in a line — a person, a
// channel, an emoji, a day. Who and what they name is read through
// CanvasContext, so a name changed shows at once.
import { NodeViewWrapper, type NodeViewProps } from "@tiptap/react";
import { createContext, useContext, useEffect, useState } from "react";

import { callMethod } from "../api";
import { EmojiFace, EmojiWords } from "../EmojiFace";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { useCardFile } from "../cardFile";
import { Picture } from "../OutsidePicture";
import { kindOf, kindWords, markOf } from "../fileKinds";
import { Avatar } from "../ui";
import { unseenName, useUnseen } from "../UserMention";
import type { Words } from "../words";

export type CanvasNames = {
  t: Words;
  language: string;
  names: Record<string, string>;
  channelName: (id: string) => string | undefined;
  openPerson: (id: string) => void;
  openChannel: (id: string, ts?: string) => void;
  openCanvas: (id: string) => void;
};
export const CanvasContext = createContext<CanvasNames | null>(null);
const useNames = () => useContext(CanvasContext)!;

export function ImageBlock({ node, selected }: NodeViewProps) {
  const { t } = useNames();
  const file = useCardFile(node.attrs.file as string | null);
  const address = (node.attrs.src as string | null) ?? file?.url;
  return (
    <NodeViewWrapper className={`m-canvas-image${selected ? " m-chosen" : ""}`} data-drag-handle="">
      {address ? (
        <Picture address={address} alt={(node.attrs.alt as string | null) ?? file?.title ?? ""} style={node.attrs.width ? { width: Number(node.attrs.width) } : undefined} draggable={false} roomy />
      ) : (
        <span className="m-canvas-missing">{file === null ? t("fileGone") : "…"}</span>
      )}
    </NodeViewWrapper>
  );
}

export function FileCard({ node, selected }: NodeViewProps) {
  const { t, names, openCanvas } = useNames();
  const file = useCardFile(node.attrs.file as string | null);
  const who = file ? (names[file.user] ?? "") : "";
  return (
    <NodeViewWrapper className={`m-canvas-card${selected ? " m-chosen" : ""}`} data-drag-handle="">
      <span className="m-file-mark" data-kind={file && !file.canvas ? kindOf(file) : undefined}>{file?.canvas ? <I.Canvas size={18} /> : markOf(file?.name ?? "")}</span>
      <span className="m-attached-words">
        <strong>{file ? <EmojiWords text={file.title || t("untitled")} /> : file === null ? t("fileGone") : "…"}</strong>
        {file && <small>{[file.canvas ? t("canvas") : kindWords(t, file.name, file.mimetype), who].filter(Boolean).join(" · ")}</small>}
      </span>
      {file?.canvas ? (
        <button type="button" className="m-outline m-small" onClick={() => openCanvas(file.id)}>{t("openWord")}</button>
      ) : (
        file && <a className="m-icon-button" href={file.download} download={file.name} aria-label={t("download")} title={t("download")}><I.Download size={16} /></a>
      )}
    </NodeViewWrapper>
  );
}

export function UserCard({ node, selected }: NodeViewProps) {
  const { t, names, openPerson } = useNames();
  const id = String(node.attrs.user ?? "");
  // One the reader doesn't see is named as Slack's private user (UserMention).
  const unseen = useUnseen(id, names[id] ?? id);
  const name = unseen ? unseenName() : (names[id] ?? id);
  return (
    <NodeViewWrapper className={`m-canvas-card${selected ? " m-chosen" : ""}`} data-drag-handle="">
      <Avatar name={name} size={36} id={unseen ? undefined : id} />
      <span className="m-attached-words"><strong>{name}</strong></span>
      {!unseen && <button type="button" className="m-outline m-small" onClick={() => openPerson(id)}>{t("viewProfile")}</button>}
    </NodeViewWrapper>
  );
}

export function MessageCard({ node, selected }: NodeViewProps) {
  const { t, names, channelName, openChannel } = useNames();
  const channel = String(node.attrs.channel ?? "");
  const ts = String(node.attrs.ts ?? "");
  const [message, setMessage] = useState<{ user: string; text: string } | null | undefined>(undefined);
  // Why it couldn't be read ("" for read): never as if it were gone.
  const [why, setWhy] = useState("");
  const [again, setAgain] = useState(0);
  useEffect(() => {
    let alive = true;
    void callMethod("conversations.history", { channel, latest: ts, inclusive: "true", limit: "1" }).then((answer) => {
      if (!alive) return;
      // A conversation the reader can't see is no message of theirs to see.
      if (!answer.ok && answer.error !== "channel_not_found" && answer.error !== "not_in_channel") return setWhy(answer.error);
      setWhy("");
      const found = answer.ok ? (answer.messages as { ts?: string; user?: string; text?: string }[])[0] : undefined;
      setMessage(found?.ts === ts ? { user: found.user ?? "", text: found.text ?? "" } : null);
    });
    return () => {
      alive = false;
    };
  }, [channel, ts, again]);
  return (
    <NodeViewWrapper className={`m-canvas-card${selected ? " m-chosen" : ""}`} data-drag-handle="">
      <span className="m-file-mark"><I.Thread size={18} /></span>
      <span className="m-attached-words">
        <strong>{why ? t("readFailed") : message ? (names[message.user] ?? message.user) : message === null ? t("messageNotShown") : "…"}</strong>
        {why ? <small>{whyWords(t, why)}</small> : message && <small>{message.text.slice(0, 200)}</small>}
      </span>
      {why && <button type="button" className="m-outline m-small" onClick={() => setAgain((now) => now + 1)}>{t("tryAgain")}</button>}
      {!why && message && <button type="button" className="m-outline m-small" onClick={() => openChannel(channel, ts)}>{`# ${channelName(channel) ?? ""}`}</button>}
    </NodeViewWrapper>
  );
}

export function BookmarkCard({ node, selected }: NodeViewProps) {
  const url = String(node.attrs.url ?? "");
  const safe = /^https?:\/\//i.test(url);
  return (
    <NodeViewWrapper className={`m-canvas-card${selected ? " m-chosen" : ""}`} data-drag-handle="">
      <span className="m-file-mark m-link-mark"><I.LinkIcon size={18} /></span>
      <span className="m-attached-words">{safe ? <a href={url} target="_blank" rel="noreferrer noopener">{url}</a> : <strong>{url}</strong>}</span>
    </NodeViewWrapper>
  );
}

export function Mention({ node }: NodeViewProps) {
  const { names } = useNames();
  const id = String(node.attrs.user ?? "");
  // Pressed, the person's card at it, as a message's mention opens it; one
  // the reader doesn't see is named as Slack's private user (UserMention).
  if (useUnseen(id, names[id] ?? id)) return <NodeViewWrapper as="span"><span className="m-mention">@{unseenName()}</span></NodeViewWrapper>;
  return (
    <NodeViewWrapper as="span">
      <button type="button" className="m-mention" onClick={(event) => broadcast({ type: "open_card", user: id, anchor: event.currentTarget.getBoundingClientRect() })}>@{names[id] ?? id}</button>
    </NodeViewWrapper>
  );
}

export function ChannelMark({ node }: NodeViewProps) {
  const { t, channelName, openChannel } = useNames();
  const id = String(node.attrs.channel ?? "");
  const name = channelName(id);
  // One the reader can't see is only said to be private, as Slack's.
  return (
    <NodeViewWrapper as="span">
      {name ? <button type="button" className="m-mention" onClick={() => openChannel(id)}>#{name}</button> : <span className="m-mention m-mention-off">{t("privateChannelMark")}</span>}
    </NodeViewWrapper>
  );
}

export function EmojiMark({ node }: NodeViewProps) {
  const name = String(node.attrs.name ?? "");
  return <NodeViewWrapper as="span" className="m-canvas-emoji" title={`:${name}:`}><EmojiFace name={name} /></NodeViewWrapper>;
}

export function DateMark({ node, updateAttributes, editor }: NodeViewProps) {
  const { language } = useNames();
  const day = String(node.attrs.date ?? "");
  const at = new Date(`${day}T00:00`);
  return (
    <NodeViewWrapper as="span" className="m-canvas-date">
      <label>
        {Number.isNaN(at.getTime()) ? day : new Intl.DateTimeFormat(language, { year: "numeric", month: "long", day: "numeric" }).format(at)}
        {editor.isEditable && <input type="date" value={day} onChange={(event) => event.target.value && updateAttributes({ date: event.target.value })} />}
      </label>
    </NodeViewWrapper>
  );
}
