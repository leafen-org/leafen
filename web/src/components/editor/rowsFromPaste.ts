import { graphTextBlockTypes } from "@/contentGraph";
import type { RowPutIn } from "@/lib/nativeTableRowsPasted";
import { knownPageName } from "@/lib/pageNames";
import { spansToPlainText, type TextSpan } from "@/lib/types";
import { storedBlockIcon } from "./blockIconModel";
import { pastedBlockTextSpans } from "./editorInputModel";
import type { PastedBlock } from "./markdownPaste";
import { copiedPagesAlone, CUT_PAGE } from "./serverPastedBlocks";

// What a paste on a database's own page gives as its rows (databasePagePaste.ts):
// a row for each of its blocks, in their order. A page or another database's
// item copied or cut is its own row; a line gives its words as the name and
// what it holds as the body, as a line moved into a database does
// (blockMoveIntoDatabase.ts), and any other block, a picture say, is the body
// of a row with no name. A line with no words that holds nothing, and a
// divider, give none.

const WORDS = new Set<string>(graphTextBlockTypes);
const DATABASES = new Set(["inline_database", "child_database"]);

/** Whether a page is a full-page database, which no database takes. */
type IsDatabase = (pageId: string) => boolean;

function pageOf(block: PastedBlock) {
  const cut = (block.content as Record<string, unknown> | undefined)?.[CUT_PAGE];
  if (block.type !== "child_page") return null;
  return typeof cut === "string" ? { kind: "cut" as const, pageId: cut } : { kind: "copy" as const, pageId: copiedPagesAlone([{ ...block, children: [] }])?.[0] ?? "" };
}

const holdsDatabase = (block: PastedBlock, isDatabase: IsDatabase): boolean => DATABASES.has(block.type) || isDatabase(pageOf(block)?.pageId ?? "")
  || Boolean(block.children?.some((child) => holdsDatabase(child, isDatabase)));

/** A line's words as a name, on one line. */
function nameOf(block: PastedBlock): TextSpan[] {
  return (pastedBlockTextSpans(block) ?? []).map((span) => ({ ...span, text: span.text.replace(/\s*\n\s*/gu, " ") }));
}

function rowOf(block: PastedBlock): RowPutIn | null {
  const page = pageOf(block);
  if (page?.pageId) return { ...page, title: block.plainText || knownPageName(page.pageId)?.title || "" };
  if (block.type === "divider") return null;
  if (!WORDS.has(block.type)) return { kind: "line", name: [], body: [block] };
  const name = nameOf(block), content = (block.content ?? {}) as Record<string, unknown>;
  if (!spansToPlainText(name).trim() && !block.children?.length) return null;
  const icon = block.type === "callout" ? storedBlockIcon({ content }) : null;
  return { kind: "line", name, body: block.children ?? [],
    ...(block.type === "to_do" ? { checked: content.checked === true } : {}),
    ...(icon ? { icon } : {}) };
}

/** The rows pasted blocks give, or null where a database takes none of them: a database is among them, at the top or inside one. */
export function rowsFromPaste(blocks: readonly PastedBlock[], isDatabase: IsDatabase): RowPutIn[] | null {
  if (blocks.some((block) => holdsDatabase(block, isDatabase))) return null;
  const rows = blocks.flatMap((block) => rowOf(block) ?? []);
  return rows.length ? rows : null;
}
