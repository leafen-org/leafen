// What a file is, as its mark and its words say it: the mark's color and
// what is on it go by its kind — a PDF's page drawn, an office file's own
// letter (W, X, P), any other's ending's first letter.
import { createElement, type ReactNode } from "react";

import * as I from "./icons";
import { SNIPPET_TYPES } from "./snippetTypes";
import type { Words } from "./words";

const KINDS: [string, RegExp][] = [
  ["pdf", /\.pdf$/i],
  ["word", /\.(docx?|rtf|odt|hwpx?)$/i],
  ["sheet", /\.(xlsx?|csv|ods)$/i],
  ["deck", /\.(pptx?|odp|key)$/i],
];

/** The kind a file's mark is colored by, "" for any other. */
export function kindOf(file: { name: string; mimetype?: string }): string {
  if (file.mimetype === "application/pdf") return "pdf";
  return KINDS.find(([, names]) => names.test(file.name))?.[0] ?? "";
}

const endingOf = (name: string) => (name.includes(".") ? name.split(".").pop()!.toLowerCase() : "");

// The letters the marks say for an office file's kind.
const LETTERS: Record<string, string> = { word: "W", sheet: "X", deck: "P" };

const SOUNDS = /\.(m4a|mp3|wav|ogg|oga|opus|aac|flac)$/i;

/** What is on a file's mark. */
export function markOf(name: string): ReactNode {
  const ending = endingOf(name);
  const kind = kindOf({ name });
  if (kind === "pdf") return createElement(I.Pdf, { size: 20 });
  if (LETTERS[kind]) return LETTERS[kind];
  if (SOUNDS.test(name)) return createElement(I.Speaker, { size: 20 });
  return ending === "txt" || ending === "md" ? "T" : (ending[0] ?? "F").toUpperCase();
}

/** A file's kind as the box and its cards say it (the Web API's pretty type): a file of words as
 * the kind it was edited to be read as, if any. */
export function kindWords(t: Words, name: string, mimetype = "", filetype = ""): string {
  const ending = endingOf(name);
  const read = SNIPPET_TYPES.find(([, one]) => one === filetype && one !== ending);
  if (read) return read[0];
  if (ending === "txt" || mimetype === "text/plain") return t("plainText");
  if (mimetype === "application/pdf" || ending === "pdf") return "PDF";
  if (ending === "docx" || ending === "doc") return t("kindWordFile");
  if (ending === "m4a") return t("kindMpeg4Sound");
  return ending ? ending.toUpperCase() : t("binaryFile");
}

/** What a canvas and a list are among the files, by their mimetypes. */
export const GIVEN_KINDS: Record<string, "canvas" | "list"> = { "application/vnd.slack-docs": "canvas", "application/vnd.slack-list": "list" };
