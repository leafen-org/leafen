import { asName } from "@leafen/shared-web/countedWords";
import { t } from "./i18n";

/** A file's name without its ending, and the ending, ".docx". */
export function nameParts(name: string): { stem: string; ending: string } {
  const ending = /\.[a-z0-9]{1,5}$/iu.exec(name)?.[0] ?? "";
  return { stem: name.slice(0, name.length - ending.length), ending };
}

/** The name a copy of a file takes, with the file's ending, by which a computer knows what opens it. */
export function copyName(name: string): string {
  const { stem, ending } = nameParts(name);
  return asName(t("keep.copyName", { name: stem })) + ending;
}
