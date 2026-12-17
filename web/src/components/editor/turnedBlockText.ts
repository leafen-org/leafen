import type * as Y from "yjs";
import { graphTextBlockTypes, type ContentGraph, type GraphBlock, type GraphBlockType, type GraphOperation } from "@/contentGraph";
import { yTextToRichText } from "@/lib/collaborationCrdtCodec";
import type { TextSpan } from "@/lib/types";
import { editorBlockById } from "./editorBlockIndex";
import { subPagesTurnedBack, turnedPageTitles } from "./turnedPageOperations";

const LINE_TYPES = new Set<string>(graphTextBlockTypes);

/** How a change of type reads a block's words: its line's text, and the document holding its pieces. */
export type TurnReader = { line: (block: GraphBlock) => string; document: Y.Doc | null };

/**
 * A line's words as a formula: each piece as plain text, its marks and link
 * dropped, an inline equation its TeX, a date its day as a date is written
 * (2026-12-13, a range "2026-12-13 → 2026-12-14"), a page its name, the
 * lines between kept.
 */
function formulaOfPieces(pieces: readonly TextSpan[]) {
  return pieces.map((piece) => piece.mention === "date" && piece.date
    ? `${piece.date}${piece.dateEnd ? ` → ${piece.dateEnd}` : ""}`
    : piece.equation ?? piece.text).join("");
}

function lineFormula(block: GraphBlock, reader: TurnReader) {
  const pieces = reader.document ? yTextToRichText(reader.document.getText(`block:${block.id}`)) : undefined;
  return pieces ? formulaOfPieces(pieces) : reader.line(block);
}

/**
 * A block's words as another type takes them: an equation's are its formula,
 * or, with none, the words its line still holds (one turned into an equation
 * before its words became the formula), as the page's API reads it.
 */
export function turnedWords(block: GraphBlock, line: (block: GraphBlock) => string) {
  return (block.type === "equation" ? String(block.content.expression ?? "") : "") || line(block);
}

/**
 * A change of block types as the page draws and sends it, with the words
 * each block takes into its new type that its structure doesn't carry: a
 * page's title (turnedPageTitles), and a line turned into an equation keeping
 * its words as the formula. An equation turned into anything else leaves its
 * formula.
 */
export function turnedTextChange(
  graph: ContentGraph, change: { graph: ContentGraph; operations: GraphOperation[] }, type: GraphBlockType, reader: TurnReader,
  omit?: string,
) {
  const turned = new Map<string, GraphBlock>();
  const operations = turnedPageTitles(graph, change.operations, type, (block) => turnedWords(block, reader.line), omit).map((operation) => {
    if (operation.kind !== "upsertBlock") return operation;
    const source = editorBlockById(graph, operation.block.id);
    if (!source || (source.type === "equation") === (type === "equation")) return operation;
    const { expression: _expression, ...content } = operation.block.content;
    const block = { ...operation.block, content: type === "equation" && LINE_TYPES.has(source.type)
      ? { ...content, expression: lineFormula(source, reader) } : content };
    turned.set(block.id, block);
    return { ...operation, block };
  });
  if (!turned.size) return { graph: change.graph, operations };
  return {
    graph: { ...change.graph, blocks: change.graph.blocks.map((block) => {
      const now = turned.get(block.id);
      return now ? { ...block, content: now.content } : block;
    }) },
    operations,
  };
}

/**
 * The line texts a change of type writes once it is made: a sub-page turned
 * back into a line reads as its page's title, an equation turned into a line
 * reads as its formula, and a line turned into an equation lets its text go,
 * so no copy of its old words stays behind the formula.
 */
export function textsAfterTurn(
  graph: ContentGraph, blockIds: readonly string[], type: GraphBlockType, reader: TurnReader,
  pages?: readonly { id: string; title?: string }[],
) {
  const texts = type === "child_page" ? [] : subPagesTurnedBack(graph, blockIds, pages)
    .map(({ id, title }) => ({ id, text: title.trim() })).filter(({ text }) => text);
  for (const id of blockIds) {
    const source = editorBlockById(graph, id);
    if (!source || (source.type === "equation") === (type === "equation")) continue;
    if (type === "equation" && LINE_TYPES.has(source.type) && reader.line(source)) texts.push({ id, text: "" });
    else if (source.type === "equation" && LINE_TYPES.has(type)) texts.push({ id, text: turnedWords(source, reader.line) });
  }
  return texts;
}
