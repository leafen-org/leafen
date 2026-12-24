import type * as Y from "yjs";
import type { GraphOperation } from "@/contentGraph";
import { BLOCK_TEXT_ROOT_PREFIX } from "./blockTextEditing";
import type { NativeFormSave } from "./formSaveEntry";

/** What a form says, a line each: its title, its questions and what they say under them, in order, its button and its thanks. */
function formWords({ form: { title, description, questions, submit } }: NativeFormSave): string {
  return [title, description, ...questions.flatMap((question) => [question.label, question.description]),
    submit.buttonLabel, submit.confirmationTitle, submit.confirmationBody].filter(Boolean).join("\n");
}

// The values a person types as words.
const WORDED_VALUES: ReadonlySet<string> = new Set(["title", "rich_text", "url", "email", "phone"]);

/** Marks a form's words among a change's. */
export const FORM_WORDS = "form:";

type WordedValues = Record<string, { type: string; value?: unknown }>;

// The words typed in a row's values, by row and property.
function rowWords(rowId: string, values: WordedValues | undefined, words: Map<string, () => string>) {
  for (const [propertyId, { type, value }] of Object.entries(values ?? {})) {
    if (WORDED_VALUES.has(type) && typeof value === "string") words.set(`value:${rowId}:${propertyId}`, () => value);
  }
}

/**
 * What a change kept on this device wrote, by what it is, for a person to
 * keep: a title, the text of a block it made or changed (as the page's copy
 * here holds it), a property's or a view's name, a row's words, a page's
 * text, a form's words as its builder had them.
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
    if (operation?.kind === "upsertBlock" && document) {
      words.set(`block:${operation.block.id}`, () => document.getText(BLOCK_TEXT_ROOT_PREFIX + operation.block.id).toString());
    } else if (operation?.kind === "upsertProperty") words.set(`property:${operation.property.id}`, () => operation.property.name);
    else if (operation?.kind === "upsertView") words.set(`view:${operation.view.id}`, () => operation.view.name);
    else if (operation?.kind === "upsertRow") rowWords(operation.row.id, operation.row.values, words);
  }
}
