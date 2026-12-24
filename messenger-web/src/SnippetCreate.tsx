// A snippet made from the box, "코드조각 생성" (⇧⌘Enter, or the box's + ›
// 텍스트 코드조각): the box's words moved into it, its title (optional), its
// kind, its words in a fixed face with each line numbered, whether long lines
// wrap, a message to go with it, and where it is shared — where the box writes
// (in a thread, that thread, said with who else is in it), another
// conversation, or not shared at all. Esc in its words stops editing them and
// Enter takes it up again; Esc there does nothing more, the window staying.
// Create makes it a file of words and shares it. Closed without it, the words
// go back in the box.
import { useEffect, useRef, useState } from "react";

import { MarkOf } from "./channelMark";
import { sayWhy } from "./act";
import { callMethod, list } from "./api";
import { KEPT, mayShare, reachOf } from "./askShare";
import { Over } from "./Confirm";
import { Composer, type Taken } from "./Composer";
import { whyWords } from "./FailedLine";
import { useNamed } from "./hidePeople";
import { conversationName } from "./Frame";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { SelectField } from "./SelectField";
import { sendFiles } from "./sendFiles";
import type { SnippetAsk } from "./snippetKeys";
import { SNIPPET_TYPES, snippetName } from "./snippetTypes";
import { upload } from "./useAttachments";
import type { Words } from "./words";
import { listed } from "./namesSaid";

/** The window, as a box or its menu asks for it, with the box's words. */
export function SnippetWindows(props: { t: Words; language: string; me: string; channels: { id: string; name: string }[]; names: Record<string, string> }) {
  const [asked, setAsked] = useState<SnippetAsk | null>(null);
  const shown = useRef<SnippetAsk | null>(null);
  useLive((event) => {
    if (event.type !== "open_snippet") return;
    shown.current?.back();
    shown.current = event.asked as SnippetAsk;
    setAsked(shown.current);
  });
  if (!asked) return null;
  const end = (made: boolean) => {
    if (!made) asked.back();
    shown.current = null;
    setAsked(null);
  };
  return <SnippetCreate {...props} asked={asked} onClose={() => end(false)} onMade={() => end(true)} />;
}

type Place = { id: string; name: string };

function SnippetCreate(props: {
  t: Words;
  language: string;
  me: string;
  asked: SnippetAsk;
  channels: Place[];
  names: Record<string, string>;
  onClose: () => void;
  onMade: () => void;
}) {
  const { t, asked } = props;
  const [title, setTitle] = useState("");
  const [kind, setKind] = useState("auto");
  const [words, setWords] = useState(asked.text);
  const [wrap, setWrap] = useState(false);
  const [share, setShare] = useState(true);
  // Where the box writes: "" for its own place, whatever conversation it is.
  const [to, setTo] = useState("");
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  const field = useRef<HTMLTextAreaElement>(null);
  const frame = useRef<HTMLDivElement>(null);
  // The words being written, or stopped (Esc) with the frame in hand, or neither.
  const [hand, setHand] = useState<"writing" | "stopped" | "">("writing");
  // One the reader hid is "name hidden" there too, as everywhere names are listed (hidePeople.tsx).
  const others = useThreadOthers(asked, props.me, useNamed(t, props.language, props.me).names(props.names));
  const take = useRef<(() => Taken) | null>(null);
  const people = Object.entries(props.names).map(([id, name]) => ({ id, name }));
  // The caret at the words' end, as the box's words come in.
  useEffect(() => {
    const at = field.current;
    if (at) (at.focus(), at.setSelectionRange(at.value.length, at.value.length));
  }, []);
  const kinds = [{ value: "auto", label: t("snippetAuto") }, { value: "txt", label: t("snippetPlain") }, ...SNIPPET_TYPES.map(([label, ending]) => ({ value: ending, label }))];
  const here = asked.current, hereName = here ? conversationName(here) : "";
  const places = [
    { value: "", label: hereName || t("newMessage"), ...(here?.kind === "channel" && { icon: <MarkOf id={here.id} size={14} /> }) },
    ...props.channels.filter((one) => one.id !== here?.id).map((one) => ({ value: one.id, label: one.name, icon: <MarkOf id={one.id} size={14} /> })),
  ];
  // The message goes as the box gives it: taken by Create, or already by Enter in the box.
  const create = async (given?: { text: string; blocks?: string }): Promise<string | null> => {
    if (!words || going) return null;
    // Asked first where another organization's people are, the words kept here when not.
    if (share && !(await mayShare("file", to === "" ? (here ? reachOf(here) : {}) : { channels: [to] }))) return KEPT;
    const note: Taken = given ? { ...given, blocks: given.blocks ?? "", restore: () => undefined } : (take.current?.() ?? "empty");
    if (note === "refused") return null;
    setGoing(true);
    const ending = kind === "auto" ? "txt" : kind;
    const name = snippetName(title, ending);
    const file = new Blob([words], { type: "text/plain" });
    const up = await upload(file, name);
    if (!("id" in up)) {
      setGoing(false);
      setWhy(up.why);
      if (note !== "empty") note.restore(up.why);
      return null;
    }
    const sent = { id: up.id, name, size: file.size, title: title.trim() || name };
    props.onMade();
    const text = note === "empty" ? "" : note.text, blocks = note === "empty" ? undefined : note.blocks;
    // Not shared, it is the reader's file alone.
    const failed = !share ? await completeAlone(sent) : to === "" ? await asked.send(text, blocks, [sent], []) : await sendFiles(to, undefined, text, blocks, [sent]);
    // Not shared, its words are back in the box as well.
    if (failed) (asked.back(), sayWhy(failed));
    return null;
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-snippet-new" role="dialog" aria-label={t("snippetMake")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("snippetMake")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-snippet-top">
          <label className="m-snippet-title">
            <span>{t("wordsTitle")}</span>
            <input value={title} maxLength={255} placeholder="snippet.txt" onChange={(event) => setTitle(event.target.value)} />
          </label>
          <div className="m-snippet-kind">
            <span>{t("snippetKind")}</span>
            <SelectField label={t("snippetKind")} value={kind} search options={kinds} onChange={setKind} />
          </div>
        </div>
        <span className="m-words-edit-label">{t("wordsContent")}</span>
        <div ref={frame} className="m-words-edit-field" data-wraps={wrap || undefined} tabIndex={-1}
          onFocus={(event) => setHand((event.target as Element) === field.current ? "writing" : "stopped")}
          onBlur={(event) => !event.currentTarget.contains(event.relatedTarget as Node | null) && setHand("")}
          onKeyDown={(event) => {
            if (event.target !== event.currentTarget) return;
            if (event.key === "Escape") (event.preventDefault(), event.stopPropagation());
            else if (event.key === "Enter") (event.preventDefault(), field.current?.focus());
          }}>
          <ol aria-hidden="true">{Array.from({ length: words.split("\n").length }, (_, line) => <li key={line}>{line + 1}</li>)}</ol>
          <textarea ref={field} value={words} rows={8} aria-label={t("wordsContent")} spellCheck={false} wrap={wrap ? "soft" : "off"}
            onChange={(event) => setWords(event.target.value)}
            onKeyDown={(event) => event.key === "Escape" && !event.nativeEvent.isComposing && (event.preventDefault(), event.stopPropagation(), frame.current?.focus())} />
        </div>
        <div className="m-snippet-under">
          <label className="m-words-edit-wrap"><input type="checkbox" checked={wrap} onChange={() => setWrap(!wrap)} /> {t("wordsWrap")}</label>
          {hand && <span>{t(hand === "writing" ? "snippetEscHint" : "snippetEnterHint")}</span>}
        </div>
        <Composer t={t} language={props.language} people={people} names={props.names} placeholder={t("forwardNote")} takeRef={take}
          onSend={(text, _also, blocks) => create({ text, blocks })} />
        {!asked.thread && <label className="m-snippet-share"><input type="checkbox" checked={share} onChange={() => setShare(!share)} /> {t("snippetShare")}</label>}
        {why && <p className="m-field-error" role="alert">{whyWords(t, why)}</p>}
        <div className="m-snippet-foot">
          {asked.thread ? (
            <span className="m-snippet-thread">
              <strong>{t("snippetShareThread")}</strong>
              {others.length > 0 && <small>{t("snippetThreadWith", { names: listed(others) })}</small>}
            </span>
          )
            : <SelectField label={t("snippetShareTo")} value={to} search disabled={!share} options={places} onChange={setTo} />}
          <button type="button" className="m-green" disabled={!words || going} onClick={() => void create()}>{t("snippetMake")}</button>
        </div>
      </div>
    </Over>
  );
}

/** Who else is in the thread a snippet is shared in, by name, as its window
 * says them: the thread's first writer and those who answered, but the reader. */
function useThreadOthers(asked: SnippetAsk, me: string, names: Record<string, string>): string[] {
  const [others, setOthers] = useState<string[]>([]);
  const channel = asked.current?.id, ts = asked.threadTs;
  useEffect(() => {
    if (!channel || !ts) return;
    let alive = true;
    // quiet: unread, the window only leaves out the line of who else is in the thread.
    void callMethod("conversations.replies", { channel, ts, limit: "1" }).then((answer) => {
      const root = answer.ok ? list<{ user?: string; reply_users?: string[] }>(answer, "messages")?.[0] : undefined;
      if (!alive || !root) return;
      const ids = [...new Set([root.user ?? "", ...(root.reply_users ?? [])])].filter((id) => id && id !== me);
      setOthers(ids.map((id) => names[id] ?? id));
    });
    return () => {
      alive = false;
    };
  }, [channel, ts, me]);
  return others;
}

/** A file kept, shared nowhere (Slack's files.completeUploadExternal without a channel). */
async function completeAlone(file: { id: string; title: string }): Promise<string | null> {
  const answer = await callMethod("files.completeUploadExternal", { files: JSON.stringify([file]) });
  return answer.ok ? null : answer.error;
}
