// A comment said in one line: its words, or the names of the files it is.
import { fileNameInLine } from "@leafen/shared-web/fileNames";

type Said = { text: string; files?: { name?: string | null }[] };

export const commentWords = (one: Said): string => one.text || (one.files ?? []).map((file) => fileNameInLine(file.name ?? "")).filter(Boolean).join(", ");
