import * as Y from "yjs";
import { newId } from "@/lib/ids";
import type { SuggestingTextRun } from "./suggestingInputModel";
import type { SuggestedMarks, SuggestedRange, SuggestingKey, SuggestingOp } from "./suggestingHistory";
import type { SuggestedEdit, SuggestedReceipt } from "./suggestingMode";

/** A block's text and its suggestion route, as a suggestion's undo uses them (SuggestingInputQueue). */
export type SuggestingQueueAccess = {
  document: Y.Doc;
  text(): Y.Text;
  runs(): SuggestingTextRun[];
  send(edit: Omit<SuggestedEdit, "blockId" | "expectedText">): Promise<SuggestedReceipt | void>;
  deleteRange(start: number, end: number): Promise<unknown>;
  insert(text: string, at: Y.RelativePosition, marks: SuggestedMarks): Promise<SuggestedRange[]>;
  /** A structural edit to the route, as it is sent: no wait for the block's text. */
  suggest(edit: Omit<SuggestedEdit, "blockId" | "expectedText">): Promise<SuggestedReceipt | void>;
  takeBack(suggestionId: string): Promise<boolean>;
  /** A block was suggested again: the caret goes into it once the page holds it. */
  blockMade(blockId: string): void;
  graphChanged(): void;
};

/** One character of a block's text before a suggestion, held where it is. */
export type CharacterBefore = SuggestedRange & { text: string | null; attributes: Readonly<Record<string, unknown>> };

const FORMATTING = ["bold", "italic", "underline", "strikethrough", "code", "color", "background", "link"] as const;

function formattingOf(attributes: Readonly<Record<string, unknown>>): SuggestedMarks {
  const marks: SuggestedMarks = {};
  for (const mark of FORMATTING) {
    const value = attributes[mark];
    if (value === true || typeof value === "string" && value) marks[mark] = value;
  }
  return marks;
}

function unitTexts(text: Y.Text) {
  const units: (string | null)[] = [];
  for (const item of text.toDelta() as { insert?: unknown }[]) {
    if (typeof item.insert === "string") units.push(...item.insert.split(""));
    else if (item.insert) units.push(null);
  }
  return units;
}

function absolute(access: SuggestingQueueAccess, position: Y.RelativePosition) {
  const value = Y.createAbsolutePositionFromRelativePosition(position, access.document);
  return value && value.type === access.text() ? value.index : null;
}

/**
 * Where a character stands in a block's text counting the characters taken
 * out too: the order of letters taken out next to each other, which all fall
 * back to one offset.
 */
function textOrder(access: SuggestingQueueAccess, position: Y.RelativePosition) {
  const id = position.item;
  if (!id) return null;
  let order = 0;
  for (let item = access.text()._start; item; item = item.right) {
    const { client, clock } = item.id;
    if (client === id.client && clock <= id.clock && id.clock < clock + item.length) return order + id.clock - clock;
    order += item.length;
  }
  return null;
}

const keyOf = (op: { key?: SuggestingKey }) => op.key ? { key: op.key } : {};

/** The characters of a range of a block's text as they are, before a suggestion changes them. */
export function charactersBefore(access: SuggestingQueueAccess, start: number, end: number): CharacterBefore[] {
  const text = access.text(), runs = access.runs(), units = unitTexts(text);
  return Array.from({ length: Math.max(0, end - start) }, (_, offset) => {
    const at = start + offset;
    return {
      start: Y.createRelativePositionFromTypeIndex(text, at, 0),
      end: Y.createRelativePositionFromTypeIndex(text, at + 1, -1),
      text: units[at] ?? null,
      attributes: runs.find(run => run.start <= at && at < run.end)?.attributes ?? {},
    };
  });
}

/** The characters the person selected (their positions), as charactersBefore reads a range. */
export function selectedBefore(access: SuggestingQueueAccess, chars: readonly (SuggestedRange | null)[]): CharacterBefore[] {
  return chars.flatMap(char => {
    const at = char ? absolute(access, char.start) : null;
    return at === null ? [] : charactersBefore(access, at, at + 1);
  });
}

/**
 * What a suggestion did to characters read before it (`before`): those it
 * suggested away or formatted, the person's own suggested ones it took out
 * or formatted as they are, and those they already suggested other formatting
 * for. Characters next to each other doing the same
 * are one op; words a key took out (`key`) keep it.
 */
export function suggestedOps(access: SuggestingQueueAccess, before: readonly CharacterBefore[], marks?: SuggestedMarks, key?: SuggestingKey): SuggestingOp[] {
  const runs = access.runs(), ops: SuggestingOp[] = [], keyed = key ? { key } : {};
  const restyledFrom = (attributes: Readonly<Record<string, unknown>>): SuggestedMarks =>
    Object.fromEntries(Object.entries(marks ?? {}).map(([mark, value]) => {
      const was = attributes[mark];
      return [mark, typeof value === "string" ? (typeof was === "string" ? was : "") : was === true];
    }));
  // Whether the character before was taken out: the next one taken out goes on with its words.
  let goneBefore = false;
  for (const char of before) {
    const from = absolute(access, char.start), to = absolute(access, char.end);
    const was = char.attributes.suggestion;
    const last = ops.at(-1);
    if (from === null || to === null || from >= to) {
      if (was !== "insert" || char.text === null) { goneBefore = false; continue; }
      const marksOf = formattingOf(char.attributes);
      if (goneBefore && last?.type === "gone" && JSON.stringify(last.marks) === JSON.stringify(marksOf)) last.text += char.text;
      else ops.push({ type: "gone", at: char.start, text: char.text, marks: marksOf, ...keyed });
      goneBefore = true;
      continue;
    }
    goneBefore = false;
    const now = runs.find(run => run.start <= from && from < run.end)?.attributes ?? {};
    let op: SuggestingOp | null = null;
    if (!was && (now.suggestion === "delete" || now.suggestion === "format")) {
      op = { type: "marked", range: { start: char.start, end: char.end }, how: now.suggestion,
        ...(now.suggestion === "format" ? { marks } : keyed) };
    } else if (marks && (was === "insert" && now.suggestion === "insert" || was === "format" && now.suggestion !== "delete")) {
      const changed = Object.keys(marks).some(mark => (char.attributes[mark] ?? false) !== (now[mark] ?? false));
      if (changed) op = { type: "restyled", range: { start: char.start, end: char.end }, from: restyledFrom(char.attributes), to: marks };
    }
    if (!op) continue;
    // Next to the op before it, of the same kind: one range.
    if (last && last.type === op.type && "range" in last && "range" in op && absolute(access, last.range.end) === from
      && (last.type !== "restyled" || JSON.stringify(last.from) === JSON.stringify((op as typeof last).from))
      && (last.type !== "marked" || last.how === (op as typeof last).how)) last.range = { start: last.range.start, end: op.range.end };
    else ops.push(op);
  }
  return ops;
}

/**
 * Takes ops back through the suggestion route, in the order given, and
 * answers with the ops that make them again — null when one could not be
 * taken back (the text changed under it), the steps before it taken back.
 * The caret goes where the last op given leaves it.
 */
export async function replaySuggesting(access: SuggestingQueueAccess, ops: readonly SuggestingOp[]) {
  const made: SuggestingOp[] = [];
  let caret: number | null = null;
  const span = (range: SuggestedRange) => {
    const start = absolute(access, range.start), end = absolute(access, range.end);
    return start !== null && end !== null && start < end ? { start, end } : null;
  };
  // Letters this replay put back, with where they were taken out.
  const putBack: { from: Y.RelativePosition; chars: SuggestedRange[] }[] = [];
  // Where letters taken out go back in. Letters taken out next to each other
  // all fall back to one offset, and new letters go in after what was taken
  // out there, before letters already put back: so those this replay put
  // back that stood before these are passed first, in whichever order the
  // replay takes them (⌘⇧Z of typing first to last, ⌘Z of Backspace in a
  // row last to first).
  const backAt = (op: Extract<SuggestingOp, { type: "gone" }>) => {
    const order = textOrder(access, op.at);
    // Each pass moves on past one run put back, so it ends.
    for (let at = op.at; ;) {
      const offset = absolute(access, at);
      const before = order === null || offset === null ? undefined : putBack.find(run =>
        absolute(access, run.chars[0].start) === offset && (textOrder(access, run.from) ?? order) < order);
      if (!before) return at;
      at = before.chars.at(-1)!.end;
    }
  };
  for (const op of ops) {
    switch (op.type) {
      case "own": {
        const ranges = op.chars.map(span).filter((range): range is { start: number; end: number } => !!range);
        if (!ranges.length) return { made: null, caret };
        caret = ranges[0].start;
        // From the end, so the ranges before keep their offsets.
        for (const range of [...ranges].reverse()) await access.deleteRange(range.start, range.end);
        made.push({ type: "gone", at: op.chars[0].start, text: op.text, marks: op.marks, ...keyOf(op) });
        break;
      }
      case "gone": {
        const chars = await access.insert(op.text, backAt(op), op.marks);
        if (!chars.length) return { made: null, caret };
        putBack.push({ from: op.at, chars });
        // Typed again or put back after Backspace, the caret is after the letters; put back after Delete, before them.
        caret = absolute(access, op.key === "delete" ? chars[0].start : chars.at(-1)!.end);
        made.push({ type: "own", chars, text: op.text, marks: op.marks, ...keyOf(op) });
        break;
      }
      case "marked":
      case "unmarked": {
        const range = span(op.range);
        if (!range) return { made: null, caret };
        // Words a key suggested away: taken back, the caret is where the key found it; suggested away again, where it left it.
        caret = op.how === "delete" && op.key === (op.type === "marked" ? "backspace" : "delete") ? range.end : range.start;
        if (op.type === "marked") await access.send({ kind: "withdraw", offset: range.start, length: range.end - range.start });
        else if (op.how === "delete") await access.deleteRange(range.start, range.end);
        else await access.send({ kind: "format", offset: range.start, length: range.end - range.start, marks: op.marks ?? {} });
        made.push({ ...op, type: op.type === "marked" ? "unmarked" : "marked" });
        break;
      }
      case "block":
      case "noblock": {
        // Taken back, the line goes; made again, a new line is suggested after the block's words.
        if (op.type === "block") {
          await access.suggest({ kind: "withdraw", offset: 0, newBlockId: op.blockId });
          access.graphChanged();
          caret = access.text().length;
          made.push({ ...op, type: "noblock" });
        } else {
          const blockId = newId();
          await access.suggest({ kind: "block", offset: access.text().length, newBlockId: blockId, blockType: op.blockType,
            ...(op.firstChild ? { firstChild: true } : {}), ...(op.picked ? { picked: true } : {}) });
          access.blockMade(blockId);
          made.push({ ...op, type: "block", blockId });
        }
        break;
      }
      case "thread": {
        // Rejected, it is not made again: the steps before it can still be taken back.
        if (!await access.takeBack(op.id)) return { made: null, caret };
        access.graphChanged();
        break;
      }
      case "turned": {
        await access.suggest({ kind: "turn", offset: 0, blockType: op.from, stay: true });
        access.blockMade("");
        made.push({ type: "turned", from: op.to, to: op.from });
        break;
      }
      case "restyled": {
        const range = span(op.range);
        if (!range) return { made: null, caret };
        caret = range.start;
        await access.send({ kind: "format", offset: range.start, length: range.end - range.start, marks: op.from });
        made.push({ type: "restyled", range: op.range, from: op.to, to: op.from });
        break;
      }
    }
  }
  return { made, caret };
}
