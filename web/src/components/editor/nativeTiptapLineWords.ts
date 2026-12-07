import { Fragment, type Node } from "@tiptap/pm/model";
import type { Transaction } from "@tiptap/pm/state";
import { Mapping, ReplaceStep, StepMap } from "@tiptap/pm/transform";

/** A line's text as the page holds it (`line`, its words starting at `at`) and the words it is to show. */
export type LineShown = { at: number; line: Node; words: Fragment };

// What changes in a line: what stands from `from` to `to` goes, `content` comes in its place.
type LineWords = { from: number; to: number; content: Fragment };

// From this many lines written at once, they go in as a few steps rather than one each.
const LINES_ONE_BY_ONE = 64;

// Only the words that differ are written, so the places around them keep where they are.
function changeOf({ at, line, words }: LineShown): LineWords | null {
  const start = line.content.findDiffStart(words);
  if (start === null) return null;
  const end = line.content.findDiffEnd(words)!;
  const overlap = start - Math.min(end.a, end.b);
  if (overlap > 0) { end.a += overlap; end.b += overlap; }
  return { from: at + start, to: at + end.a, content: words.cut(start, end.b) };
}

/**
 * Writes lines' new words into the page, as someone else's change or the
 * page's own words read after its lines were drawn bring them. A few go in
 * one step each. Many go in as one step for the lines before the selection's,
 * one for its lines and one for those after: written a step each, every step
 * made the page again and every plugin mapped its places through all the
 * steps before it — the words of a 30,000-line page, read once its lines were
 * drawn (a copy or a row page opened), were 30,000 steps, one task of 23 s
 * that grew to 4.4 GB and ended the tab (2026-12-06). A step takes the places
 * inside it to its edges, so the caret's line keeps a step of its own and
 * what is held in it (a menu's typed words, a link being edited) keeps its
 * place; a block chosen keeps being chosen.
 */
export function writeLineWords(tr: Transaction, lines: readonly LineShown[]) {
  const ascending = lines.map(changeOf).filter((line): line is LineWords => line !== null).sort((a, b) => a.from - b.from);
  if (ascending.length >= LINES_ONE_BY_ONE && writeAtOnce(tr, ascending)) return;
  for (let index = ascending.length - 1; index >= 0; index--) {
    const line = ascending[index];
    tr.replaceWith(line.from, line.to, line.content);
  }
}

// The page with the lines' new words, made in one walk; null when a line can't take its words as they are.
function withLineWords(doc: Node, lines: readonly LineWords[]): Node | null {
  let next = 0;
  const walk = (node: Node, start: number): Node | null => {
    const children: Node[] = [];
    let changed = false, failed = false;
    node.forEach((child, offset) => {
      const from = start + offset, end = from + child.nodeSize;
      if (failed || next >= lines.length || lines[next].from >= end) { children.push(child); return; }
      let made: Node | null = null;
      if (child.isTextblock) {
        const mine: LineWords[] = [];
        while (next < lines.length && lines[next].from >= from + 1 && lines[next].to <= end - 1) mine.push(lines[next++]);
        let content = child.content;
        for (let index = mine.length - 1; index >= 0; index--) {
          const line = mine[index];
          content = content.cut(0, line.from - from - 1).append(line.content).append(content.cut(line.to - from - 1));
        }
        if (mine.length && child.type.validContent(content)) made = child.copy(content);
      } else made = walk(child, from + 1);
      if (!made) { failed = true; return; }
      children.push(made);
      changed = true;
    });
    if (failed) return null;
    return changed ? node.copy(Fragment.fromArray(children)) : node;
  };
  const made = walk(doc, 0);
  return made && next === lines.length ? made : null;
}

function writeAtOnce(tr: Transaction, lines: readonly LineWords[]) {
  const made = withLineWords(tr.doc, lines);
  if (!made) return false;
  const selection = tr.selection, { $from, $to } = selection;
  // The lines before the selection's, those it is in (whole, or the block chosen) and those after, in that order.
  const lo = $from.parent.isTextblock ? $from.start() : selection.from, hi = $to.parent.isTextblock ? $to.end() : selection.to;
  const runs: LineWords[][] = [[], [], []];
  for (const line of lines) runs[line.to < lo ? 0 : line.from > hi ? 2 : 1].push(line);
  const shift = (run: readonly LineWords[]) => run.reduce((sum, line) => sum + line.content.size - (line.to - line.from), 0);
  const steps: Array<{ run: readonly LineWords[]; step: ReplaceStep }> = [];
  let before = 0;
  for (const run of runs) {
    if (!run.length) continue;
    const from = run[0].from, to = run[run.length - 1].to, grown = shift(run);
    steps.push({ run, step: new ReplaceStep(from, to, made.slice(from + before, to + before + grown)) });
    before += grown;
  }
  // Last first: an earlier step's places stand till it goes in. One the page refuses goes in a line at a time.
  for (let index = steps.length - 1; index >= 0; index--) {
    const { run, step } = steps[index];
    if (!tr.maybeStep(step).failed) continue;
    for (let line = run.length - 1; line >= 0; line--) tr.replaceWith(run[line].from, run[line].to, run[line].content);
  }
  // A selection over lines that changed goes where each line's words put it.
  const exact = new Mapping([new StepMap(lines.flatMap(line => [line.from, line.to - line.from, line.content.size]))]);
  const placed = selection.map(tr.doc, exact);
  if (!placed.eq(tr.selection)) tr.setSelection(placed);
  return true;
}
