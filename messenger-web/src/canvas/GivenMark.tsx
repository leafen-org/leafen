// A canvas, a list or a file named in a canvas's line: a chip of its mark and
// its name, which opens it; the pointer on it, a card of how it begins, whose
// it is and who last edited it.
import { NodeViewWrapper, type NodeViewProps } from "@tiptap/react";
import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

import { callMethod } from "../api";
import { titleHere, useCardFile, type CardFile } from "../cardFile";
import { editedBy } from "../editedBy";
import { EmojiWords } from "../EmojiFace";
import { openFile } from "../fileOpening";
import { GivenBegins } from "../GivenCards";
import { useGivenCard } from "../givenLinks";
import { GivenFace } from "../GivenFace";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { Avatar } from "../ui";
import { useNames } from "./canvasNames";
import "./givenMark.css";

/** Its name as plain text says it: as last read here, "" for one never shown. */
export const nameOf = (id: string) => titleHere(id);

export function GivenMark({ node }: NodeViewProps) {
  const { t, id: holder, names, openCanvas } = useNames();
  const id = String(node.attrs.file ?? "");
  const file = useCardFile(id, holder);
  const chip = useRef<HTMLButtonElement>(null);
  const [card, setCard] = useState<DOMRect | null>(null);
  // The card comes a moment after the pointer does, and stays while it is on either.
  const timer = useRef(0);
  const soon = (then: () => void, wait: number) => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(then, wait);
  };
  useEffect(() => () => window.clearTimeout(timer.current), []);
  const over = () => soon(() => chip.current && setCard(chip.current.getBoundingClientRect()), card ? 0 : 300);
  const away = () => soon(() => setCard(null), 250);
  if (!file) {
    // One the reader can't open says only that: neither its name nor whether it is still there.
    const says = file === null ? <><I.Lock size={14} />{t("fileShut")}</> : "…";
    return <NodeViewWrapper as="span" className="m-canvas-given"><span className="m-canvas-given-shut">{says}</span></NodeViewWrapper>;
  }
  const Mark = file.canvas ? I.Canvas : file.list ? I.ListTable : I.Files;
  const given = file.canvas || file.list;
  const open = () => {
    window.clearTimeout(timer.current);
    setCard(null);
    if (file.canvas) openCanvas(id);
    else if (file.list) broadcast({ type: "open_list", file: id });
    else openFile(file, names[file.user] ?? "");
  };
  return (
    <NodeViewWrapper as="span" className="m-canvas-given">
      <button ref={chip} type="button" className="m-mention" onClick={open} onMouseEnter={given ? over : undefined} onMouseLeave={given ? away : undefined}>
        <Mark size={16} /><EmojiWords text={file.title || t(file.list ? "untitledList" : "untitled")} />
      </button>
      {card && createPortal(<GivenPeek file={file} at={card} onOver={over} onAway={away} onOpen={open} />, document.body)}
    </NodeViewWrapper>
  );
}

function GivenPeek({ file, at, onOver, onAway, onOpen }: { file: CardFile; at: DOMRect; onOver: () => void; onAway: () => void; onOpen: () => void }) {
  const { t, language, names, channelName } = useNames();
  const card = useGivenCard({ kind: file.list ? "list" : "canvas", id: file.id });
  const [edit, setEdit] = useState<{ by: string; at: number } | null>(null);
  useEffect(() => {
    let alive = true;
    const read = file.list
      // quiet: unread, the card only leaves out the line of who edited it.
      ? callMethod("slackLists.info", { list_id: file.id }).then((answer) => (answer.ok ? { by: answer.list.last_editor || file.user, at: answer.list.updated } : null))
      // quiet: the same.
      : callMethod("canvases.info", { canvas_id: file.id }).then((answer) => (answer.ok ? { by: answer.canvas.updated_by || file.user, at: answer.canvas.updated } : null));
    void read.then((found) => alive && setEdit(found));
    return () => {
      alive = false;
    };
  }, [file.id]);
  // Under the chip, or over it where there is no room.
  const place = at.bottom + 310 > window.innerHeight && at.top > 310 ? { bottom: window.innerHeight - at.top + 8 } : { top: at.bottom + 8 };
  const who = edit ? (names[edit.by] ?? edit.by) : "";
  return (
    <div className="m-given-peek" role="dialog" aria-label={file.title || t("untitled")} onMouseEnter={onOver} onMouseLeave={onAway}
      style={{ left: Math.max(8, Math.min(at.left, window.innerWidth - 332)), ...place }}>
      <button type="button" className="m-given-peek-head" onClick={onOpen}>
        <GivenFace kind={file.list ? "list" : "canvas"} size={20} />
        <span><strong>{file.title || t(file.list ? "untitledList" : "untitled")}</strong><small>{names[file.user] ?? t(file.list ? "listWord" : "canvas")}</small></span>
      </button>
      {card && <div className="m-given-peek-begins"><GivenBegins t={t} language={language} names={names} me="" card={card} channelName={channelName} /></div>}
      {edit && edit.at > 0 && <p><Avatar name={who} size={20} id={edit.by} />{editedBy(t, who, edit.at)}</p>}
    </div>
  );
}
