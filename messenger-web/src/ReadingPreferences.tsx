// 환경설정 › 접근성 › 스크린 리더 › "메시지 세부 정보 표시", as Slack's: the
// parts a screen reader says of a message, ticked or not, each moved by its
// grip, by the arrows that come over it, or by those keys; the sender and the
// words always said. "미리보기 재생" says an example as it would be read, by
// the browser's own voice, and "기본값으로 재설정" puts all as it comes.
import { useEffect, useRef, useState, type KeyboardEvent } from "react";

import * as I from "./icons";
import type { ShownMessage } from "./Message";
import { FIXED_PARTS, keptParts, partsOf, sayMessage, type ReadPart } from "./messageReading";
import { setMyPref, useMyPref } from "./myPrefs";
import type { Word, Words } from "./words";

const WORDS: Record<ReadPart, [Word, Word?]> = {
  sender: ["partSender", "partFixed"],
  text: ["partText", "partFixed"],
  alt: ["partAlt"],
  time: ["partTime"],
  reactions: ["partReactions"],
  replies: ["partReplies", "partRepliesAbout"],
  links: ["partLinks"],
  files: ["partFiles", "partFilesAbout"],
  draft: ["readDraft"],
  pinned: ["partPinned"],
  edited: ["partEdited"],
  saved: ["partSaved", "partSavedAbout"],
  also: ["partAlso", "partAlsoAbout"],
  root: ["partRoot", "partRootAbout"],
  agent: ["readAgent"],
};

/** An example with something of every part. */
function example(t: Words): ShownMessage {
  return {
    ts: String(Date.now() / 1000), user: "", name: "Meg", text: `${t("readExample")} <https://example.com>`, edited: true, saved: true, pinnedBy: "Meg", replyCount: 3,
    reactions: [{ name: "tada", users: [], count: 2 }],
    files: [{ id: "", name: "", title: "", mimetype: "image/png", alt: t("readExampleAlt") }] as unknown as ShownMessage["files"],
  };
}

export function ReadingPreferences({ t, language }: { t: Words; language: string }) {
  const kept = useMyPref("message_reading");
  const parts = partsOf(kept);
  const [dragging, setDragging] = useState<ReadPart | null>(null);
  // The row the keys are on.
  const [at, setAt] = useState<ReadPart>("sender");
  const list = useRef<HTMLDivElement>(null);
  const keep = (next: typeof parts) => void setMyPref("message_reading", keptParts(next));
  const toggle = (part: ReadPart) => !FIXED_PARTS.includes(part) && keep(parts.map((one) => (one.part === part ? { ...one, said: !one.said } : one)));
  const place = (part: ReadPart, to: number) => {
    const from = parts.findIndex((one) => one.part === part);
    if (to < 0 || to >= parts.length || to === from) return;
    const next = [...parts];
    next.splice(to, 0, ...next.splice(from, 1));
    keep(next);
  };
  const keys = (event: KeyboardEvent) => {
    if (event.target !== event.currentTarget) return;
    const here = parts.findIndex((one) => one.part === at);
    const by = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
    if (by) setAt(parts[Math.max(0, Math.min(parts.length - 1, here + by))]!.part);
    else if (event.key === " " || event.key === "Enter") toggle(at);
    else return;
    event.preventDefault();
  };
  useEffect(() => {
    if (document.activeElement === list.current) document.getElementById(`reading-${at}`)?.scrollIntoView({ block: "nearest" });
  }, [at, kept]);
  useEffect(() => () => window.speechSynthesis?.cancel(), []);
  const play = () => {
    const said = new SpeechSynthesisUtterance(sayMessage(example(t), { t, language, names: {}, who: "Meg", me: "Meg", draft: true, agent: false }, kept));
    said.lang = language;
    window.speechSynthesis.cancel();
    window.speechSynthesis.speak(said);
  };
  return (
    <>
      <h4>{t("readDetails")}</h4>
      <p className="m-pref-about">{t("readDetailsAbout")}</p>
      <div ref={list} className="m-reading" role="listbox" tabIndex={0} aria-label={t("readParts")} aria-multiselectable="true" aria-activedescendant={`reading-${at}`} onKeyDown={keys}>
        {parts.map(({ part, said }, index) => {
          const [word, about] = WORDS[part], fixed = FIXED_PARTS.includes(part);
          return (
            <div key={part} id={`reading-${part}`} role="option" aria-selected={said} aria-disabled={fixed || undefined} aria-label={t(word)}
              className={`m-reading-row${dragging === part ? " m-nav-dragging" : ""}${at === part ? " m-reading-at" : ""}`} draggable
              onDragStart={(event) => (event.dataTransfer.setData("text/plain", part), setDragging(part))} onDragEnd={() => setDragging(null)} onDragOver={(event) => event.preventDefault()}
              onDrop={() => (dragging && place(dragging, index), setDragging(null))}
              onClick={() => (setAt(part), toggle(part))}>
              <span className="m-reading-grip" aria-hidden="true">⠿</span>
              <input type="checkbox" tabIndex={-1} aria-hidden="true" checked={said} disabled={fixed} readOnly />
              <span className={fixed ? "m-dim" : undefined}>{t(word)}{about && <small className="m-dim">{t(about)}</small>}</span>
              <span className="m-reading-moves" onClick={(event) => event.stopPropagation()}>
                <button type="button" className="m-icon-button" aria-label={t("partUp")} title={t("partUp")} disabled={index === 0} onClick={() => (setAt(part), place(part, index - 1))}><I.ArrowUp size={14} /></button>
                <button type="button" className="m-icon-button" aria-label={t("partDown")} title={t("partDown")} disabled={index === parts.length - 1} onClick={() => (setAt(part), place(part, index + 1))}><I.ArrowDown size={14} /></button>
              </span>
            </div>
          );
        })}
      </div>
      <div className="m-reading-foot">
        {"speechSynthesis" in window && <button type="button" className="m-outline" onClick={play}><I.Play size={14} /> {t("readPlay")}</button>}
        <button type="button" className="m-outline" onClick={() => void setMyPref("message_reading", "")}>{t("readReset")}</button>
      </div>
    </>
  );
}
