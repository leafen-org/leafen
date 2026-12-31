// A way whose names are marked ("<b>General</b> → <b>Edit</b>"), or in a line
// with a mark elsewhere: a library that draws a marked line makes its elements
// itself, past jsx-runtime.ts, and an arrow then stands between two elements,
// where its own words tell nothing. What it drew is held here.
import { Children, isValidElement, type ReactNode } from "react";

import { wayDrawn } from "./jsx-runtime";
import { hasArrow, namesOf, waysOf, wayWithMarks } from "./ways";

/** What an element says, as far as it is given it. */
function saidIn(node: ReactNode): string {
  if (typeof node === "string" || typeof node === "number") return String(node);
  if (Array.isArray(node)) return node.map(saidIn).join("");
  return isValidElement<{ children?: ReactNode }>(node) ? saidIn(node.props.children) : "";
}

/** A line's words and elements, one after another, with the ways its own words say held whole. */
export function waysAmong(line: ReactNode): ReactNode {
  const parts = Children.toArray(line);
  if (!parts.some((part) => typeof part === "string" && hasArrow(part))) return line;
  let said = "";
  const all = parts.map((node) => {
    const from = said.length;
    said += saidIn(node);
    return { node, from, to: said.length };
  });
  const across = (at: number) => all.find((each) => typeof each.node !== "string" && each.from < at && each.to > at);
  const drawn = (from: number, to: number): ReactNode[] => all.flatMap(({ node, from: start, to: end }) =>
    typeof node === "string" ? said.slice(Math.max(start, from), Math.max(start, from, Math.min(end, to))) || []
      : start >= from && end <= to && (end > start || end < to) ? [node] : []);
  const out: ReactNode[] = [];
  let at = 0;
  for (const way of waysOf(said)) {
    const found = said.indexOf(way, at);
    // A name marked is whole as it is marked.
    if (found < 0) continue;
    const [first, last] = wayWithMarks(said, found, found + way.length);
    const from = across(first)?.from ?? first, to = across(last)?.to ?? last;
    const names = namesOf(said.slice(from, to));
    let next = from;
    const cuts = names.map((name) => [next, next += name.length] as const);
    if (from < at || cuts.some(([start]) => across(start))) continue;
    out.push(...drawn(at, from), wayDrawn(cuts.map(([start, end]) => {
      const name = drawn(start, end);
      return name.length > 1 ? name : name[0] ?? "";
    }), from));
    at = to;
  }
  return at ? [...out, ...drawn(at, said.length)] : line;
}
