// Markdown read as elements of the page — headings, paragraphs, lists with
// their boxes, quotes, code, tables, rules, links, pictures by their words —
// never as HTML: what a file writes as HTML stays the text it is.
import { Fragment, type ReactNode } from "react";

type Block =
  | { kind: "heading"; level: number; text: string }
  | { kind: "paragraph"; text: string }
  | { kind: "code"; text: string }
  | { kind: "quote"; blocks: Block[] }
  | { kind: "list"; ordered: boolean; start: number; items: { checked?: boolean; blocks: Block[] }[] }
  | { kind: "table"; head: string[]; align: Side[]; rows: string[][] }
  | { kind: "rule" };

const BULLET = /^( {0,3})([-*+]|\d{1,9}[.)])(?: +|$)/;
const NEST_MOST = 12;

type Side = "left" | "center" | "right" | undefined;
const sideOf = (mark: string): Side => (/^:.*:$/.test(mark) ? "center" : mark.endsWith(":") ? "right" : mark.startsWith(":") ? "left" : undefined);

function cells(line: string): string[] {
  const inner = line.trim().replace(/^\|/, "").replace(/(?<!\\)\|$/, "");
  return inner.split(/(?<!\\)\|/).map((cell) => cell.trim().replace(/\\\|/g, "|"));
}

/** Reads lines into blocks; a block inside another (a quote, a list) the same way, so deep. */
export function blocksOf(lines: string[], depth = 0): Block[] {
  const blocks: Block[] = [];
  let at = 0;
  const line = () => lines[at] ?? "";
  while (at < lines.length) {
    if (!line().trim()) {
      at++;
      continue;
    }
    const fence = /^ {0,3}(`{3,}|~{3,})/.exec(line());
    if (fence) {
      const code: string[] = [];
      for (at++; at < lines.length && !line().trim().startsWith(fence[1]); at++) code.push(line());
      at++;
      blocks.push({ kind: "code", text: code.join("\n") });
      continue;
    }
    if (/^ {4}/.test(line())) {
      const code: string[] = [];
      for (; at < lines.length && (/^ {4}/.test(line()) || !line().trim()); at++) code.push(line().slice(4));
      blocks.push({ kind: "code", text: code.join("\n").trimEnd() });
      continue;
    }
    const heading = /^ {0,3}(#{1,6})(?:\s+(.*?))?(?:\s+#+)?\s*$/.exec(line());
    if (heading) {
      blocks.push({ kind: "heading", level: heading[1].length, text: heading[2] ?? "" });
      at++;
      continue;
    }
    if (/^ {0,3}([-*_])(?:\s*\1){2,}\s*$/.test(line())) {
      blocks.push({ kind: "rule" });
      at++;
      continue;
    }
    if (/^ {0,3}>/.test(line()) && depth < NEST_MOST) {
      const inner: string[] = [];
      for (; at < lines.length && (/^ {0,3}>/.test(line()) || (line().trim() && inner.length > 0)); at++) inner.push(line().replace(/^ {0,3}> ?/, ""));
      blocks.push({ kind: "quote", blocks: blocksOf(inner, depth + 1) });
      continue;
    }
    if (BULLET.test(line()) && depth < NEST_MOST) {
      const ordered = /\d/.test(BULLET.exec(line())?.[2] ?? "");
      const list: Block = { kind: "list", ordered, start: ordered ? parseInt(BULLET.exec(line())?.[2] ?? "1", 10) : 1, items: [] };
      while (at < lines.length) {
        const mark = BULLET.exec(line());
        if (!mark || /\d/.test(mark[2]) !== ordered) break;
        const indent = mark[0].length;
        const inner = [line().slice(indent)];
        for (at++; at < lines.length; at++) {
          if (!line().trim()) {
            // A blank line ends the item unless what follows stands under it.
            const next = lines.slice(at + 1).find((one) => one.trim());
            if (next === undefined || /^\s*/.exec(next)![0].length < Math.min(indent, 2)) break;
            inner.push("");
          } else if (/^\s*/.exec(line())![0].length >= Math.min(indent, 2)) inner.push(line().slice(Math.min(indent, /^\s*/.exec(line())![0].length)));
          else if (BULLET.test(line()) || /^ {0,3}(#{1,6}\s|>|```|~~~)/.test(line())) break;
          else inner.push(line());
        }
        while (at < lines.length && !line().trim()) at++;
        const box = /^\[([ xX])\]\s+/.exec(inner[0]);
        if (box) inner[0] = inner[0].slice(box[0].length);
        list.items.push({ checked: box ? box[1] !== " " : undefined, blocks: blocksOf(inner, depth + 1) });
      }
      blocks.push(list);
      continue;
    }
    if (line().includes("|") && /^ {0,3}\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/.test(lines[at + 1] ?? "") && (lines[at + 1] ?? "").includes("-")) {
      const head = cells(line());
      const align = cells(lines[at + 1]).map(sideOf);
      if (align.length === head.length) {
        const rows: string[][] = [];
        for (at += 2; at < lines.length && line().trim() && line().includes("|"); at++) rows.push(cells(line()));
        blocks.push({ kind: "table", head, align, rows });
        continue;
      }
    }
    const words = [line()];
    for (at++; at < lines.length && line().trim(); at++) {
      const under = /^ {0,3}(=+|-+)\s*$/.exec(line());
      if (under) {
        blocks.push({ kind: "heading", level: under[1][0] === "=" ? 1 : 2, text: words.join("\n") });
        words.length = 0;
        at++;
        break;
      }
      if (/^ {0,3}(#{1,6}\s|>|```|~~~)/.test(line()) || BULLET.test(line())) break;
      words.push(line());
    }
    if (words.length) blocks.push({ kind: "paragraph", text: words.join("\n") });
  }
  return blocks;
}

// The marks within a line, tried in this order; the groups are numbered through all of them.
const INLINE = new RegExp(
  [
    /(\\[\\`*_{}[\]()#+\-.!~|<>])/, // what a backslash keeps as it is
    /(?<ticks>`+)([\s\S]*?[^`])\k<ticks>(?!`)/, // code
    /!\[([^\]]*)\]\(([^()\s]*)(?:\s+"[^"]*")?\)/, // a picture
    /\[((?:\\.|[^\\\]])*)\]\(([^()\s]*(?:\([^()\s]*\)[^()\s]*)?)(?:\s+"[^"]*")?\)/, // a link
    /<(https?:\/\/[^\s<>]+)>/, // an address in angle brackets
    /(https?:\/\/[^\s<>"']*[^\s<>"'.,;:!?)\]])/, // an address alone
    /(?<three>\*\*\*|___)(?=\S)([\s\S]*?\S)\k<three>/, // strong and emphasized
    /(?<two>\*\*|__)(?=\S)([\s\S]*?\S)\k<two>/, // strong
    /(?<one>\*|_)(?=\S)([\s\S]*?\S)\k<one>/, // emphasized
    /~~(?=\S)([\s\S]*?\S)~~/, // struck through
    /( {2,}|\\)\n/, // a line broken on purpose
  ]
    .map((mark) => mark.source)
    .join("|"),
);

const followed = (address: string) => (/^(https?:|mailto:)/i.test(address) ? address : undefined);

/** A line's marks as elements, so deep. */
function inline(text: string, depth = 0): ReactNode[] {
  const parts: ReactNode[] = [];
  let rest = text;
  while (rest) {
    const found = depth < NEST_MOST ? INLINE.exec(rest) : null;
    if (!found) {
      parts.push(rest);
      break;
    }
    if (found.index) parts.push(rest.slice(0, found.index));
    const [whole, escaped, , code, picture, , words, address, bare, plain, , both, , strong, mark, light, struck] = found;
    const before = rest[found.index - 1] ?? "";
    const after = rest[found.index + whole.length] ?? "";
    const link = (to: string, shown: ReactNode) => (followed(to) ? <a href={to} target="_blank" rel="noopener noreferrer">{shown}</a> : shown);
    if (escaped) parts.push(escaped[1]);
    else if (code !== undefined) parts.push(<code>{code.replace(/^ (.*) $/, "$1")}</code>);
    else if (picture !== undefined) parts.push(<em>{picture}</em>);
    else if (words !== undefined) parts.push(link(address, inline(words, depth + 1)));
    else if (bare || plain) parts.push(link(bare ?? plain, bare ?? plain));
    // An underscore inside a word is the word's own.
    else if (mark === "_" && (/\w/.test(before) || /\w/.test(after))) parts.push(whole);
    else if (both !== undefined) parts.push(<strong><em>{inline(both, depth + 1)}</em></strong>);
    else if (strong !== undefined) parts.push(<strong>{inline(strong, depth + 1)}</strong>);
    else if (light !== undefined) parts.push(<em>{inline(light, depth + 1)}</em>);
    else if (struck !== undefined) parts.push(<s>{inline(struck, depth + 1)}</s>);
    else parts.push(<br />);
    rest = rest.slice(found.index + whole.length);
  }
  return parts.map((part, index) => <Fragment key={index}>{part}</Fragment>);
}

function shown(block: Block, key: number): ReactNode {
  switch (block.kind) {
    case "heading": {
      const Level = `h${block.level}` as "h1";
      return <Level key={key}>{inline(block.text)}</Level>;
    }
    case "paragraph":
      return <p key={key}>{inline(block.text)}</p>;
    case "code":
      return (
        <pre key={key}>
          <code>{block.text}</code>
        </pre>
      );
    case "quote":
      return <blockquote key={key}>{block.blocks.map(shown)}</blockquote>;
    case "rule":
      return <hr key={key} />;
    case "table":
      return (
        <table key={key}>
          <thead>
            <tr>
              {block.head.map((cell, index) => (
                <th key={index} style={{ textAlign: block.align[index] }}>
                  {inline(cell)}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {block.rows.map((row, at) => (
              <tr key={at}>
                {block.head.map((_, index) => (
                  <td key={index} style={{ textAlign: block.align[index] }}>
                    {inline(row[index] ?? "")}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      );
    case "list": {
      const items = block.items.map((item, index) => (
        <li key={index} className={item.checked === undefined ? undefined : "task"}>
          {item.checked !== undefined && <input type="checkbox" className="light-parts" checked={item.checked} readOnly disabled />}
          {item.blocks.map((inner, at) => (at === 0 && inner.kind === "paragraph" ? <Fragment key={at}>{inline(inner.text)}</Fragment> : shown(inner, at)))}
        </li>
      ));
      return block.ordered ? (
        <ol key={key} start={block.start}>
          {items}
        </ol>
      ) : (
        <ul key={key}>{items}</ul>
      );
    }
  }
}

export function Markdown({ text }: { text: string }) {
  const body = text.replace(/^﻿/, "").replace(/\r\n?/g, "\n");
  // What some tools write at the head of a file, kept as it is.
  const head = /^---\n([\s\S]*?)\n---\n/.exec(body);
  return (
    <>
      {head && (
        <pre>
          <code>{head[1]}</code>
        </pre>
      )}
      {blocksOf((head ? body.slice(head[0].length) : body).replace(/\t/g, "    ").split("\n")).map(shown)}
    </>
  );
}
