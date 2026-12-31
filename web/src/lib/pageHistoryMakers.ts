import { pageHistoryAuthorKey, pageHistoryAuthorOf } from "@/lib/pageHistoryGroups";
import type { PageHistoryChange } from "@/pageHistoryWire.generated";

// Who made what in an entry more than one maker changed, for a preview that
// marks each maker's work in their color: every added word in its writer's color,
// every struck one in the color of who took it out, two makers' words within
// one block too, and the chip over a change naming who changed that block
// last.

/** A thing a preview marks: the page's name, a block, a database's row, a row's value or a column's head. */
export type PageHistoryMarked = { block: string } | { row: string; property?: string } | { head: string } | { title: true };

export function pageHistoryMarkKey(marked: PageHistoryMarked) {
  if ("block" in marked) return `block:${marked.block}`;
  if ("row" in marked) return marked.property ? `cell:${marked.row}:${marked.property}` : `row:${marked.row}`;
  if ("head" in marked) return `head:${marked.head}`;
  return "title";
}

export type PageHistoryMakerState = {
  by: string;
  content: Record<string, unknown>;
  plainText: string;
};

export type PageHistoryMarkMakers = {
  /** The words each block, or the name ("title"), read as after each change of them, oldest first, by pageHistoryMarkKey. */
  states: ReadonlyMap<string, readonly PageHistoryMakerState[]>;
  /** Who changed each thing last, by pageHistoryMarkKey. */
  latest: ReadonlyMap<string, string>;
};

/** An entry's changes, newest first as listed, as its makers' work (asked with every change and its words). */
export function pageHistoryMarkMakers(changes: readonly PageHistoryChange[]): PageHistoryMarkMakers {
  const states = new Map<string, PageHistoryMakerState[]>();
  const latest = new Map<string, string>();
  // A row the entry added is its adder's, whoever edits it after.
  const added = new Set<string>();
  for (let index = changes.length - 1; index >= 0; index -= 1) {
    const change = changes[index];
    const author = pageHistoryAuthorOf(change);
    // A page's or block's own change wrote no words, but the page's making its name.
    if (!author || change.itself === "list") continue;
    const by = pageHistoryAuthorKey(author);
    const marked: PageHistoryMarked[] = [];
    if (change.kind === "renamed" || change.itself === "made") marked.push({ title: true });
    else if (change.kind === "propertyChanged" && change.itemId) marked.push({ head: change.itemId });
    else if ((change.kind === "rowAdded" || change.kind === "rowEdited") && change.itemId) {
      const row = change.itemId;
      if (change.kind === "rowAdded") added.add(row);
      if (change.kind === "rowAdded" || !added.has(row)) marked.push({ row });
      for (const value of change.rowValues ?? []) marked.push({ row, property: value.propertyId });
    } else if (change.blockId) marked.push({ block: change.blockId });
    // A block commented on and edited is its editor's: the comment changed none of its words.
    const discussed = change.kind === "commented";
    for (const thing of marked) if (!discussed || !latest.has(pageHistoryMarkKey(thing))) latest.set(pageHistoryMarkKey(thing), by);
    if (change.words) {
      const key = pageHistoryMarkKey(change.kind === "renamed" || change.itself === "made" ? { title: true } : { block: change.blockId });
      const kept = states.get(key);
      const state = { by, content: change.words.content, plainText: change.words.plainText };
      if (kept) kept.push(state);
      else states.set(key, [state]);
    }
  }
  return { states, latest };
}
