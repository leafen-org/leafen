// What an app's screens are built with in place of React's own: the same
// elements, with a way through the screens said in a line held whole
// (ways.ts). Named in the apps' vite.config.ts, so a line is held wherever it
// is drawn, those written later too.
import { createElement, type ReactNode } from "react";
import * as react from "react/jsx-runtime";
import { hasArrow, waysCut } from "./ways";

export { Fragment } from "react/jsx-runtime";
export type { JSX } from "react/jsx-runtime";

// Drawn in elements of names of their own, which no screen's rule for its spans reaches. A box in a line takes
// no underline from the link it is in unless it asks.
const LINE = { textDecoration: "inherit" } as const;
const BOX = { ...LINE, display: "inline-block" } as const;

/**
 * A way drawn, given its names and what stands between them (namesOf): in one place, folding between names where the
 * line has no room for all, and in a name only where that one alone is longer than the line.
 */
export function wayDrawn(names: readonly ReactNode[], key: string | number): ReactNode {
  return createElement("leafen-way", { key, style: BOX }, ...names.map((name, at) => at % 2 === 0
    ? createElement("leafen-name", { key: at, style: BOX }, name)
    : name || createElement("wbr", { key: at })));
}

/**
 * A line drawn with its ways whole, the line itself where it says none: in one piece, so a row that sets its items
 * apart takes it for one, as before.
 */
function waysHeld(line: string, key: string): ReactNode {
  const parts = waysCut(line);
  if (!parts) return line;
  if (parts.length === 1) return wayDrawn(parts[0] as string[], key);
  return createElement("leafen-line", { key, style: LINE }, ...parts.map((part, at) => typeof part === "string" ? part : wayDrawn(part, at)));
}

/** Elements whose words are no lines of the screen: a choice's, a field's, a drawing's, what a person is writing in. */
const PLAIN = new Set(["option", "textarea", "title", "style", "script", "text", "tspan"]);

type Props = Record<string, unknown> & { children?: unknown };

const held = (child: unknown, at = 0): unknown => typeof child === "string" && hasArrow(child) ? waysHeld(child, `line${at}`) : child;

/** An element's props with the lines right in it held. */
export function propsHeld(type: unknown, props: Props): Props {
  if (typeof type !== "string") return props;
  const { children } = props;
  if (typeof children === "string") {
    if (!hasArrow(children)) return props;
  } else if (!Array.isArray(children) || !children.some((child) => typeof child === "string" && hasArrow(child))) return props;
  if (PLAIN.has(type) || props.contentEditable) return props;
  return { ...props, children: Array.isArray(children) ? children.map((child, at) => held(child, at)) : held(children) };
}

export const jsx: typeof react.jsx = (type, props, key) => react.jsx(type, propsHeld(type, props as Props), key);
export const jsxs: typeof react.jsxs = (type, props, key) => react.jsxs(type, propsHeld(type, props as Props), key);
