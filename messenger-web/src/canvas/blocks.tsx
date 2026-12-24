// The parts of a canvas drawn by a component: cards of files, people,
// messages and pages, pictures, and what stands in a line — a person, a
// channel, an emoji (a day is dates.tsx's). Who and what they name is read
// through CanvasContext, so a name changed shows at once.
import { NodeViewWrapper, type NodeViewProps } from "@tiptap/react";
import { useContext, useEffect, useState } from "react";

import { AT, ChannelWordsOf } from "../channelMark";
import { callMethod } from "../api";
import { EmojiFace, EmojiWords } from "../EmojiFace";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { useCardFile } from "../cardFile";
import { Picture } from "../OutsidePicture";
import { kindOf, kindWords, markOf } from "../fileKinds";
import { isSound, isVideo } from "../fileOpening";
import { givenIn } from "../givenLinks";
import { PresenceMark } from "../Presence";
import { localTime } from "../ProfilePane";
import { useMinute } from "../threadTime";
import { Avatar } from "../ui";
import { PeopleContext } from "../usePeople";
import { unseenName, useUnseen } from "../UserMention";
import { askCanvas } from "./blockAsks";
import { useNames } from "./canvasNames";
import { CanvasBlock } from "./CanvasBlock";
import { asChip, asUrl, boxCard } from "./insert";
import { GoneCard } from "./GoneCard";
import { ClipBlock, ListBlock, WorkflowBlock, type CardActs } from "./things";

export function ImageBlock({ node, selected }: NodeViewProps) {
  const { t, id } = useNames();
  const file = useCardFile(node.attrs.file as string | null, id);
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

export function FileCard({ node, selected, editor, getPos, deleteNode }: NodeViewProps) {
  const { t, id, names, says, link = "" } = useNames();
  const file = useCardFile(node.attrs.file as string | null, id);
  const who = file ? (names[file.user] ?? "") : "";
  const chosen = selected ? " m-chosen" : "";
  if (file === null && node.attrs.file)
    return (
      <NodeViewWrapper className={`m-canvas-gone${chosen}`} data-drag-handle="">
        <GoneCard file={String(node.attrs.file)}><div className="m-canvas-card"><span className="m-file-mark">{markOf("")}</span><span className="m-attached-words"><strong>{t("fileGone")}</strong></span></div></GoneCard>
      </NodeViewWrapper>
    );
  if (file?.list) return <NodeViewWrapper className={`m-canvas-list m-canvas-live${chosen}`}><ListBlock file={file} /></NodeViewWrapper>;
  if (file && file.url && (isVideo(file) || isSound(file))) return <NodeViewWrapper className={`m-canvas-clip${chosen}`} data-drag-handle=""><ClipBlock file={file} /></NodeViewWrapper>;
  if (file?.canvas) {
    const place = getPos(), acts = actsOf(editor, place, node, Boolean(says), link.replace(/[^/]+$/, file.id), deleteNode);
    return (
      <NodeViewWrapper className={`m-canvas-thing${chosen}`} data-drag-handle="">
        <CanvasBlock file={file} acts={{ ...acts, ...(acts.asUrl && place !== undefined && { asTitle: () => asChip(editor, place, file.id) }) }} />
      </NodeViewWrapper>
    );
  }
  return (
    <NodeViewWrapper className={`m-canvas-card${selected ? " m-chosen" : ""}`} data-drag-handle="">
      <span className="m-file-mark" data-kind={file ? kindOf(file) : undefined}>{markOf(file?.name ?? "")}</span>
      <span className="m-attached-words">
        <strong>{file ? <EmojiWords text={file.title || t("untitled")} /> : file === null ? t("fileGone") : "…"}</strong>
        {file && <small>{[kindWords(t, file.name, file.mimetype), who].filter(Boolean).join(" · ")}</small>}
      </span>
      {file && <a className="m-icon-button" href={file.download} download={file.name} aria-label={t("download")} title={t("download")}><I.Download size={16} /></a>}
    </NodeViewWrapper>
  );
}

/** A person's profile standing in a canvas, a card of it: their photo, name and whether they are active, and their local time. */
export function UserCard({ node, selected }: NodeViewProps) {
  const { t, language, names, openPerson } = useNames();
  const { users } = useContext(PeopleContext);
  const id = String(node.attrs.user ?? "");
  useMinute();
  // One the reader doesn't see is named as a private user (UserMention).
  const unseen = useUnseen(id, names[id] ?? id);
  const name = unseen ? unseenName() : (names[id] ?? id);
  const user = unseen ? undefined : users[id];
  return (
    <NodeViewWrapper className={`m-canvas-person${selected ? " m-chosen" : ""}`} data-drag-handle="">
      <div>
        <Avatar name={name} size={72} id={unseen ? undefined : id} />
        {unseen ? <strong>{name}</strong> : <button type="button" onClick={() => openPerson(id)}>{name}</button>}
        {user && <PresenceMark t={t} id={id} />}
      </div>
      {user && <p><I.Clock size={20} />{t("localTime", { time: localTime({ language }, user) })}</p>}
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
      {!why && message && <button type="button" className="m-outline m-small" onClick={() => openChannel(channel, ts)}><ChannelWordsOf id={channel} said={`# ${AT}`} name={channelName(channel) ?? ""} /></button>}
    </NodeViewWrapper>
  );
}

/** What a card's ⋮ does with it, for whoever may comment (says) or write there. */
function actsOf(editor: NodeViewProps["editor"], place: number | undefined, node: NodeViewProps["node"], says: boolean, url: string, remove: () => void): CardActs {
  const anchor = String(node.attrs.id ?? "");
  return {
    ...(says && anchor && {
      comment: (quote) => askCanvas(editor, { ask: "comment", anchor, quote }),
      react: (quote, at) => askCanvas(editor, { ask: "react", anchor, quote, at }),
    }),
    ...(editor.isEditable && typeof place === "number" && {
      boxed: editor.state.doc.resolve(place).parent.type.name === "callout",
      asUrl: () => asUrl(editor, place, url),
      callout: () => boxCard(editor, place),
      remove,
    }),
  };
}

export function BookmarkCard({ node, selected, editor, getPos, deleteNode }: NodeViewProps) {
  const { says } = useNames();
  const url = String(node.attrs.url ?? "");
  // A workflow's own link is the workflow, to start from here.
  const workflow = givenIn([url]).find((one) => one.kind === "workflow");
  if (workflow) {
    const acts = actsOf(editor, getPos(), node, Boolean(says), url, deleteNode);
    return (
      <NodeViewWrapper className={`m-canvas-thing${selected ? " m-chosen" : ""}`} data-drag-handle="">
        <WorkflowBlock one={workflow} url={url} acts={acts} />
      </NodeViewWrapper>
    );
  }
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
  // the reader doesn't see is named as a private user (UserMention).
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
  // One the reader can't see is only said to be private.
  return (
    <NodeViewWrapper as="span">
      {name ? <button type="button" className="m-mention" onClick={() => openChannel(id)}><ChannelWordsOf id={id} said={`#${AT}`} name={name} /></button> : <span className="m-mention m-mention-off"><I.Lock size={13} />{t("privateChannelMark")}</span>}
    </NodeViewWrapper>
  );
}

export function EmojiMark({ node }: NodeViewProps) {
  const name = String(node.attrs.name ?? "");
  // In code it is its name, and an emoji again out of it (canvas.css).
  return (
    <NodeViewWrapper as="span" className="m-canvas-emoji" title={`:${name}:`}>
      <span className="m-canvas-emoji-name">{`:${name}:`}</span>
      <span className="m-canvas-emoji-face"><EmojiFace name={name} /></span>
    </NodeViewWrapper>
  );
}
