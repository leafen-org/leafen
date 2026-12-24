// "캔버스 첨부" and "리스트 첨부": the canvases or lists the reader has — all,
// those shared with them, their own; the last opened or changed first — found
// by name, one picked and put in the canvas, or a new one made for it. One the
// canvas's channel can't see yet is asked about once it stands there: shared
// with the channel, to edit or to view, or left as it is.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useState } from "react";

import { AT, ChannelWordsOf } from "../channelMark";
import { act, acted } from "../act";
import { callMethod } from "../api";
import { Over } from "../Confirm";
import { EmojiWords } from "../EmojiFace";
import { seenWords } from "../fileSeen";
import { GivenFace } from "../GivenFace";
import * as I from "../icons";
import { emptyList } from "../list/templates";
import { ReadEnd } from "../ReadEnd";
import { readFiles, useSoon, type Filed } from "../readFiles";
import { ShareWithAsk, type ShareLevel } from "../ShareWithAsk";
import { mayShare } from "../askShare";
import { Under } from "../Under";
import { useRead } from "../useRead";
import type { Word, Words } from "../words";

const PILLS = ["all", "shared", "mine"] as const;
// What each kind's window says.
const SAYS = {
  canvas: { title: "attachCanvas", find: "searchCanvases", all: "allCanvases", none: "noCanvases", failed: "canvasesFailed", untitled: "untitled", make: "newCanvasMake" },
  list: { title: "listAttach", find: "addToListFind", all: "allLists", none: "noLists", failed: "listsFailed", untitled: "untitledList", make: "newListMake" },
} as const satisfies Record<string, Record<string, Word>>;

export function GivenAttach(props: {
  t: Words; kind: "canvas" | "list"; language: string; names: Record<string, string>; me: string;
  // The canvas it is put in, which isn't put in itself.
  except: string; onClose: () => void; onPick: (id: string, made: boolean) => void;
}) {
  const { t, me, kind } = props;
  const says = SAYS[kind];
  const [find, setFind] = useState("");
  const [pill, setPill] = useState<"all" | "shared" | "mine">("all");
  const [order, setOrder] = useState<"viewed" | "updated">("viewed");
  const [ordering, setOrdering] = useState(false);
  const [picked, setPicked] = useState("");
  const [busy, setBusy] = useState(false);
  const args = { types: kind, query: useSoon(find.trim()), sort: order, ...(pill === "mine" ? { user: me } : {}) };
  const read = useRead<Filed>(JSON.stringify(args), (cursor) => readFiles(args, cursor));
  const shown = read.items.filter((one) => one.id !== props.except && !(kind === "list" && one.template) && (pill !== "shared" || one.user !== me));
  const orderWord = (one: typeof order) => t(one === "viewed" ? "orderViewed" : "orderUpdated");
  const put = (id: string, made = false) => (props.onClose(), props.onPick(id, made));
  const make = async () => {
    setBusy(true);
    const id = kind === "canvas"
      ? await acted("canvases.create", {}).then((answer) => (answer.ok ? answer.canvas_id : ""))
      : await acted("slackLists.create", emptyList(t)).then((answer) => (answer.ok ? answer.list_id : ""));
    setBusy(false);
    if (id) put(id, true);
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-canvas-pick m-list-attach" role="dialog" aria-label={t(says.title)} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t(says.title)}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <label className="m-dms-find m-files-find">
          <I.Search size={18} />
          <input autoFocus value={find} aria-label={t(says.find)} placeholder={t(says.find)} onChange={(event) => setFind(event.target.value)} />
        </label>
        <div className="m-list-attach-bar">
          {PILLS.map((one) => <button key={one} type="button" className="m-activity-chip" aria-pressed={pill === one} onClick={() => setPill(one)}>{t(one === "all" ? says.all : one === "shared" ? "sharedWithYou" : "createdByYou")}</button>)}
          <span className="m-menu-holder">
            <button type="button" className="m-activity-chip" aria-expanded={ordering} onClick={() => setOrdering(!ordering)}>{orderWord(order)} <I.Caret size={10} /></button>
            {ordering && (
              <Under label={t("orderBy")} onClose={() => setOrdering(false)}>
                {(["viewed", "updated"] as const).map((one) => (
                  <button key={one} type="button" role="menuitemradio" aria-checked={order === one} onClick={() => (setOrdering(false), setOrder(one))}>
                    <span className="m-menu-check">{order === one && <I.Check size={14} />}</span><span>{orderWord(one)}</span>
                  </button>
                ))}
              </Under>
            )}
          </span>
        </div>
        <div className="m-canvas-pick-list" role="listbox" aria-label={t(says.title)}>
          {shown.map((one) => (
            <button key={one.id} type="button" role="option" aria-selected={picked === one.id} className="m-files-line" onClick={() => setPicked(one.id)} onDoubleClick={() => put(one.id)}>
              <GivenFace kind={kind} />
              <span className="m-attached-words">
                <strong><EmojiWords text={one.title || t(says.untitled)} />{one.template && <span className="m-template-badge">{t("templateBadge")}</span>}</strong>
                <small>{[props.names[one.user] ?? "", seenWords(t, props.language, one)].filter(Boolean).join(" · ")}</small>
              </span>
            </button>
          ))}
          <ReadEnd t={t} read={read} words={t(says.failed)} />
          {read.known && !read.left && !read.why && shown.length === 0 && <p className="m-empty">{t(says.none)}</p>}
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" disabled={busy} onClick={() => void make()}>{t(says.make)}</button>
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={busy || !picked} onClick={() => put(picked)}>{t("insertWord")}</button>
        </div>
      </div>
    </Over>
  );
}

/** A canvas or a list put in a canvas. */
export type Put = { kind: "canvas" | "list"; id: string };

/** Whether one put in a channel's canvas, or at a conversation's top, is one its people can't see and the reader may share.
 * me: the reader, of a direct message, whose people are given it by name. */
export async function unseenIn({ kind, id }: Put, conversation: string, me = ""): Promise<boolean> {
  // quiet: an ask it can do without.
  const answer = kind === "canvas" ? await callMethod("canvases.info", { canvas_id: id }) : await callMethod("slackLists.info", { list_id: id });
  if (!answer.ok) return false;
  const given = "canvas" in answer
    ? { ...answer.canvas, may: answer.canvas.can_share }
    : { users: answer.users, channels: answer.channels, everyone: answer.everyone, channel_canvas_of: undefined, may: answer.list.access === "owner" };
  if (!given.may || given.everyone || given.channel_canvas_of === conversation || given.channels.some((one) => one.id === conversation)) return false;
  if (!me) return true;
  // quiet: as above.
  const inside = await callMethod("conversations.members", { channel: conversation, limit: "100" });
  return inside.ok && inside.members.some((one) => one !== me && !given.users.some((user) => user.id === one));
}

// What its ask says of each kind.
const ASKS = {
  canvas: { ask: "canvasShareAsk", about: "canvasShareAbout" },
  list: { ask: "listShareAsk", about: "listShareAbout" },
} as const satisfies Record<string, Record<string, Word>>;

/** Whether to share one just put in a channel's canvas with the channel. */
export function GivenShareAsk({ t, put, channel, name, onClose }: { t: Words; put: Put; channel: string; name: string; onClose: () => void }) {
  const { ask, about } = ASKS[put.kind];
  const share = async (level: ShareLevel) => {
    if (!(await mayShare("canvas", { channels: [channel] }))) return;
    if (put.kind === "canvas") void act("canvases.access.set", { canvas_id: put.id, access_level: level, channel_ids: channel });
    else void act("slackLists.access.set", { list_id: put.id, access_level: level, channel_ids: channel });
  };
  return (
    <ShareWithAsk t={t} label={t(ask, { channel: `#${name}` })} title={<ChannelWordsOf id={channel} said={t(ask, { channel: `#${AT}` })} name={name} size={18} />} no="listShareNot"
      onClose={onClose} onShare={(level) => void share(level)}>
      {/* The channel's name stands out where the words name it. */}
      {sentencePlaces({ channel: <strong><ChannelWordsOf id={channel} said={`#${AT}`} name={name} /></strong> }, (at) => t(about, at))}
    </ShareWithAsk>
  );
}
