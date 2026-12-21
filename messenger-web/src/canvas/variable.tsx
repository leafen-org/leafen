// A variable in a canvas's line, as Slack's: a blank by its name for what a
// copy of the canvas is to say there — words, a person, a channel or a day —,
// asked for by the form a workflow of the canvas shows (CanvasAutomations).
import { mergeAttributes, Node } from "@tiptap/core";
import type { Node as DocNode } from "@tiptap/pm/model";
import { NodeViewWrapper, ReactNodeViewRenderer, type NodeViewProps } from "@tiptap/react";

import * as I from "../icons";

export type VariableKind = "text" | "user" | "channel" | "date";
export type VariableMade = { name: string; kind: VariableKind };

export const KIND_MARKS: Record<VariableKind, typeof I.Hash> = { text: I.Formatting, user: I.At, channel: I.Hash, date: I.Calendar };

function VariableMark({ node }: NodeViewProps) {
  const Icon = KIND_MARKS[node.attrs.kind as VariableKind] ?? I.Formatting;
  return <NodeViewWrapper as="span" className="m-canvas-variable"><Icon size={14} /> {String(node.attrs.name)}</NodeViewWrapper>;
}

const kept = (name: string, or: string) => ({
  default: or,
  parseHTML: (element: HTMLElement) => element.getAttribute(`data-${name}`) ?? or,
  renderHTML: (attributes: Record<string, unknown>) => ({ [`data-${name}`]: attributes[name] }),
});

export const Variable = Node.create({
  name: "variable",
  group: "inline",
  inline: true,
  atom: true,
  addAttributes: () => ({ name: kept("name", ""), kind: kept("kind", "text") }),
  parseHTML: () => [{ tag: "span[data-canvas-variable]" }],
  renderHTML: ({ HTMLAttributes }) => ["span", mergeAttributes(HTMLAttributes, { "data-canvas-variable": "" })],
  renderText: ({ node }) => `{{${String(node.attrs.name)}}}`,
  addNodeView: () => ReactNodeViewRenderer(VariableMark, { as: "span" }),
});

/** A canvas's variables, each once, in the order they stand. */
export function variablesOf(doc: DocNode): VariableMade[] {
  const found = new Map<string, VariableMade>();
  doc.descendants((node) => {
    if (node.type.name === "variable" && !found.has(String(node.attrs.name))) found.set(String(node.attrs.name), { name: String(node.attrs.name), kind: node.attrs.kind as VariableKind });
  });
  return [...found.values()];
}
