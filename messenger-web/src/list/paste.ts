// What is on the clipboard put in a list's cells, as Slack's item menu
// "붙여넣기" does: all of it in the one cell ("셀로 붙여넣기"), or spread from
// it on, its lines down the items and its tabs across the fields ("셀 간
// 붙여넣기"). Each value is taken as its field takes typed words — a choice
// or a person by their name —; the cells are set together, and those left
// out — past the last item or field, or not what their field holds — are
// said, with how many.
import { clipboardText } from "@leafen/shared-web/copyText";

import { sayCant } from "../act";
import { editable, given, pressed, type ListContextValue } from "./Cell";
import { HOLDS, type Column, type Item } from "./model";
import type { CellChange, CellValue } from "./useListData";

/** A cell's value of words, as its field keeps it; null for one it can't hold. */
function valueOf(list: ListContextValue, column: Column, text: string): { given: CellValue; shown: unknown } | null {
  const typed = text.trim();
  const holds = HOLDS[column.type];
  if (pressed(column)) {
    const on = /^(true|yes|1|✓|☑|x)$/i.test(typed);
    return { given: { checkbox: on }, shown: on ? true : undefined };
  }
  if (holds === "select" && typed) {
    const choice = column.options?.choices?.find((one) => one.label.toLowerCase() === typed.toLowerCase() || one.value === typed);
    return choice ? { given: { select: [choice.value] }, shown: [choice.value] } : null;
  }
  if (holds === "user" && typed) {
    const id = Object.entries(list.named.users).find(([key, name]) => key === typed || name.toLowerCase() === typed.toLowerCase())?.[0];
    return id ? { given: { user: [id] }, shown: [id] } : null;
  }
  if (holds === "date" && typed && !/^\d{4}-\d{2}-\d{2}$/.test(typed)) return null;
  if (["channel", "attachment", "canvas"].includes(holds ?? "")) return null;
  return given(column, typed);
}

/** Puts what the clipboard holds in the cells from item's column on. */
export async function pasteInto(list: ListContextValue, rows: Item[], columns: Column[], item: Item, column: Column, across: boolean) {
  const text = await clipboardText();
  if (!text) return list.say(list.t("pasteNothing"));
  const lines = across ? text.replace(/\r?\n$/, "").split(/\r?\n/).map((line) => line.split("\t")) : [[text]];
  const top = rows.findIndex((one) => one.id === item.id);
  const left = columns.findIndex((one) => one.id === column.id);
  if (top < 0 || left < 0) return;
  const changes: CellChange[] = [];
  let past = 0;
  let unfit = 0;
  lines.forEach((cells, down) =>
    cells.forEach((words, right) => {
      const into = rows[top + down];
      const field = columns[left + right];
      if (!into || !field) return void past++;
      const value = editable(field) ? valueOf(list, field, words) : null;
      if (value) changes.push({ item: into, column: field, ...value });
      else unfit++;
    }),
  );
  if (past > 0) sayCant(list.t("pastePast", { count: past }));
  if (unfit > 0) sayCant(list.t("pasteUnfit", { count: unfit }));
  await list.saveCells(changes);
}
