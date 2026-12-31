import type { ContentGraph, GraphOperation } from "@/contentGraph";
import { applyEditorContentDelta, editorContentEqual } from "@/components/editor/editorContentDelta";
import { propertyHoldsWords, propertyOver } from "@/lib/propertyBase";
import { settingsTogether, spansOf, spansTogether, spansWords as words, type HoldsWords } from "@/lib/settingsTogether";
import { sourceWordsOver } from "@/lib/sourceWordsOver";
import { mergeTitleValues, sameTitle } from "@/lib/titleMerge";
import type { TextSpan } from "@/lib/types";
import { wordsTogether } from "../../../shared-web/src/writtenTogether";

// A block's caption, size or cells written here from what this screen last
// read of it, and refused as changed elsewhere since: what was written goes
// over the block as it stands now, as a later change does. Refused alone it
// was gone — an Undo that brought words back, or the words themselves, taken
// off the screen as the page was read again.

/** A text field written over another's: both one's words where both wrote in it, else `over`, the one's change put on the other's; written alike, once. */
function textOver(over: unknown, base: unknown, mine: unknown, theirs: unknown) {
  if (editorContentEqual(mine, theirs)) return mine;
  const spans = [base, mine, theirs].map(spansOf);
  if (spans.some((one) => one === null)) return over;
  const [was, here, there] = spans as TextSpan[][];
  return !words(there) || [words(was), words(here)].includes(words(there)) || words(here) === words(was) ? over : spansTogether(was, here, there);
}

const linkedName = ({ linkedTitle, linkedTitleSpans }: Record<string, unknown>) => ({ title: typeof linkedTitle === "string" ? linkedTitle : "", spans: spansOf(linkedTitleSpans) ?? [] });

/** A button's name and its steps, both ones' where both changed them; the steps' document names the button as it shows. */
function buttonOver(content: Record<string, unknown>, base: Record<string, unknown>, next: Record<string, unknown>, now: Record<string, unknown>,
  holdsWords: HoldsWords) {
  const named = [base.label ?? "", next.label, now.label ?? ""];
  if (named.every((name) => typeof name === "string") && next.label !== named[0]) content.label = wordsTogether(...named as [string, string, string]);
  const { buttonActionDocument: steps } = next;
  if (editorContentEqual(base.buttonActionDocument, steps) || !steps || !now.buttonActionDocument) return;
  const both = settingsTogether(base.buttonActionDocument, steps as Record<string, unknown>, now.buttonActionDocument, { words: true, holdsWords });
  content.buttonActionDocument = typeof content.label === "string" ? { ...both, label: content.label.trim() } : both;
}

/** What a write changed of a block's content between `base` and `next`, over the content as it stands `now`; a button's (`button`) by its steps too. */
export function blockContentOver(base: Record<string, unknown>, next: Record<string, unknown>, now: Record<string, unknown>, button?: { holdsWords: HoldsWords }) {
  const content = applyEditorContentDelta(now, base, next);
  if (button) buttonOver(content, base, next, now, button.holdsWords);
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
 * A change with each block's content, each database's name and description,
 * and each property it wrote over what the page holds of it now; null where
 * one of them is gone, or another kind of block, or a cell's column is.
 */
export function blockContentsOver(operations: readonly GraphOperation[],
  page: Pick<ContentGraph, "blocks" | "dataSources" | "properties">): GraphOperation[] | null {
  const held = new Map(page.blocks.map((block) => [block.id, block])), over: GraphOperation[] = [];
  for (const operation of operations) {
    if (operation.kind === "upsertDataSource" && operation.dataSource.base) {
      const source = page.dataSources.find(({ id }) => id === operation.dataSource.id);
      if (!source) return null;
      over.push({ kind: "upsertDataSource", dataSource: sourceWordsOver(operation.dataSource, source) });
      continue;
    }
    if (operation.kind === "upsertProperty" && operation.property.base) {
      const property = page.properties.find(({ id }) => id === operation.property.id);
      over.push(property ? { kind: "upsertProperty", property: propertyOver(operation.property, property, page.properties) } : operation);
      continue;
    }
    if (operation.kind !== "upsertBlock" || !operation.block.baseContent) { over.push(operation); continue; }
    const { block } = operation, now = held.get(block.id);
    if (!now || now.type !== block.type || cellsWithoutPlace(block.baseContent!, block.content, now.content)) return null;
    const button = block.type === "button" ? { holdsWords: propertyHoldsWords(page.properties) } : undefined;
    over.push({ kind: "upsertBlock", block: { ...block, content: blockContentOver(block.baseContent!, block.content, now.content, button), baseContent: now.content } });
  }
  return over;
}
