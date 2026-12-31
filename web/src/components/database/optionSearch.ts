import { foundByName, isNamedSo } from "../../../../shared-web/src/soNamed";
import { optionNameWithoutCommas } from "./optionNameText";

/**
 * What a search typed over a property's options finds, in the order every
 * list of them shows it: the option named just what is typed first, as in
 * every service's lists (soNamed.ts) — then the others whose names hold the
 * words, as the property orders them, where in a name they stand making no
 * difference. A search lights its first row, so Enter picks the option named
 * and never another that only holds the same words. It is found by its words,
 * or by them without their commas, the name they would make (optionNameText.ts).
 *
 * Options listed under their groups (`groupOf`) stay together: the group of
 * the one named comes first, whole.
 */
export function optionsFound<Option extends { name?: string }>(
  options: readonly Option[], typed: string, groupOf?: (option: Option) => string | undefined,
): Option[] {
  return foundByName(options, searchedAs(typed), (option) => option.name, groupOf);
}

/** Whether an option is named just what is typed (optionsFound). */
export function optionIsNamed(option: { name?: string }, typed: string): boolean {
  return isNamedSo(option.name, searchedAs(typed));
}

/** What is typed, then the same without its commas. */
const searchedAs = (typed: string) => [typed, optionNameWithoutCommas(typed)];
