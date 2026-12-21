// What a bundle's part looks like before it is added, as Slack's window shows
// it: a canvas as its writing reads, a list as a table of its first items, the
// workflows as lines of what each does.
import type { ReactNode } from "react";

import * as I from "../icons";
import type { Bundle, ListSpec } from "./bundles";
import type { BundleWords, TemplateWords } from "./words";

// *bold* within a line.
function inline(text: string): ReactNode[] {
  return text.split(/(\*\*[^*]+\*\*)/).map((piece, at) => (/^\*\*[^*]+\*\*$/.test(piece) ? <strong key={at}>{piece.slice(2, -2)}</strong> : piece));
}

// Which list a line is of, if any.
const kindOf = (line: string) => (/^- \[ \] /.test(line) ? "check" : /^- /.test(line) ? "bullet" : /^\d+\. /.test(line) ? "number" : "");

/** A canvas's Markdown as it reads: headings, paragraphs, lists, checklists and tables. */
export function CanvasPreview(props: { title: string; body: string }) {
  const blocks: ReactNode[] = [];
  const lines = props.body.split("\n");
  for (let at = 0; at < lines.length; at++) {
    const line = lines[at]!;
    if (!line.trim()) continue;
    const heading = /^(#{1,3}) (.*)$/.exec(line);
    if (heading) {
      blocks.push(heading[1]!.length === 1 ? <h2 key={at}>{inline(heading[2]!)}</h2> : <h3 key={at}>{inline(heading[2]!)}</h3>);
      continue;
    }
    if (line.startsWith("|")) {
      const rows: string[][] = [];
      for (; at < lines.length && lines[at]!.startsWith("|"); at++) {
        if (!/^\|[\s|:-]+\|$/.test(lines[at]!)) rows.push(lines[at]!.slice(1, -1).split("|").map((cell) => cell.trim()));
      }
      at--;
      const [head = [], ...body] = rows;
      blocks.push(
        <table key={at}>
          <thead><tr>{head.map((cell, index) => <th key={index}>{inline(cell)}</th>)}</tr></thead>
          <tbody>{body.map((row, index) => <tr key={index}>{row.map((cell, column) => <td key={column}>{inline(cell)}</td>)}</tr>)}</tbody>
        </table>,
      );
      continue;
    }
    const kind = kindOf(line);
    if (kind) {
      const items: string[] = [];
      for (; at < lines.length && kindOf(lines[at]!) === kind; at++) items.push(lines[at]!.replace(/^(- \[ \] |- |\d+\. )/, ""));
      at--;
      const Tag = kind === "number" ? "ol" : "ul";
      blocks.push(
        <Tag key={at} className={kind === "check" ? "m-ct-checks" : undefined}>
          {items.map((item, index) => <li key={index}>{kind === "check" && <span className="m-ct-box" aria-hidden="true" />}{inline(item)}</li>)}
        </Tag>,
      );
      continue;
    }
    blocks.push(<p key={at}>{inline(line)}</p>);
  }
  return (
    <div className="m-ct-canvas">
      <h1>{props.title}</h1>
      {blocks}
    </div>
  );
}

/** A list as a table of its columns and first items. */
export function ListPreview(props: { spec: ListSpec; words: BundleWords; all: TemplateWords }) {
  const list = props.words.lists[props.spec.key];
  if (!list) return null;
  const columns = props.spec.columns.filter((column) => column.type !== "message");
  const cell = (column: ListSpec["columns"][number], value?: string) => {
    if (value === undefined) return null;
    if (column.type === "select") {
      const color = column.choices?.find(([one]) => one === value)?.[1] ?? "gray";
      return <span className="m-ct-choice" data-color={color}>{props.all.choices[value] ?? value}</span>;
    }
    if (column.type === "rating") return <span aria-label={value}>{"⭐".repeat(Number(value) || 0)}</span>;
    return value;
  };
  return (
    <div className="m-ct-list">
      <h1>{list.title}</h1>
      <p>{list.about}</p>
      <table>
        <thead><tr>{columns.map((column) => <th key={column.key}>{list.columns[column.key]}</th>)}</tr></thead>
        <tbody>
          {list.items.map((item, at) => (
            <tr key={at}>{columns.map((column) => <td key={column.key}>{cell(column, item[column.key])}</td>)}</tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** The workflows of a bundle, a line each. */
export function FlowsPreview(props: { bundle: Bundle; words: BundleWords }) {
  return (
    <div className="m-ct-flows">
      {props.bundle.flows.map((flow) => (
        <div key={flow.key} className="m-ct-flow">
          <span className="m-ct-flow-mark" data-kind={flow.kind} aria-hidden="true"><I.Workflow size={20} /></span>
          <span>
            <strong>{props.words.flows[flow.key]?.title}</strong>
            <small>{props.words.flows[flow.key]?.about}</small>
          </span>
        </div>
      ))}
    </div>
  );
}
