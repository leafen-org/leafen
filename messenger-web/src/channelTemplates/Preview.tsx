// What a bundle's part looks like before it is added, in the window: a canvas
// as its writing reads, a list as a table of its first items, the workflows as
// lines of what each does.
import type { ReactNode } from "react";

import * as I from "../icons";
import type { Bundle, ListSpec } from "./bundles";
import { formatNumber, type Words } from "../words";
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

/** A list as it opens: a table of its columns and first items, under the
 * values of the column it is grouped by. */
export function ListPreview(props: { t: Words; spec: ListSpec; words: BundleWords; all: TemplateWords }) {
  const list = props.words.lists[props.spec.key];
  if (!list) return null;
  const columns = props.spec.columns.filter((column) => column.type !== "message");
  const by = props.spec.columns.find((column) => column.key === props.spec.views?.find((view) => view.opens)?.group);
  const colorOf = (column: ListSpec["columns"][number], value: string) => column.choices?.find(([one]) => one === value)?.[1] ?? "gray";
  const cell = (column: ListSpec["columns"][number], value?: string) => {
    if (value === undefined) return null;
    if (column.type === "select") return <span className="m-ct-choice" data-color={colorOf(column, value)}>{props.all.choices[value] ?? value}</span>;
    if (column.type === "rating") return <span aria-label={value}>{(column.emoji === ":fire:" ? "🔥" : "⭐").repeat(Number(value) || 0)}</span>;
    if (column.type === "user") return <I.Person size={16} />;
    if (column.type === "number") return formatNumber(Number(value));
    return value;
  };
  // Its choices in their order, or its ratings most first, those with items alone.
  const values = !by ? [] : by.type === "rating" ? ["3", "2", "1"] : (by.choices ?? []).map(([value]) => value);
  const groups = by ? values.map((value) => ({ value, items: list.items.filter((item) => item[by.key] === value) })).filter((one) => one.items.length > 0) : [{ value: "", items: list.items }];
  return (
    <div className="m-ct-list">
      <h1>{list.title}</h1>
      <p>{list.about}</p>
      {groups.map(({ value, items }) => (
        <section key={value} data-color={by?.type === "select" ? colorOf(by, value) : undefined}>
          {by && <h3><I.Caret size={12} /> {by.type === "select" ? props.all.choices[value] ?? value : cell(by, value)} <small>{props.t("itemCount", { count: items.length })}</small></h3>}
          <table>
            <thead><tr>{columns.map((column) => <th key={column.key}>{list.columns[column.key]}</th>)}</tr></thead>
            <tbody>
              {items.map((item, at) => (
                <tr key={at}>{columns.map((column) => <td key={column.key}>{cell(column, item[column.key])}</td>)}</tr>
              ))}
            </tbody>
          </table>
        </section>
      ))}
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
