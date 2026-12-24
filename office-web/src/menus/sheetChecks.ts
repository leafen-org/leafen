// Tools › Check for formula errors: the engine only answers what it found, so the page says it, the cells by their names.
import { formatNumber, type MessageKey } from "../i18n";
import type { Doing } from "./types";

/** As many as are named one by one; how many there are stands after them. */
const named = 30;
const listed = (names: string[]) => (names.length > named ? `${names.slice(0, named).join(", ")} … (${formatNumber(names.length)})` : names.join(", "));

/** What was found, by its kind, or that nothing was. */
function say({ ask }: Doing, title: MessageKey, found: [MessageKey, string[]][], none: MessageKey) {
  const told = found.filter(([, names]) => names.length).map(([label, names]): [MessageKey, string] => [label, listed(names)]);
  ask({ title, fields: [], press: "ask.done", then: () => undefined, ...(told.length ? { told } : { says: none }) });
}

type Errors = { errors?: { sheet: string; cell: string; error: string }[]; circular?: string[] };
/** Tools › Check for formula errors: the cells that show one, each with it, and those that reckon with themselves. */
export async function checkFormulas(doing: Doing) {
  const found = (await doing.run("formulas.errorChecking")) as Errors | undefined;
  if (!found) return;
  say(doing, "tools.formulaErrors", [
    ["check.errorCells", (found.errors ?? []).map(({ sheet, cell, error }) => `${sheet}!${cell} ${error}`)], ["check.circular", found.circular ?? []],
  ], "check.noErrors");
}
