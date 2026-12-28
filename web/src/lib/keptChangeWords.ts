import type * as Y from "yjs";
import type { GraphBlock, GraphOperation } from "@/contentGraph";
import { BLOCK_TEXT_ROOT_PREFIX } from "./blockTextEditing";
import type { NativeFormSave } from "./formSaveEntry";
import { quoteTsv } from "@/components/database/tableClipboardModel";

/** What a form says, a line each: its title, its questions and what they say under them, in order, its button and its thanks. */
function formWords({ form: { title, description, questions, submit } }: NativeFormSave): string {
  return [title, description, ...questions.flatMap((question) => [question.label, question.description]),
    submit.buttonLabel, submit.confirmationTitle, submit.confirmationBody].filter(Boolean).join("\n");
}

// The values a person types: words, and a number's digits.
const WORDED_VALUES: ReadonlySet<string> = new Set(["title", "rich_text", "url", "email", "phone", "number"]);

/** Marks a form's words among a change's. */
export const FORM_WORDS = "form:";

type WordedValues = Record<string, { type: string; value?: unknown }>;

// The words typed in a row's values, by row and property.
function rowWords(rowId: string, values: WordedValues | undefined, words: Map<string, () => string>) {
  for (const [propertyId, { type, value }] of Object.entries(values ?? {})) {
    if (WORDED_VALUES.has(type) && (typeof value === "string" || typeof value === "number")) words.set(`value:${rowId}:${propertyId}`, () => String(value));
  }
}

const spansText = (spans: unknown) => Array.isArray(spans) ? spans.map((span: { text?: unknown }) => typeof span?.text === "string" ? span.text : "").join("") : "";

// The words typed in a simple table's cells and in a caption, which are the block's own and not the page's text: the
// cells that hold others than its writer read, a line each, all of them in a row the change makes.
function blockFieldWords({ id, type, content, baseContent = type === "table_row" ? {} : undefined }: GraphBlock, words: Map<string, () => string>) {
  if (!baseContent) return;
  const read = Array.isArray(baseContent.cells) ? baseContent.cells.map(spansText) : [], cells = Array.isArray(content.cells) ? content.cells.map(spansText) : [];
  const typed = cells.filter((cell, at) => cell !== read[at]);
  if (typed.some(Boolean)) words.set(`cells:${id}`, () => typed.filter(Boolean).join("\n"));
  const caption = spansText(content.caption);
  if (caption && caption !== spansText(baseContent.caption)) words.set(`caption:${id}`, () => caption);
}

/**
 * The words a change of several rows wrote, a table's: a row a line, its
 * words under each other's, by row. None for a change of one row, or of more
 * than rows.
 */
export function keptRowsWords(written: unknown): Map<string, string> | null {
  const { kind, operations } = (written ?? {}) as { kind?: unknown; operations?: readonly GraphOperation[] };
  if (kind !== "content_graph_mutation" || !Array.isArray(operations) || operations.length < 2) return null;
  const rows = operations.flatMap((operation: GraphOperation) => operation?.kind === "upsertRow" ? [operation.row] : []);
  if (rows.length < operations.length) return null;
  const words = new Map<string, () => string>();
  for (const { id, values } of rows) rowWords(id, values, words);
  const columns = [...new Set(rows.flatMap(({ values }) => Object.keys(values)))].filter((id) => rows.some((row) => words.get(`value:${row.id}:${id}`)?.().trim()));
  return new Map(rows.map(({ id }) => [`row:${id}`, columns.map((column) => quoteTsv(words.get(`value:${id}:${column}`)?.() ?? "")).join("\t")]));
}

/**
 * What a change kept on this device wrote, by what it is, for a person to
 * keep: a title, the text of a block it made or changed (as the page's copy
 * here holds it), its cells' words or its caption, a property's or a view's
 * name, a row's words, a page's text, a form's words as its builder had them.
 */
export function keptChangeWords(written: unknown, document: Y.Doc | null, words: Map<string, () => string>) {
  const value = written && typeof written === "object" ? written as Record<string, unknown> : {};
  const title = ((value.kind === "page_create" ? value.page : value.change) as { title?: unknown } | undefined)?.title;
  if ((value.kind === "page_metadata" || value.kind === "page_create") && typeof title === "string") words.set("title", () => title);
  const content = (value.patch as { content?: unknown } | undefined)?.content;
  if (value.kind === "page_update" && typeof content === "string") words.set("text", () => content);
  const formSave = value.formSave as NativeFormSave | undefined;
  if (formSave) words.set(FORM_WORDS + formSave.viewId, () => formWords(formSave));
  const row = value.rowValues as { rowId: string; input?: { values?: WordedValues } } | undefined;
  if (row) rowWords(row.rowId, row.input?.values, words);
  if (value.kind !== "content_graph_mutation" || !Array.isArray(value.operations)) return;
  for (const operation of value.operations as GraphOperation[]) {
    if (operation?.kind === "upsertBlock") {
      if (document) words.set(`block:${operation.block.id}`, () => document.getText(BLOCK_TEXT_ROOT_PREFIX + operation.block.id).toString());
      blockFieldWords(operation.block, words);
    } else if (operation?.kind === "upsertProperty") words.set(`property:${operation.property.id}`, () => operation.property.name);
    else if (operation?.kind === "upsertDataSource") {
      const { id, title: name, description, base } = operation.dataSource;
      if (name && base?.title !== undefined) words.set(`database:${id}`, () => name);
      if (description && base?.description !== undefined) words.set(`description:${id}`, () => description);
    } else if (operation?.kind === "upsertView") words.set(`view:${operation.view.id}`, () => operation.view.name);
    else if (operation?.kind === "upsertRow") rowWords(operation.row.id, operation.row.values, words);
  }
}
