import * as Y from "yjs";
import { graphTextBlockTypes, type ContentGraph, type GraphOperation } from "@/contentGraph";
import { BLOCK_TEXT_ROOT_PREFIX, refusedWordsOrigin, writesTypedOver, type blockTextUndoManager } from "@/lib/blockTextEditing";
import type { BlockChangeWords } from "@/lib/blockChangesRefused";
import { blocksById } from "./blockOccurrences";
import { editorDescendantIds } from "./editorBlockIndex";
import { withoutRefusedEdits, type EditorHistory } from "./editorHistoryModel";
import { isPageBlock } from "./pageBlock";
import type { TextStackItem, UndoStep } from "./undoSteps";

/** The words a change of blocks took from lines or put in them, and the step it is, or is a part of. */
type Change<Selection> = {
  step: UndoStep<Selection>;
  /** How often the step had been taken back or done again when it was made. */
  turn: number;
  texts: TextStackItem[];
  /** The blocks it changed, and those of them refused so far. */
  ids: Set<string>;
  refused: Set<string>;
  /** The page as it was before it. */
  before: ContentGraph;
  /** Those it takes away, and where those it makes go. */
  taken: string[];
  made: Map<string, { parentId: string | null; afterId?: string | null }>;
  words: BlockChangeWords | null;
};

type RefusedBlockStepsInput<Selection> = {
  document: Y.Doc;
  undo: UndoStep<Selection>[];
  redo: UndoStep<Selection>[];
  textUndo: ReturnType<typeof blockTextUndoManager>;
  history(): EditorHistory;
  remember(history: EditorHistory): void;
};

const changedBlock = (operation: GraphOperation) => operation.kind === "upsertBlock" ? operation.block.id
  : operation.kind === "moveBlock" ? operation.move.blockId : operation.kind === "deleteBlock" ? operation.deletion.blockId : null;
const changedBlocks = (operations: readonly GraphOperation[]) => operations.flatMap((operation) => changedBlock(operation) ?? []);
const takenBlocks = (operations: readonly GraphOperation[]) => operations.flatMap((operation) => operation.kind === "deleteBlock" ? [operation.deletion.blockId] : []);

/**
 * Takes back what one change wrote in the page's words, whatever was written
 * since, here or by others: the letters it took come back where they were,
 * those it put in go. `blockIds`, only in these blocks' words.
 */
function takeBackWords(document: Y.Doc, texts: readonly TextStackItem[], blockIds?: Iterable<string>) {
  const scope = blockIds ? [...blockIds].map((id) => document.getText(BLOCK_TEXT_ROOT_PREFIX + id)) : document;
  if (!texts.length || Array.isArray(scope) && !scope.length) return;
  const one = new Y.UndoManager(scope, { trackedOrigins: new Set() });
  try {
    document.transact(() => {
      for (const item of [...texts].reverse()) { one.undoStack.push(item); one.undo(); }
    }, refusedWordsOrigin);
  } finally { one.destroy(); }
}

type Ranges = TextStackItem["insertions"];

/** `ranges` without what `gone` holds. */
function rangesWithout(ranges: Ranges, gone: Ranges): Ranges {
  const left: Ranges = Y.createDeleteSet();
  for (const [client, runs] of ranges.clients) {
    const out = gone.clients.get(client);
    const kept = out ? runs.flatMap(({ clock, len }) => {
      let parts = [{ clock, len }];
      for (const hole of out) parts = parts.flatMap((part) => {
        const from = Math.max(part.clock, hole.clock), to = Math.min(part.clock + part.len, hole.clock + hole.len);
        return from >= to ? [part] : [{ clock: part.clock, len: from - part.clock }, { clock: to, len: part.clock + part.len - to }].filter((one) => one.len > 0);
      });
      return parts;
    }) : runs;
    if (kept.length) left.clients.set(client, kept);
  }
  return left;
}

/**
 * What was typed in a line the refused change was to make goes on at the end
 * of the line it came after, as the page stops showing that line, which was
 * never there.
 */
function wordsLeftGoOn<Selection>(document: Y.Doc, { before, made }: Change<Selection>) {
  const stood = blocksById(before.blocks), textOf = (id: string) => document.getText(BLOCK_TEXT_ROOT_PREFIX + id);
  const holds = (id: string) => graphTextBlockTypes.includes(stood.get(id)?.type as never);
  document.transact(() => {
    for (const [id, place] of made) {
      const left = stood.has(id) ? null : textOf(id);
      if (!left?.length) continue;
      let to = place.afterId ?? place.parentId;
      for (let turn = made.size; to && !holds(to) && turn; turn -= 1) to = made.get(to)?.afterId ?? made.get(to)?.parentId ?? null;
      if (!to || !holds(to)) continue;
      textOf(to).applyDelta([{ retain: textOf(to).length }, ...left.toDelta()]);
      left.delete(0, left.length);
    }
  }, refusedWordsOrigin);
}

/**
 * A change of a page's blocks goes to the server as a request, and what it
 * wrote in their words through the page's document. The request refused — a
 * page among the lines the person may not edit, the page locked or closed to
 * them meanwhile — the blocks came back as the page was read again, but not
 * their words: lines chosen and deleted around such a page stood empty, for
 * everyone on the page, and what Enter took to a line that was never made was
 * nowhere. So the words a step's change of blocks wrote are kept beside it
 * till it is answered, and refused, they are taken back with it: that
 * change's alone, so what was typed meanwhile stays, and so does a letter
 * typed over the chosen lines (writesTypedOver). The step leaves the page's
 * history then, all but what else is in it.
 */
export function refusedBlockSteps<Selection>({ document, undo, redo, textUndo, history, remember }: RefusedBlockStepsInput<Selection>) {
  const turns = new WeakMap<UndoStep<Selection>, number>();
  const turnOf = (step: UndoStep<Selection>) => turns.get(step) ?? 0;
  let writing: Change<Selection> | null = null;
  // Refused ones whose lines the page still shows, till it is read again.
  const leaving = new Set<Change<Selection>>();

  function leavesHistory({ step, texts, ids }: Change<Selection>) {
    const steps = [undo, redo].find((stack) => stack.includes(step));
    if (!steps) return;
    const at = steps.indexOf(step), items = steps === undo ? textUndo.undoStack : textUndo.redoStack;
    if (step.graph) {
      const before = history(), side = steps === undo ? "past" : "future";
      const next = withoutRefusedEdits(before, side, steps.slice(at + 1).filter(({ graph }) => graph).length, ids);
      step.graph = next[side].length === before[side].length;
      remember(next);
    }
    for (const item of texts) {
      const index = items.indexOf(item);
      if (index >= 0) items.splice(index, 1);
    }
    step.texts = step.texts.filter((item) => !texts.includes(item));
    if (!step.graph && !step.texts.length && !step.commandId && !step.commandStep && !step.metadataStep) steps.splice(at, 1);
  }

  function refused(change: Change<Selection>, operations: readonly GraphOperation[], elsewhere = false) {
    if (document.isDestroyed) return false;
    // Taken back or done again since, its words are as that left them.
    if (turnOf(change.step) !== change.turn) return true;
    for (const id of changedBlocks(operations)) if (change.ids.has(id)) change.refused.add(id);
    if (change.refused.size === change.ids.size) {
      if (!elsewhere) {
        takeBackWords(document, change.texts);
        // What it put in is gone for good: a step that took some of it away — the next line chosen and deleted with it, an
        // Enter within it — brings the rest back, not that.
        for (const { insertions } of change.texts) for (const item of [...textUndo.undoStack, ...textUndo.redoStack]) {
          if (!change.texts.includes(item)) item.deletions = rangesWithout(item.deletions, insertions);
        }
        if (change.made.size) leaving.add(change);
      }
      leavesHistory(change);
      return true;
    }
    // A part of a big one alone: the lines it was to take keep their words.
    const lines = takenBlocks(operations).filter((id) => change.ids.has(id));
    if (lines.length) takeBackWords(document, change.texts, editorDescendantIds(change.before, lines));
    return true;
  }

  // Worked out in a copy of the page's document: what takes the change's words back, as it would be written after them.
  // Of a change that takes a page among its blocks elsewhere, or to the trash: one the person may not edit is refused.
  function wordsBack({ before, ids, taken, texts }: Change<Selection>) {
    if (!texts.length || document.isDestroyed) return null;
    const blocks = blocksById(before.blocks);
    if (![...ids, ...editorDescendantIds(before, taken)].some((id) => isPageBlock(blocks.get(id)))) return null;
    const copy = new Y.Doc({ gc: false }), back: Uint8Array[] = [];
    try {
      Y.applyUpdate(copy, Y.encodeStateAsUpdate(document));
      copy.on("update", (update: Uint8Array) => { back.push(update); });
      takeBackWords(copy, texts);
      return back.length ? Y.mergeUpdates(back) : null;
    } finally { copy.destroy(); }
  }

  const changeOf = (step: UndoStep<Selection>, before: ContentGraph, texts: TextStackItem[] = []): Change<Selection> =>
    ({ step, turn: turnOf(step), texts, ids: new Set(), refused: new Set(), before, taken: [], made: new Map(), words: null });

  // One for the change, however many times it went about its blocks.
  function changes(change: Change<Selection>, operations: readonly GraphOperation[]): BlockChangeWords {
    for (const id of changedBlocks(operations)) change.ids.add(id);
    change.taken.push(...takenBlocks(operations));
    for (const operation of operations) if (operation.kind === "upsertBlock") change.made.set(operation.block.id, operation.block);
    return change.words ??= { refused: (some, elsewhere) => refused(change, some, elsewhere), wordsBack: () => wordsBack(change) };
  }

  return {
    /** The page is drawn anew. */
    drawn({ blocks }: ContentGraph) {
      if (!leaving.size) return;
      const shown = blocksById(blocks);
      for (const change of leaving) if (![...change.made.keys()].some((id) => shown.has(id) && !blocksById(change.before.blocks).has(id))) {
        leaving.delete(change);
        wordsLeftGoOn(document, change);
      }
    },
    /** What a step writes from here on, till `written`, is one change's. */
    write(step: UndoStep<Selection>, before: ContentGraph) { writing = changeOf(step, before); },
    written() { writing = null; },
    /** Words the step being made wrote. */
    wrote(item: TextStackItem) { if (!writesTypedOver(document)) writing?.texts.push(item); },
    /** The step being made changed these blocks. */
    changed(operations: readonly GraphOperation[]): BlockChangeWords | undefined {
      return writing ? changes(writing, operations) : undefined;
    },
    /** A step taken back or done again, its words written already, changes these blocks. */
    stepped(step: UndoStep<Selection>, before: ContentGraph, operations: readonly GraphOperation[]): BlockChangeWords {
      turns.set(step, turnOf(step) + 1);
      return changes(changeOf(step, before, [...step.texts]), operations);
    },
  };
}
