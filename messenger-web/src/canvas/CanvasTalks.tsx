// A canvas's comments beside it, as Slack's: the thread opened, a new one at
// the words chosen, or all of them. Where they stand on the page is
// CanvasMargin's.
import { useState } from "react";

import { TalkView, type Comment, type Talk } from "../Comments";
import * as I from "../icons";
import type { Words } from "../words";

/** What is open beside the canvas: a thread, a new one at a block, or all. */
export type Talking = { talk: string } | { anchor: string; quote: string } | "all" | null;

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
