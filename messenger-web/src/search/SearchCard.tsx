// A found message, as Slack's card: its sender, where it is and when, its
// words drawn as in the conversation with the searched ones lit, the files
// and reactions on it and how many answered it. Pressing it opens it beside
// the results — its thread, for one answered or a reply —; with the pointer
// on it, forwarding it and opening it at home. A link in it goes where it
// leads.
import { useEffect, useRef, useState, type ReactNode } from "react";

import { startOfDay } from "../Calendar";
import { EmojiFace } from "../EmojiFace";
import { openFile } from "../fileOpening";
import * as I from "../icons";
import { MrkdwnText, RichBlocks } from "../MessageText";
import { clockShape } from "../myPrefs";
import { shownOf, type RawMessage } from "../raw";
import type { RichBlock } from "../richtext";
import { Avatar } from "../ui";
import { useCovered } from "../hidePeople";
import type { Words } from "../words";

export type Match = RawMessage & { channel: { id: string; name: string; is_im?: boolean; is_mpim?: boolean; is_private?: boolean } };
export type Shown = {
  t: Words;
  language: string;
  names: Record<string, string>;
  placeName: (channel: string) => string;
  goTo: (channel: string, ts: string, thread?: string) => void;
};

/** Text with the searched words lit, as Slack's results. */
export function lit(text: string, words: string[]): ReactNode {
  if (words.length === 0) return text;
  return text.split(anyOf(words)).map((part, i) => (i % 2 === 1 ? <mark key={i} className="m-search-lit">{part}</mark> : part));
}

const anyOf = (words: string[]) => new RegExp(`(${words.map((word) => word.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|")})`, "gi");

// The words found in what is drawn already — bold, in a link, in a name —
// lit without changing it, where the browser can (the CSS highlight of this
// name, search.css).
const FOUND = "m-found";
function useLit(words: string[]) {
  const own = useRef<HTMLSpanElement>(null);
  const key = words.join("\n");
  useEffect(() => {
    if (!own.current || words.length === 0 || typeof Highlight === "undefined" || !("highlights" in CSS)) return;
    const all = CSS.highlights.get(FOUND) ?? new Highlight();
    CSS.highlights.set(FOUND, all);
    const ranges: Range[] = [];
    const walk = document.createTreeWalker(own.current, NodeFilter.SHOW_TEXT);
    for (let node = walk.nextNode(); node; node = walk.nextNode()) {
      for (const match of (node.nodeValue ?? "").matchAll(anyOf(words))) {
        const range = new Range();
        range.setStart(node, match.index);
        range.setEnd(node, match.index + match[0].length);
        all.add(range);
        ranges.push(range);
      }
    }
    return () => ranges.forEach((range) => all.delete(range));
  }, [key]);
  return own;
}

type CardProps = Shown & {
  match: Match;
  words: string[];
  me: string;
  // Open beside the results now.
  open: boolean;
  onOpen: (match: Match, home: boolean) => void;
  onForward?: (match: Match) => void;
};

/** One found; a hidden person's covered until asked for, as their message is. */
export function SearchCard(props: CardProps) {
  const { t, match, names } = props;
  const covered = useCovered(props.me);
  const [seen, setSeen] = useState(false);
  if (!match.user || !covered(match.user)) return <WholeCard {...props} />;
  if (seen) return <WholeCard {...props} unnamed match={{ ...match, username: t("hiddenPerson") }} names={{ ...names, [match.user]: t("hiddenPerson") }} />;
  return (
    <div className="m-search-card m-covered">
      <span className="m-dim">{t("hiddenPersonMessage")}</span>{" "}
      <button type="button" className="m-link-button" onClick={() => setSeen(true)}>{t("showAnyway")}</button>
    </div>
  );
}

function WholeCard({ t, language, names, placeName, match, words, me, unnamed, open: here, onOpen, onForward }: CardProps & { unnamed?: boolean }) {
  const shown = shownOf(match, names);
  const text = useLit(words);
  const talk = match.channel.is_im || match.channel.is_mpim;
  // Said to the reader — or by them to themselves — in a direct message of two.
  const own = placeName(match.channel.id);
  const where = match.channel.is_im && (match.user !== me || own === names[me]) ? t("dmWithMe") : talk ? own : match.channel.name;
  const at = new Date(Number(match.ts) * 1000);
  const days = Math.round((startOfDay(new Date()).getTime() - startOfDay(at).getTime()) / 86_400_000);
  const day = days === 0 ? t("today") : days === 1 ? t("yesterday") : new Intl.DateTimeFormat(language, { ...(at.getFullYear() === new Date().getFullYear() ? {} : { year: "numeric" }), month: "long", day: "numeric" }).format(at);
  const when = `${day}, ${new Intl.DateTimeFormat(language, clockShape()).format(at)}`;
  const reply = Boolean(match.thread_ts && match.thread_ts !== match.ts);
  const open = () => onOpen(match, false);
  const files = shown.files ?? [];
  const rich = Array.isArray(shown.blocks) && shown.blocks.length > 0 && shown.blocks.every((one: { type?: string }) => one.type === "rich_text");
  return (
    <div
      className="m-search-card"
      aria-current={here || undefined}
      onClick={(event) => {
        if ((event.target as HTMLElement).closest("a, button") || String(window.getSelection() ?? "")) return;
        open();
      }}
    >
      <Avatar name={shown.name || "?"} size={36} id={unnamed ? undefined : match.user} />
      <span className="m-search-words">
        <span className="m-search-top">
          <strong>{shown.name}</strong>
          <span className="m-search-place">{reply ? t("threadIn", { place: talk ? where : `# ${where}` }) : <>{!talk && (match.channel.is_private ? <I.Lock size={12} /> : <I.Hash size={12} />)} {where}</>}</span>
          <span className="m-viewer-gap" />
          <button type="button" className="m-search-when" onClick={open}>{when}</button>
        </span>
        <span ref={text} className="m-search-text">
          {rich ? <RichBlocks blocks={shown.blocks as RichBlock[]} names={names} me={me} /> : <MrkdwnText text={shown.text} names={names} me={me} />}
          {shown.edited && <span className="m-edited"> {t("edited")}</span>}
        </span>
        {files.slice(0, 3).map((file) => (
          <a key={file.id} className="m-search-file" href={file.download || file.url} download={file.away ? undefined : file.name} target={file.away ? "_blank" : undefined} rel="noreferrer"
            onClick={(event) => {
              // Opened as its kind opens (fileOpening.ts); one kept elsewhere goes there.
              if (file.away) return;
              event.preventDefault();
              openFile(file, names[file.user] ?? "", at);
            }}>
            {file.mimetype.startsWith("image/") && file.url ? <img src={file.url} alt="" loading="lazy" /> : <span className="m-file-mark">{(file.name.split(".").pop() ?? "F").slice(0, 1).toUpperCase()}</span>}
            <span className="m-attached-words">
              <strong>{lit(file.title || file.name, words)}</strong>
              <small>{t("searchSharedBy", { name: names[file.user] ?? "", day: new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(at) })}</small>
            </span>
          </a>
        ))}
        {((match.reply_count ?? 0) > 0 || (shown.reactions ?? []).length > 0 || files.length > 0) && (
          <span className="m-search-marks">
            {(match.reply_count ?? 0) > 0 && <span className="m-search-mark" title={t("thread")}><I.Thread size={13} /> {match.reply_count}</span>}
            {files.length > 0 && <span className="m-search-mark" title={t("searchHasFile")}><I.Files size={13} /> {files.length}</span>}
            {(shown.reactions ?? []).map((one) => <span key={one.name} className="m-search-mark"><EmojiFace name={one.name} />{one.count > 1 && ` ${one.count}`}</span>)}
          </span>
        )}
      </span>
      <span className="m-search-tools">
        {onForward && <button type="button" className="m-icon-button" aria-label={t("forwardMessage")} title={t("forwardMessage")} onClick={() => onForward(match)}><I.Forward size={16} /></button>}
        <button type="button" className="m-icon-button" aria-label={t("openInHome")} title={t("openInHome")} onClick={() => onOpen(match, true)}><I.Home size={16} /></button>
      </span>
    </div>
  );
}
