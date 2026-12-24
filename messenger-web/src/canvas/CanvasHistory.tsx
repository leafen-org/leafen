// A canvas's versions, "버전 내역 보기": the canvas as it stood at the one
// chosen, in its own place and drawn by its own parts; beside it each day's
// edits and comments, with who made them and when; and under it whose version
// is shown, with putting it back.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { EditorContent, useEditor, type JSONContent } from "@tiptap/react";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { act } from "../act";
import { callMethod, cursorOf } from "../api";
import type { Talk } from "../Comments";
import { clearOfCard } from "../earlyCard";
import { ReadFailed } from "../FailedLine";
import type { FileVersion } from "../listsWire.generated";
import * as I from "../icons";
import { dayLabel } from "../Message";
import { clockShape } from "../myPrefs";
import { ReadEnd } from "../ReadEnd";
import { Avatar } from "../ui";
import { useRead } from "../useRead";
import type { Words } from "../words";
import { canvasExtensions } from "./schema";
import { noted } from "../namesSaid";

type Version = FileVersion;
/** A line of the history: an edit — how the canvas stood at the end of a
 * while in which it was edited —, or a comment, over how it stood then. */
type Entry = { key: string; version: number; user: string; at: Date; said: boolean };

// Edits and comments this close together stand under one time.
const SITTING = 10 * 60 * 1000;

/** The history's lines, the newest first: whole says the oldest version is
 * among those read, so an older comment has no line for want of one. */
function entriesOf(versions: Version[], talks: Talk[], whole: boolean): Entry[] {
  const oldest = versions[versions.length - 1];
  if (!oldest) return [];
  const entries = versions.map((one): Entry => ({ key: `v${one.version}`, version: one.version, user: one.user ?? "", at: new Date(one.edited * 1000), said: false }));
  const told = new Set<string>();
  for (const talk of talks)
    for (const comment of [talk.first, ...talk.replies]) {
      const stood = versions.find((one) => one.edited * 1000 <= comment.created) ?? (whole ? oldest : null);
      // Several by one person in a minute are one line.
      const key = `c${comment.user}${Math.floor(comment.created / 60_000)}`;
      if (!stood || told.has(key)) continue;
      told.add(key);
      entries.push({ key, version: stood.version, user: comment.user, at: new Date(comment.created), said: true });
    }
  return entries.sort((a, b) => b.at.getTime() - a.at.getTime());
}

/** The lines by day, and in a day by sitting. */
function daysOf(entries: Entry[]): Entry[][][] {
  const days: Entry[][][] = [];
  let last: Entry | null = null;
  for (const entry of entries) {
    if (last?.at.toDateString() !== entry.at.toDateString()) days.push([[entry]]);
    else if (last.at.getTime() - entry.at.getTime() > SITTING) days[days.length - 1]!.push([entry]);
    else days[days.length - 1]!.at(-1)!.push(entry);
    last = entry;
  }
  return days;
}

/** A canvas as it stood, to read: its own parts, nothing to write in. */
function Past({ t, doc }: { t: Words; doc: JSONContent }) {
  const extensions = useMemo(() => canvasExtensions(false), []);
  const editor = useEditor({ extensions, content: doc, editable: false, immediatelyRender: true, editorProps: { attributes: { class: "m-canvas-words", "aria-label": t("canvas") } } });
  return <EditorContent editor={editor} />;
}

export function CanvasHistory(props: {
  t: Words;
  language: string;
  names: Record<string, string>;
  id: string;
  writes: boolean;
  talks: Talk[];
  // What stands over the canvas, given whose version is shown.
  head?: (shown: string) => ReactNode;
  // The reader puts a version back: what comes of it is their own edit.
  onRestoring: () => void;
  onClose: () => void;
}) {
  const { t, language, names } = props;
  const read = useRead<Version>(props.id, async (cursor) => {
    const answer = await callMethod("canvases.versions.list", { canvas_id: props.id, ...(cursor ? { cursor } : {}) });
    return answer.ok ? { items: (answer.versions as Version[]) ?? [], next: cursorOf(answer) } : { why: answer.error };
  });
  const entries = useMemo(() => entriesOf(read.items, props.talks, read.known && !read.left), [read.items, props.talks, read.known, read.left]);
  const [chosen, setChosen] = useState("");
  const entry = entries.find((one) => one.key === chosen) ?? entries[0];
  const at = entry?.version;
  const [shown, setShown] = useState<{ version: number; doc: JSONContent } | null>(null);
  const [why, setWhy] = useState("");
  const [turn, setTurn] = useState(0);
  // Esc closes it — before the screen's own Esc (the conversation read), and
  // after whatever menu or window stands over it.
  const close = useRef(props.onClose);
  close.current = props.onClose;
  useEffect(() => {
    const keys = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.isComposing || event.defaultPrevented || event.shiftKey || event.metaKey || event.ctrlKey || event.altKey) return;
      if (document.querySelector(".m-menu-catch, .m-modal-back")) return;
      event.preventDefault();
      close.current();
    };
    window.addEventListener("keydown", keys, true);
    return () => window.removeEventListener("keydown", keys, true);
  }, []);
  useEffect(() => {
    if (at === undefined) return;
    let alive = true;
    setWhy("");
    void callMethod("canvases.versions.get", { canvas_id: props.id, version: String(at) }).then((answer) => {
      if (!alive) return;
      if (!answer.ok) return setWhy(answer.error);
      setShown({ version: at, doc: { type: "doc", content: [{ type: "title", content: answer.title_blocks as JSONContent[] }, ...(answer.blocks as JSONContent[])] } });
    });
    return () => {
      alive = false;
    };
  }, [at, props.id, turn]);
  const clock = (when: Date) => new Intl.DateTimeFormat(language, clockShape()).format(when);
  const whose = entry && { name: names[entry.user] ?? "", when: `${dayLabel(t, language, entry.at)} ${clock(entry.at)}` };
  // The newest is how it stands now: nothing to put back.
  const past = at !== undefined && at !== read.items[0]?.version;
  return (
    <div className="m-canvas-whole">
      {props.head?.(whose ? `${whose.name}, ${whose.when}` : "")}
      <div className="m-canvas-with">
        <div className="m-canvas m-canvas-past">
          <div className="m-canvas-page" aria-busy={!why && at !== undefined && shown?.version !== at}>
            {why ? <ReadFailed t={t} why={why} words={t("canvasFailed")} onRetry={() => setTurn((n) => n + 1)} /> : shown && <Past key={shown.version} t={t} doc={shown.doc} />}
          </div>
          {whose && (
            <div className="m-canvas-whose" ref={clearOfCard}>
              <p>{sentencePlaces({ version: <strong>{noted(whose.name, whose.when)}</strong> }, (at) => t("versionShown", at))}</p>
              {past && props.writes && (
                <button type="button" className="m-green" onClick={() => (props.onRestoring(), void act("canvases.versions.restore", { canvas_id: props.id, version: String(at) }).then((went) => went && props.onClose()))}>{t("restoreVersion")}</button>
              )}
            </div>
          )}
        </div>
        <aside className="m-canvas-side" aria-label={t("versionHistory")}>
          <div className="m-canvas-side-head">
            <h2>{t("versionHistory")}</h2>
            <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
          </div>
          <div className="m-canvas-side-body">
            {daysOf(entries).map((sittings) => (
              <section key={sittings[0]![0]!.key} className="m-history-day">
                <h3>{dayLabel(t, language, sittings[0]![0]!.at)}</h3>
                <div>
                  {sittings.map((lines) => (
                    <div key={lines[0]!.key} className="m-history-sitting">
                      <p>{clock(lines[0]!.at)}</p>
                      {lines.map((one) => (
                        <button key={one.key} type="button" aria-current={one === entry} onClick={() => setChosen(one.key)}>
                          <Avatar name={names[one.user] ?? ""} size={24} id={one.user || undefined} />
                          <strong>{names[one.user] ?? ""}</strong>
                          {one.said && <em>{t("commentAdded")}</em>}
                          <span>{clock(one.at)}</span>
                        </button>
                      ))}
                    </div>
                  ))}
                </div>
              </section>
            ))}
            <ReadEnd t={t} read={read} words={t("versionsFailed")} />
            {read.known && read.items.length === 0 && <p className="m-empty">{t("noVersions")}</p>}
          </div>
        </aside>
      </div>
    </div>
  );
}
