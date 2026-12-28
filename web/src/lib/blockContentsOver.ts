import type { ContentGraph, GraphOperation } from "@/contentGraph";
import { applyEditorContentDelta, editorContentEqual } from "@/components/editor/editorContentDelta";
import { sourceWordsOver } from "@/lib/sourceWordsOver";
import { mergeTitleValues, sameTitle } from "@/lib/titleMerge";
import type { TextSpan } from "@/lib/types";

// A block's caption, size or cells written here from what this screen last
// read of it, and refused as changed elsewhere since: what was written goes
// over the block as it stands now, as a later change does. Refused alone it
// was gone — an Undo that brought words back, or the words themselves, taken
// off the screen as the page was read again.

const spansOf = (value: unknown): TextSpan[] | null => value === undefined || value === null ? []
  : Array.isArray(value) && value.every((span) => typeof span?.text === "string") ? value as TextSpan[] : null;
const words = (spans: readonly TextSpan[]) => spans.map(({ text }) => text).join("");

/**
 * Words two wrote over each other's, neither lost: put together by the one
 * rule every typed title and cell goes by (titleMerge.ts). A mention goes back
 * as it was read, what its reader's screen says of it too.
 */
function bothWords(base: TextSpan[], mine: TextSpan[], theirs: TextSpan[]): TextSpan[] {
  const valueOf = (spans: TextSpan[]) => ({ title: words(spans), spans });
  const { title, spans } = mergeTitleValues(valueOf(base), valueOf(mine), valueOf(theirs), true);
  if (!spans) return title ? [{ text: title }] : [];
  const read = [...mine, ...theirs];
  return spans.map((span) => read.find((one) => one.text === span.text && sameTitle(valueOf([one]), valueOf([span]))) ?? span);
}

/** A text field written over another's: both one's words where both wrote in it, else `over`, the one's change put on the other's; written alike, once. */
function textOver(over: unknown, base: unknown, mine: unknown, theirs: unknown) {
  if (editorContentEqual(mine, theirs)) return mine;
  const spans = [base, mine, theirs].map(spansOf);
  if (spans.some((one) => one === null)) return over;
  const [was, here, there] = spans as TextSpan[][];
  return !words(there) || [words(was), words(here)].includes(words(there)) || words(here) === words(was) ? over : bothWords(was, here, there);
}

const linkedName = ({ linkedTitle, linkedTitleSpans }: Record<string, unknown>) => ({ title: typeof linkedTitle === "string" ? linkedTitle : "", spans: spansOf(linkedTitleSpans) ?? [] });

/** What a write changed of a block's content between `base` and `next`, over the content as it stands `now`. */
export function blockContentOver(base: Record<string, unknown>, next: Record<string, unknown>, now: Record<string, unknown>) {
  const content = applyEditorContentDelta(now, base, next);
  if ("caption" in content && !editorContentEqual(base.caption, next.caption)) content.caption = textOver(content.caption, base.caption, next.caption, now.caption);
  // A database's name kept on its block: one of several sources', a linked one's own.
  if (!editorContentEqual(base.pageTitleSpans, next.pageTitleSpans)) content.pageTitleSpans = textOver(content.pageTitleSpans, base.pageTitleSpans, next.pageTitleSpans, now.pageTitleSpans);
  const [named, mineNamed, theirsNamed] = [base, next, now].map(linkedName);
  if (!sameTitle(named, mineNamed) && !sameTitle(named, theirsNamed) && theirsNamed.title) {
    const { title, spans } = mergeTitleValues(named, mineNamed, theirsNamed, true);
    content.linkedTitle = title;
    if (spans) content.linkedTitleSpans = spans; else delete content.linkedTitleSpans;
  }
  const { cells } = content, was = base.cells, mine = next.cells, theirs = now.cells;
  if (Array.isArray(cells) && Array.isArray(was) && Array.isArray(mine) && Array.isArray(theirs)
    && [was, mine, theirs].every((row) => row.length === cells.length)) {
    content.cells = cells.map((cell, at) => editorContentEqual(was[at], mine[at]) ? cell : textOver(cell, was[at], mine[at], theirs[at]));
  }
  return content;
}

/** Whether a write changed cells of a row a column came to or went from elsewhere since, where the server, which knows it by the cells beside it, found no one place for them. */
function cellsWithoutPlace(base: Record<string, unknown>, next: Record<string, unknown>, now: Record<string, unknown>) {
  return Array.isArray(base.cells) && Array.isArray(now.cells) && base.cells.length !== now.cells.length && !editorContentEqual(base.cells, next.cells);
}

/**
 * A change with each block's content, and each database's name and
 * description, it wrote over what the page holds of it now; null where one of
 * them is gone, or another kind of block, or a cell's column is.
 */
export function blockContentsOver(operations: readonly GraphOperation[], page: Pick<ContentGraph, "blocks" | "dataSources">): GraphOperation[] | null {
  const held = new Map(page.blocks.map((block) => [block.id, block])), over: GraphOperation[] = [];
  for (const operation of operations) {
    if (operation.kind === "upsertDataSource" && operation.dataSource.base) {
      const source = page.dataSources.find(({ id }) => id === operation.dataSource.id);
      if (!source) return null;
      over.push({ kind: "upsertDataSource", dataSource: sourceWordsOver(operation.dataSource, source) });
      continue;
    }
    if (operation.kind !== "upsertBlock" || !operation.block.baseContent) { over.push(operation); continue; }
    const { block } = operation, now = held.get(block.id);
    if (!now || now.type !== block.type || cellsWithoutPlace(block.baseContent!, block.content, now.content)) return null;
    over.push({ kind: "upsertBlock", block: { ...block, content: blockContentOver(block.baseContent!, block.content, now.content), baseContent: now.content } });
  }
  return over;
}
