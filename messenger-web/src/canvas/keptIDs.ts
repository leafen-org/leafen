// A canvas's block keeps its ID as its kind is changed — a line made one of a
// list, a list's line a paragraph, code words again —, so what was said of it
// and the links to it stay with it. A kind made anew comes with no ID, and a
// line lifted out of its list leaves the list's line behind: the line whose
// words are the same, in the same order, takes the ID that went.
// And an ID is one block's: a list or a quote a line is taken out of the
// middle of is two, and what was said of it stays with the one that has the
// words it was said of.
import type { Node } from "@tiptap/pm/model";
import { Plugin } from "@tiptap/pm/state";
import { ReplaceAroundStep, ReplaceStep, type Step } from "@tiptap/pm/transform";

import { newID } from "./blockIDs";
import { isRemote } from "./remote";
import { saidKey, type Said } from "./talkWords";

type Named = { from: number; to: number; line: number };

/** A document's lines of words in their order, and each block with an ID: where it is, and the line its words begin with. */
function linesOf(doc: Node): { lines: { at: number; words: string; id: string }[]; named: Map<string, Named> } {
  const lines: { at: number; words: string; id: string }[] = [];
  const named = new Map<string, Named>();
  doc.descendants((node, at) => {
    if (node.isInline) return false;
    const id = typeof node.attrs.id === "string" ? node.attrs.id : "";
    if (id) named.set(id, { from: at, to: at + node.nodeSize, line: lines.length });
    if (node.isTextblock) lines.push({ at, words: node.textContent, id });
    return true;
  });
  return { lines, named };
}

// Whether a step changes blocks, not letters alone.
const ofBlocks = (step: Step) => step instanceof ReplaceAroundStep || (step instanceof ReplaceStep && step.slice.content.firstChild?.isBlock === true);

/** The blocks with an ID another has: all but the one with the most of the words something was said of, else the first. */
function seconds(doc: Node, said: Said[]): number[] {
  const all = new Map<string, number[]>();
  doc.descendants((node, at) => {
    if (node.isInline) return false;
    const id = typeof node.attrs.id === "string" ? node.attrs.id : "";
    if (id) all.set(id, [...(all.get(id) ?? []), at]);
    return !node.isTextblock;
  });
  return [...all].flatMap(([id, places]) => {
    if (places.length < 2) return [];
    const held = places.map((at) => {
      const node = doc.nodeAt(at)!;
      const words = node.textBetween(0, node.content.size, " ");
      return said.filter((one) => one.anchor === id && one.quote && words.includes(one.quote)).length;
    });
    const kept = places[held.indexOf(Math.max(...held))];
    return places.filter((at) => at !== kept);
  });
}

/** By its place, the ID each line's block takes: the innermost that something is said of, else the innermost. */
function taken(was: Node, doc: Node, said: Said[]): Map<number, string> {
  const takes = new Map<number, string>();
  const [had, has] = [linesOf(was), linesOf(doc)];
  // Lines put in or taken out: blocks came or went, none changed its kind.
  if (had.lines.length !== has.lines.length) return takes;
  const spoken = new Set(said.map((one) => one.anchor));
  for (const [id, block] of had.named) {
    const line = has.lines[block.line];
    if (has.named.has(id) || !line || line.words !== had.lines[block.line]?.words || doc.nodeAt(line.at)?.type.name === "title") continue;
    // A line with the ID it had keeps it, unless something is said of the block that went from around it, and nothing of the line.
    const own = had.named.get(line.id);
    if (own && !(own.from > block.from && own.to < block.to && spoken.has(id) && !spoken.has(line.id))) continue;
    const first = takes.get(line.at);
    if (!first || spoken.has(id) || !spoken.has(first)) takes.set(line.at, id);
  }
  return takes;
}

export function keptIDs() {
  return new Plugin({
    appendTransaction(transactions, before, now) {
      if (!transactions.some((one) => !isRemote(one) && one.steps.some(ofBlocks))) return null;
      const said = saidKey.getState(now)?.said ?? [];
      const change = now.tr;
      for (const [at, id] of taken(before.doc, now.doc, said)) change.setNodeAttribute(at, "id", id);
      for (const at of seconds(now.doc, said)) change.setNodeAttribute(at, "id", newID());
      return change.docChanged ? change : null;
    },
  });
}
