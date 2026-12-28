import { foldNfcText } from "@/shared/database/natural-order.mjs";
import { optionNameWithoutCommas } from "./optionNameText";

/**
 * What a search typed over a property's options finds, in the order every
 * list of them shows it: the option named just what is typed first — its
 * letters' case, the spaces round it and how its letters are composed telling
 * none apart, though of two so named the one typed letter for letter leads —
 * then the others whose names hold the words, as the property orders them,
 * where in a name they stand making no difference. A search lights its first
 * row, so Enter picks the option named and never another that only holds the
 * same words. It is found by its words, or by them without their commas, the
 * name they would make (optionNameText.ts).
 *
 * Options listed under their groups (`groupOf`) stay together: the group of
 * the one named comes first, whole.
 */
export function optionsFound<Option extends { name?: string }>(
  options: readonly Option[], typed: string, groupOf?: (option: Option) => string | undefined,
): Option[] {
  const words = searchedAs(typed);
  if (!words[0]) return [...options];
  const listed = options.flatMap((option) => {
    const name = foldNfcText(option.name ?? "");
    if (!words.some((word) => name.includes(word))) return [];
    return [{ option, place: !words.includes(name.trim()) ? 2 : option.name === typed.trim() ? 0 : 1 }];
  }).sort((a, b) => a.place - b.place);
  const ordered = listed.map(({ option }) => option);
  if (!groupOf || !listed.length || listed[0]!.place === 2) return ordered;
  const lead = groupOf(ordered[0]!);
  return [...ordered.filter((option) => groupOf(option) === lead), ...ordered.filter((option) => groupOf(option) !== lead)];
}

/** Whether an option is named just what is typed (optionsFound). */
export function optionIsNamed(option: { name?: string }, typed: string): boolean {
  const name = foldNfcText((option.name ?? "").trim());
  return name !== "" && searchedAs(typed).includes(name);
}

/** What is typed as it is compared: trimmed and folded, then the same without its commas. */
function searchedAs(typed: string): string[] {
  return [typed, optionNameWithoutCommas(typed)].map((text) => foldNfcText(text.trim()));
}
