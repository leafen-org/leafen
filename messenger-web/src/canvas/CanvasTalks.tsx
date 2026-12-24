// A canvas's comments beside it: the thread opened, a new one at the words
// chosen, or all of them. A thread's head has a ✓ (settled), ⋮ (the canvas in
// the split view) and ✕; under the words it is about, how many comments it has.
// Where they stand on the page is CanvasMargin's.
import { useState } from "react";

import { act } from "../act";
import { Quoted, TalkView, type Comment, type Talk } from "../Comments";
import { commentWords } from "../commentWords";
import * as I from "../icons";
import { openInSplit, useSplitOffered } from "../splitView";
import { Under } from "../Under";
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
  // Under a pane opened from it: kept, with what is being written.
  hidden?: boolean;
}) {
  const { t, talking, talks } = props;
  const [settled, setSettled] = useState(false);
  const [menu, setMenu] = useState(false);
  const offered = useSplitOffered();
  const shared = { t, language: props.language, me: props.me, names: props.names, file: props.file, owner: props.owner, put: props.put, placeholder: t("commentPlaceholder"), face: 36 };
  const one = typeof talking === "object" && "talk" in talking ? talks.find((talk) => talk.first.id === talking.talk) : undefined;
  const all = talks.filter((talk) => Boolean(talk.first.resolved) === settled);
  const settle = one && (() => void act("files.comments.resolve", { file: props.file, id: one.first.id, resolved: String(!one.first.resolved) }));
  const count = one ? 1 + one.replies.length : 0;
  return (
    <aside
      className="m-canvas-talks"
      hidden={props.hidden}
      aria-label={t("commentsWord")}
      // Esc closes it, but where words are being written or a menu is open, which it closes.
      onKeyDown={(event) => {
        if (event.key !== "Escape" || document.querySelector(".m-menu-catch")) return;
        if (event.defaultPrevented || event.nativeEvent.isComposing || (event.target instanceof HTMLElement && event.target.isContentEditable && event.target.innerText.trim())) return;
        event.preventDefault();
        event.stopPropagation();
        props.onOpen(null);
      }}
    >
      <div className="m-dialog-head">
        <h2>{t(talking === "all" ? "allThreads" : "thread")}</h2>
        {talking === "all" ? (
          <select value={settled ? "settled" : "open"} aria-label={t("filter")} onChange={(event) => setSettled(event.target.value === "settled")}>
            <option value="open">{t("openThreads")}</option>
            <option value="settled">{t("resolvedThreads")}</option>
          </select>
        ) : talks.length > 1 && <button type="button" className="m-marker-link" onClick={() => props.onOpen("all")}>{t("allThreads")}</button>}
        {one && settle && (
          <button type="button" className="m-icon-button" aria-pressed={Boolean(one.first.resolved)} aria-label={t(one.first.resolved ? "reopenThread" : "resolveTalk")}
            title={t(one.first.resolved ? "reopenThread" : "resolveTalk")} onClick={settle}><I.Check size={18} /></button>
        )}
        {talking !== "all" && offered && (
          <span className="m-menu-holder">
            <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-haspopup="menu" aria-expanded={menu} onClick={() => setMenu(!menu)}>
              <I.Kebab size={18} />
            </button>
            {menu && (
              <Under label={t("moreActions")} onClose={() => setMenu(false)}>
                <button type="button" role="menuitem" onClick={() => (setMenu(false), openInSplit({ kind: "given", view: `canvas:${props.file}` }))}>
                  <I.SidePane size={18} />
                  <span>{t("openInSplit")}</span>
                </button>
              </Under>
            )}
          </span>
        )}
        <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => props.onOpen(null)}><I.Close size={18} /></button>
      </div>
      <div className="m-canvas-talks-body">
        {talking === "all" ? (
          all.length === 0 ? <p className="m-empty">{t("noThreads")}</p> : all.map((talk) => (
            <button key={talk.first.id} type="button" className="m-talk-line" onClick={() => props.onOpen({ talk: talk.first.id })}>
              {talk.first.quote && <small>{talk.first.quote}</small>}
              <strong>{props.names[talk.first.user] ?? talk.first.user}</strong>
              <span>{commentWords(talk.first)}</span>
              {talk.replies.length > 0 && <em>{t("replies", { count: talk.replies.length })}</em>}
            </button>
          ))
        ) : "anchor" in talking ? (
          <>
            {talking.quote && <Quoted names={props.names} user={props.me} words={talking.quote} />}
            <TalkView key={talking.anchor} {...shared} anchor={talking.anchor} quote={talking.quote} onStarted={(comment) => props.onOpen({ talk: comment.id })} />
          </>
        ) : one ? (
          <TalkView key={one.first.id} {...shared} talk={one} anchor={one.first.anchor}
            counted={<div className="m-talk-count" role="separator">{t("commentsCount", { count })}</div>} />
        ) : <p className="m-empty">{t("threadGone")}</p>}
      </div>
    </aside>
  );
}
