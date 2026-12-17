// A canvas's comments, as Slack's: at the right end of a block how many it
// has, or — the pointer on it — a button that starts one; and beside the
// canvas the thread opened, or all of them.
import type { Editor } from "@tiptap/core";
import { useEffect, useRef, useState, type RefObject } from "react";

import { TalkView, type Comment, type Talk } from "../Comments";
import * as I from "../icons";
import type { Words } from "../words";
import { saidKey, type Said } from "./talkWords";
import type { Over } from "./useBlockOver";

/** What is open beside the canvas: a thread, a new one at a block, or all. */
export type Talking = { talk: string } | { anchor: string; quote: string } | "all" | null;

export function TalkMarks(props: { t: Words; editor: Editor; box: RefObject<HTMLDivElement | null>; over: Over | null; talks: Talk[]; talking: Talking; onOpen: (talking: Talking) => void }) {
  const { t, editor, box, over } = props;
  const open = props.talks.filter((talk) => !talk.first.resolved && talk.first.anchor);
  const [places, setPlaces] = useState<Record<string, number>>({});
  const anchors = [...new Set(open.map((talk) => talk.first.anchor))].join(",");
  // Where each commented block stands, as the canvas changes under them.
  useEffect(() => {
    const page = box.current;
    if (!page || !anchors) return setPlaces({});
    const look = () => {
      const from = page.getBoundingClientRect().top - page.scrollTop;
      const next: Record<string, number> = {};
      for (const anchor of anchors.split(",")) {
        const block = page.querySelector(`[data-id="${CSS.escape(anchor)}"]`);
        if (block) next[anchor] = block.getBoundingClientRect().top - from;
      }
      setPlaces(next);
    };
    look();
    const sized = new ResizeObserver(look);
    sized.observe(editor.view.dom);
    editor.on("update", look);
    return () => {
      sized.disconnect();
      editor.off("update", look);
    };
  }, [editor, box, anchors]);
  // The words commented on, and those a comment is being written on.
  const { talking } = props;
  const said: Said[] = open.map((talk) => ({ anchor: talk.first.anchor!, quote: talk.first.quote ?? "", talk: talk.first.id }));
  if (talking && typeof talking === "object" && "anchor" in talking) said.push({ anchor: talking.anchor, quote: talking.quote, talk: "" });
  const saying = JSON.stringify(said);
  useEffect(() => {
    if (!editor.isDestroyed) editor.view.dispatch(editor.state.tr.setMeta(saidKey, JSON.parse(saying)).setMeta("addToHistory", false));
  }, [editor, saying]);
  const opening = useRef(props.onOpen);
  opening.current = props.onOpen;
  useEffect(() => {
    const page = box.current;
    const press = (event: MouseEvent) => {
      const talk = (event.target as HTMLElement).closest<HTMLElement>("[data-talk]")?.dataset.talk;
      if (talk && window.getSelection()?.isCollapsed) opening.current({ talk });
    };
    page?.addEventListener("click", press);
    return () => page?.removeEventListener("click", press);
  }, [box]);
  const at = (anchor: string) => open.filter((talk) => talk.first.anchor === anchor);
  return (
    <>
      {Object.entries(places).map(([anchor, top]) => {
        const here = at(anchor);
        const count = here.reduce((sum, talk) => sum + 1 + talk.replies.length, 0);
        return (
          <button key={anchor} type="button" className="m-canvas-talk" style={{ top }} aria-label={t("commentCount", { count })} title={t("commentCount", { count })} onClick={() => props.onOpen(here.length === 1 ? { talk: here[0]!.first.id } : "all")}>
            <I.Thread size={16} /> {count}
          </button>
        );
      })}
      {over?.id && !(over.id in places) && (
        <button type="button" className="m-canvas-talk" style={{ top: over.top }} aria-label={t("addComment")} title={t("addComment")} onClick={() => props.onOpen({ anchor: over.id, quote: over.words })}><I.Thread size={16} /></button>
      )}
    </>
  );
}

export function TalksPane(props: {
  t: Words;
  language: string;
  me: string;
  names: Record<string, string>;
  file: string;
  owner: boolean;
  talking: Exclude<Talking, null>;
  talks: Talk[];
  put: (comment: Comment) => void;
  onOpen: (talking: Talking) => void;
}) {
  const { t, talking, talks } = props;
  const [settled, setSettled] = useState(false);
  const shared = { t, language: props.language, me: props.me, names: props.names, file: props.file, owner: props.owner, put: props.put };
  const one = typeof talking === "object" && "talk" in talking ? talks.find((talk) => talk.first.id === talking.talk) : undefined;
  const all = talks.filter((talk) => Boolean(talk.first.resolved) === settled);
  return (
    <aside className="m-canvas-talks" aria-label={t("commentsWord")}>
      <div className="m-dialog-head">
        <h2>{t(talking === "all" ? "allThreads" : "thread")}</h2>
        {talking === "all" ? (
          <select value={settled ? "settled" : "open"} aria-label={t("filter")} onChange={(event) => setSettled(event.target.value === "settled")}>
            <option value="open">{t("openThreads")}</option>
            <option value="settled">{t("resolvedThreads")}</option>
          </select>
        ) : talks.length > 1 && <button type="button" className="m-marker-link" onClick={() => props.onOpen("all")}>{t("allThreads")}</button>}
        <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => props.onOpen(null)}><I.Close size={18} /></button>
      </div>
      <div className="m-canvas-talks-body">
        {talking === "all" ? (
          all.length === 0 ? <p className="m-empty">{t("noThreads")}</p> : all.map((talk) => (
            <button key={talk.first.id} type="button" className="m-talk-line" onClick={() => props.onOpen({ talk: talk.first.id })}>
              {talk.first.quote && <small>{talk.first.quote}</small>}
              <strong>{props.names[talk.first.user] ?? talk.first.user}</strong>
              <span>{talk.first.text}</span>
              {talk.replies.length > 0 && <em>{talk.replies.length === 1 ? t("oneReply") : t("replies", { count: talk.replies.length })}</em>}
            </button>
          ))
        ) : "anchor" in talking ? (
          <>
            {talking.quote && <blockquote className="m-rt-quote m-talk-quote">{talking.quote}</blockquote>}
            <TalkView key={talking.anchor} {...shared} anchor={talking.anchor} quote={talking.quote} resolves onStarted={(comment) => props.onOpen({ talk: comment.id })} />
          </>
        ) : one ? <TalkView key={one.first.id} {...shared} talk={one} anchor={one.first.anchor} resolves /> : <p className="m-empty">{t("threadGone")}</p>}
      </div>
    </aside>
  );
}
