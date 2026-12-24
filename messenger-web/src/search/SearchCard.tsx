// A found message, a card: its sender, where it is and when, its words drawn as
// in the conversation with the searched ones lit, the files and reactions on it
// and how many answered it. Pressing it opens it beside the results — its
// thread, for one answered or a reply —; with the pointer on it, forwarding it
// and opening it at home. A link in it goes where it leads.
import { useEffect, useRef, useState, type ReactNode } from "react";

import { startOfDay } from "../Calendar";
import { AT, ChannelWords } from "../channelMark";
import { conversationLine } from "../conversationLine";
import { EmojiFace } from "../EmojiFace";
import { openFile } from "../fileOpening";
import * as I from "../icons";
import { MrkdwnText, RichBlocks } from "../MessageText";
import { clockShape } from "../myPrefs";
import { shownOf, type RawMessage } from "../raw";
import type { RichBlock } from "../richtext";
import type { SearchMessageMatch } from "../searchWire.generated";
import { Avatar } from "../ui";
import { CoveredWords, mentionsMe, useCovered } from "../hidePeople";
import { namesTogether } from "../namesSaid";
import type { Words } from "../words";

/** A message found, as search.messages answers it: the message, the conversation it is in, and what a match carries. */
export type Match = Omit<RawMessage, "channel"> & SearchMessageMatch;
export type Shown = {
  t: Words;
  language: string;
  names: Record<string, string>;
  placeName: (channel: string) => string;
  // A group direct message's name its people gave it and their names, when the reader has it.
  groupOf?: (channel: string) => { name?: string; people: string[] } | undefined;
  goTo: (channel: string, ts: string, thread?: string) => void;
};

/** Text with the searched words lit. */
export function lit(text: string, words: string[]): ReactNode {
  if (words.length === 0) return text;
  return text.split(anyOf(words)).map((part, i) => (i % 2 === 1 ? <mark key={i} className="m-search-lit">{part}</mark> : part));
}

// A searched word where search finds it, lit: a word of Latin letters or digits
// whole — not inside a longer one ("s290" is lit in "s290" and "a-s290", not in
// "zebras290") —, with the ending its English forms take ("check" in "checks");
// one with a "*" by its start; a word of another script wherever it stands in a
// word ("정원" in "해바라기정원에서").
const LATIN = /^[\p{Script=Latin}\p{N}]+$/u;
const escaped = (word: string) => word.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
function wordAt(word: string): string {
  const started = word.endsWith("*") && word.length > 1;
  const bare = started ? word.slice(0, -1) : word;
  if (!LATIN.test(bare)) return escaped(bare);
  return `(?<![\\p{L}\\p{N}])${escaped(bare)}${started ? "[\\p{L}\\p{N}]*" : "(?:e?s|e?d|ing|'s)?"}(?![\\p{L}\\p{N}])`;
}
const anyOf = (words: string[]) => new RegExp(`(${words.map(wordAt).join("|")})`, "giu");

/** When a found message was said, as a card says it: "오늘, 오전 4:16", "어제, …", else its day
 * ("12월 14일, …", a year's past with its year). */
export function foundWhen(t: Words, language: string, ts: string): string {
  const at = new Date(Number(ts) * 1000);
  const days = Math.round((startOfDay(new Date()).getTime() - startOfDay(at).getTime()) / 86_400_000);
  const day = days === 0 ? t("today") : days === 1 ? t("yesterday") : new Intl.DateTimeFormat(language, { ...(at.getFullYear() === new Date().getFullYear() ? {} : { year: "numeric" }), month: "long", day: "numeric" }).format(at);
  return `${day}, ${new Intl.DateTimeFormat(language, clockShape()).format(at)}`;
}

/** Where a found message is, as a card names it: a channel by its name (archived, said so); a
 * direct message of two "나와 다이렉트 메시지" when said to the reader — or by them to themselves
 * —, else "‹name› 채널과의 다이렉트 메시지"; a group's by its name, else its people's names in the
 * screen's list ("leafen3 및 Tester B"). */
export function foundPlace(o: Pick<Shown, "t" | "language" | "names" | "placeName" | "groupOf"> & { me: string }, match: Match): { where: string; talk: boolean } {
  const { t, names, me } = o;
  const channel = match.channel;
  const own = o.placeName(channel.id);
  if (channel.is_im) return { where: match.user !== me || own === names[me] ? t("dmWithMe") : t("dmWith", { name: own }), talk: true };
  if (channel.is_mpim) {
    const group = o.groupOf?.(channel.id);
    if (!group || group.name) return { where: group?.name || own, talk: true };
    const people = [...group.people].sort((a, b) => a.localeCompare(b, o.language, { sensitivity: "base" }));
    return { where: namesTogether(people), talk: true };
  }
  return { where: channel.is_archived ? t("archivedName", { channel: channel.name }) : channel.name, talk: false };
}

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
  // Found in the conversation open beside: where it is goes unsaid, but that it is a reply.
  within?: boolean;
};

/** One found; a hidden person's covered until asked for, as their message is. */
export function SearchCard(props: CardProps) {
  const { t, match, names } = props;
  const covered = useCovered(props.me);
  const [seen, setSeen] = useState(false);
  if (!match.user || !covered(match.user)) return <WholeCard {...props} />;
  if (seen) return <WholeCard {...props} unnamed match={{ ...match, username: t("hiddenPerson") }} names={{ ...names, [match.user]: t("hiddenPerson") }} />;
  // On a card: when, its clock alone; one that mentions the reader says so, with no way to see it from here.
  const mentions = mentionsMe(match.text, props.me);
  const when = new Intl.DateTimeFormat(props.language, clockShape()).format(new Date(Number(match.ts) * 1000));
  return (
    <div className="m-search-card m-covered">
      <CoveredWords t={t} when={when} mentions={mentions} onShow={mentions ? undefined : () => setSeen(true)} />
    </div>
  );
}

function WholeCard(props: CardProps & { unnamed?: boolean }) {
  const { t, language, names, match, words, me, unnamed, open: here, onOpen, onForward, within } = props;
  const shown = shownOf(match, names);
  const text = useLit(words);
  const { where, talk } = foundPlace(props, match);
  const line = conversationLine(t, match);
  const at = new Date(Number(match.ts) * 1000);
  const when = foundWhen(t, language, match.ts);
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
          <span className="m-search-place">
            {within ? reply && t("searchHereReply") : reply ? (talk ? t("threadIn", { place: where }) : <ChannelWords said={t("threadIn", { place: `# ${AT}` })} name={where} locked={match.channel.is_private} />)
              : <>{!talk && (match.channel.is_archived ? <I.Archive size={12} /> : match.channel.is_private ? <I.Lock size={12} /> : <I.Hash size={12} />)} {where}</>}
          </span>
          <span className="m-viewer-gap" />
          <button type="button" className="m-search-when" onClick={open}>{when}</button>
        </span>
        <span ref={text} className="m-search-text">
          {line ?? (rich ? <RichBlocks blocks={shown.blocks as RichBlock[]} names={names} me={me} /> : <MrkdwnText text={shown.text} names={names} me={me} />)}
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
        {!within && <button type="button" className="m-icon-button" aria-label={t("openInHome")} title={t("openInHome")} onClick={() => onOpen(match, true)}><I.Home size={16} /></button>}
      </span>
    </div>
  );
}
