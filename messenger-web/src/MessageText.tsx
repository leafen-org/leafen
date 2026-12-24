// A message drawn: from its rich text blocks when it has them (sections, lists,
// quotes, code blocks, headings, dividers, and words bold, italic, struck,
// underlined or code), else from its text in mrkdwn (*bold*, _italic_,
// ~struck~, `code`, ```code blocks```, > quotes).
import type { ReactNode } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { AskedWordsOf } from "./askedCard";
import { ChannelMention } from "./ChannelMention";
import { EmojiFace } from "./EmojiFace";
import { givenIn } from "./givenLinks";
import { GivenMention } from "./GivenMention";
import { MessageMention } from "./MessageMention";
import { messageAt } from "./messageLinks";
import { GroupMention } from "./GroupMention";
import * as I from "./icons";
import { linkTarget, SlackText } from "./mrkdwn";
import { useMentionNames } from "./quick";
import { UserMention } from "./UserMention";
import { toned, type Inline, type RichBlock, type RichElement, type Style } from "./richtext";

// card: the server's own card, whose lines are said by what they mean (askedCard.tsx).
type Names = { names: Record<string, string>; me: string; card?: boolean };

/** A code block: its words kept as they are, read as code is (from the left, whichever way the words
 * around it are), and a button at its top end that copies them ("Copy" on every screen). */
function CodeBlock({ code }: { code: string }) {
  return (
    <pre className="m-rt-pre" dir="auto">
      {code}
      <button type="button" className="m-copy-code" aria-label="Copy" title="Copy" onClick={() => void copyText(code)}>
        <I.Copy size={18} />
      </button>
    </pre>
  );
}

function styled(content: ReactNode, style: Style | undefined, key: number): ReactNode {
  let node = content;
  if (style?.code) node = <code className="m-rt-code">{node}</code>;
  if (style?.underline) node = <u>{node}</u>;
  if (style?.strike) node = <s>{node}</s>;
  if (style?.italic) node = <em>{node}</em>;
  if (style?.bold) node = <strong>{node}</strong>;
  return <span key={key}>{node}</span>;
}

function inlines(elements: Inline[], who: Names): ReactNode[] {
  return elements.map((element, key) => {
    switch (element.type) {
      case "text":
        return styled(
          element.text.split("\n").flatMap((line, index) => (index === 0 ? [line] : [<br key={index} />, line])),
          element.style,
          key,
        );
      case "link": {
        // An address of another kind is its words alone (linkTarget).
        const target = linkTarget(element.url), given = target && !element.text ? givenIn([target])[0] : undefined;
        return styled(
          target && !element.text && messageAt(target) ? <MessageMention url={target} {...who} />
            : target && given && given.kind !== "workflow" && given.kind !== "section" ? <GivenMention one={given} href={target} said={element.url} /> : target ? (
            <a href={target} dir={element.text && element.text !== element.url ? undefined : "ltr"} target="_blank" rel="noreferrer noopener">
              {element.text || element.url}
            </a>
          ) : (
            element.text || element.url
          ),
          element.style,
          key,
        );
      }
      case "user":
        return <UserMention key={key} id={element.user_id} name={who.names[element.user_id] ?? element.user_id} me={who.me} />;
      case "broadcast":
        return (
          <span key={key} dir="auto" className="m-mention m-mention-me">
            @{element.range}
          </span>
        );
      case "usergroup":
        return <GroupMention key={key} id={element.usergroup_id} me={who.me} />;
      case "channel":
        return <ChannelMention key={key} id={element.channel_id} />;
      case "variable":
        return <span key={key} className="m-var">{"{} "}{element.label ?? element.name}</span>;
      case "emoji":
        return <span key={key} className="m-rt-emoji" title={`:${toned(element)}:`}><EmojiFace name={toned(element)} /></span>;
    }
  });
}

/** The messenger's own words to the reader, the channels (<#C…>) and the people (<@U…>) they name drawn as a message's are. */
export function OwnWords({ text, who }: { text: string; who: Names }): ReactNode {
  return text.split(/(<[#@][A-Z0-9]+>)/).map((part, at) => {
    const [, kind, id] = /^<([#@])([A-Z0-9]+)>$/.exec(part) ?? [];
    return !id ? part : kind === "#" ? <ChannelMention key={at} id={id} /> : <UserMention key={at} id={id} name={who.names[id] ?? id} me={who.me} />;
  });
}

const boldIn = (elements: Inline[]) => new Set(elements.flatMap((one) => (one.type === "text" && one.style?.bold ? [one.text] : [])));

function element(item: RichElement, key: number, who: Names): ReactNode {
  switch (item.type) {
    case "rich_text_section":
      return <div key={key} className="m-rt-section">{who.card && item.asked
        ? <AskedWordsOf line={item.asked} sentence={inlines(item.elements, who)} bold={boldIn(item.elements)} names={who.names} me={who.me} /> : inlines(item.elements, who)}</div>;
    case "rich_text_header": {
      const Heading = (["h1", "h2", "h3"] as const)[Math.min(Math.max(item.level, 1), 3) - 1];
      return <Heading key={key} className={`m-rt-h m-rt-h${item.level}`}>{inlines(item.elements, who)}</Heading>;
    }
    case "rich_text_list": {
      // A deeper level stands 28px further in, its marks its level's (• ◦ ▪, 1.
      // a. i.), a numbered one counting on from its offset.
      const List = item.style === "ordered" ? "ol" : "ul";
      const indent = item.indent ?? 0;
      return (
        <List key={key} className={`m-rt-list m-rt-level-${indent % 3}`} style={indent ? { paddingInlineStart: (indent + 1) * 28 } : undefined} start={item.style === "ordered" ? (item.offset ?? 0) + 1 : undefined}>
          {item.elements.map((entry, index) => (
            <li key={index}>{inlines(entry.elements, who)}</li>
          ))}
        </List>
      );
    }
    // Drawn with the lists in it (pieces).
    case "rich_text_quote":
      return null;
    case "rich_text_preformatted":
      return <CodeBlock key={key} code={item.elements.map((entry) => (entry.type === "text" ? entry.text : entry.type === "link" ? entry.text || entry.url : "")).join("")} />;
    case "rich_text_divider":
      return <div key={key} role="separator" className="m-rt-divider" />;
  }
}

const inQuote = (item?: RichElement) => item?.type === "rich_text_quote" || (item?.type === "rich_text_list" && Boolean(item.border));

// A block's pieces, the lists one after another held together, so the levels of one stand in from the
// same side of it whichever way its words read; a quote and the lists in it, one quote.
function pieces(items: RichElement[], who: Names): ReactNode[] {
  const out: ReactNode[] = [];
  let lists: ReactNode[] = [];
  let quote: ReactNode[] = [];
  items.forEach((item, key) => {
    const quoted = inQuote(item);
    const begins = quoted && !inQuote(items[key - 1]);
    if (begins) out.push(<blockquote key={key} className="m-rt-quote">{(quote = [])}</blockquote>);
    const into = quoted ? quote : out;
    if (item.type === "rich_text_quote") return void into.push(<div key={key}>{inlines(item.elements, who)}</div>);
    const drawn = element(item, key, who);
    if (item.type !== "rich_text_list") return void into.push(drawn);
    if (items[key - 1]?.type !== "rich_text_list" || begins || (!quoted && inQuote(items[key - 1]))) into.push(<div key={key} className="m-rt-lists">{(lists = [])}</div>);
    lists.push(drawn);
  });
  return out;
}

/** Rich text blocks drawn. Words read their own way, as their first letter does, and line up with the
 * screen's start (text.css). */
export function RichBlocks({ blocks, names: authors, me, card }: { blocks: RichBlock[] } & Names): ReactNode {
  const names = useMentionNames(authors);
  return blocks.map((block, index) => (
    <div key={index} className="m-rt" dir="auto">
      {pieces(block.elements, { names, me, card })}
    </div>
  ));
}

// mrkdwn's inline marks in one run of text: `code`, *bold*, _italic_ and
// ~struck~, each opening after a space or the start and closing before a space,
// punctuation or the end.
function mrkdwnInline(text: string, who: Names, key: { n: number }): ReactNode[] {
  const out: ReactNode[] = [];
  const pattern = /(^|[\s(])(`([^`\n]+)`|\*([^*\n]+)\*|_([^_\n]+)_|~([^~\n]+)~)(?=$|[\s.,!?:;)])/g;
  let last = 0;
  for (const match of text.matchAll(pattern)) {
    const start = (match.index ?? 0) + match[1].length;
    if (start > last) out.push(<SlackText key={key.n++} text={text.slice(last, start)} names={who.names} me={who.me} />);
    const [, , , code, bold, italic, strike] = match;
    if (code !== undefined) out.push(<code key={key.n++} className="m-rt-code">{code.replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&")}</code>);
    else {
      const inner = mrkdwnInline(bold ?? italic ?? strike ?? "", who, key);
      out.push(bold !== undefined ? <strong key={key.n++}>{inner}</strong> : italic !== undefined ? <em key={key.n++}>{inner}</em> : <s key={key.n++}>{inner}</s>);
    }
    last = start + match[2].length;
  }
  if (last < text.length) out.push(<SlackText key={key.n++} text={text.slice(last)} names={who.names} me={who.me} />);
  return out;
}

/** A message's text in mrkdwn, drawn: its words read their own way in the line they stand in, whichever
 * way the screen does. In a line cut at its end the line itself reads their way (ownWay.css), so it is
 * `cut` there. */
export function MrkdwnText({ text, names, me, cut }: { text: string; cut?: boolean } & Names): ReactNode {
  const who = { names, me };
  const key = { n: 0 };
  const out: ReactNode[] = [];
  // Whether a quote or code stands in it, on lines of its own.
  let stands = false;
  const parts = text.split(/```/);
  parts.forEach((part, index) => {
    if (index % 2 === 1) {
      stands = true;
      out.push(<CodeBlock key={key.n++} code={part.replace(/^\n/, "").replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&")} />);
      return;
    }
    const lines = part.split("\n");
    let quote: string[] = [];
    // A quote is a block of its own: the line after it starts under it.
    let ended = false;
    const flushQuote = () => {
      if (quote.length > 0) {
        out.push(<blockquote key={key.n++} className="m-rt-quote">{quote.flatMap((line, at) => (at === 0 ? mrkdwnInline(line, who, key) : [<br key={key.n++} />, ...mrkdwnInline(line, who, key)]))}</blockquote>);
        ended = stands = true;
      }
      quote = [];
    };
    // A line begun with > is quoted, its space after it or not, written as the
    // messenger keeps it (&gt;) or as an app sent it; >>> quotes the rest.
    let rest = false;
    lines.forEach((line, at) => {
      const whole = !rest && /^(&gt;|>){3}/.test(line);
      if (whole || rest || /^(&gt;|>)/.test(line)) {
        // An empty line before it stays one, though a break right before a block shows none.
        if (quote.length === 0 && at > 0 && lines[at - 1] === "") out.push(<br key={key.n++} />);
        rest ||= whole;
        quote.push(whole ? line.replace(/^(&gt;|>){3} ?/, "") : rest ? line : line.replace(/^(&gt;|>) ?/, ""));
        return;
      }
      flushQuote();
      if (at > 0 && !ended && !(at === lines.length - 1 && line === "" && index < parts.length - 1)) out.push(<br key={key.n++} />);
      ended = false;
      out.push(...mrkdwnInline(line, who, key));
    });
    flushQuote();
  });
  if (cut) return out;
  return stands ? <div className="m-rt" dir="auto">{out}</div> : <span dir="auto">{out}</span>;
}
