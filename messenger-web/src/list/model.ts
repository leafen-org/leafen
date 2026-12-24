// A list as its screen keeps it: its columns, its items' cells by their
// column's ID, its views — and what a view shows, in what order, under which
// heads. The server orders and filters by the same rules
// (internal/messenger/listdoc/views.go).
import { toText } from "../richtext";
import type { ListChoice, ListColumn, ListColumnOptions, ListFilter, ListItem, ListSort, ListView, ListViewColumn } from "../listsWire.generated";
import type { Word, Words } from "../words";

export type Choice = ListChoice;
export type Options = ListColumnOptions;
export type Column = ListColumn;
export type Filter = ListFilter;
export type Sort = ListSort;
export type ViewColumn = ListViewColumn;
/** A view as the server keeps it, or one the screen has of itself: one every
 * list that tracks what is done has beside those made ("미해결", "완료됨"),
 * not kept, nor changed for anyone (built_in). The items' names kept in sight
 * as the table scrolls across are "필드 고정" (stick_column_left). */
export type View = Pick<ListView, "id" | "name" | "type" | "is_all_items_view" | "show_completed_items"> & Partial<ListView> & { built_in?: "open" | "done" };
export type Item = ListItem;

/** What a cell's value goes by, as the server takes it, by its column's type; "" for one the list fills. */
export const HOLDS: Record<string, string> = {
  text: "rich_text", rich_text: "rich_text", message: "message", number: "number",
  select: "select", multi_select: "select", date: "date", due_date: "date", todo_due_date: "date",
  user: "user", assignee: "user", todo_assignee: "user", attachment: "attachment", canvas: "canvas",
  checkbox: "checkbox", completed: "checkbox", todo_completed: "checkbox", email: "email", phone: "phone",
  channel: "channel", rating: "rating", vote: "vote", link: "link", reference: "reference",
  created_by: "", last_edited_by: "", created_time: "", last_edited_time: "",
};

export const isTask = (column: Column) => column.type.startsWith("todo_");
/** A column's width until someone sets it, by what its field holds: the primary field 384 (and 32
 * more where the line begins with what is done); people, and who made or last changed an item, 230;
 * days, and when it was made or changed, 200; words, numbers, files, canvases, links, email
 * addresses and phone numbers 250; ratings 192; messages 160; choices, checkboxes and channels 128;
 * votes 96. */
const WIDTHS: Record<string, number> = {
  user: 230, date: 200, rich_text: 250, number: 250, attachment: 250, canvas: 250, link: 250, email: 250, phone: 250,
  rating: 192, message: 160, select: 128, checkbox: 128, channel: 128, vote: 96,
};
const FILLED: Record<string, number> = { created_by: 230, last_edited_by: 230, created_time: 200, last_edited_time: 200 };
export function widthOf(column: Column, tracked = false): number {
  if (column.is_primary_column) return 384 + (tracked ? 32 : 0);
  return FILLED[column.type] ?? WIDTHS[HOLDS[column.type] ?? ""] ?? 180;
}

export const many = (column: Column) => column.type === "multi_select" || ["multi_select", "multi_entity"].includes(column.options?.format ?? "");
export const primaryOf = (columns: Column[]) => columns.find((column) => column.is_primary_column) ?? columns[0]!;

/** What an item's cell holds, what the list fills itself too. */
export function valueOf(column: Column, item: Item): unknown {
  if (column.type === "created_by") return item.created_by ? [item.created_by] : undefined;
  if (column.type === "last_edited_by") return item.updated_by ? [item.updated_by] : undefined;
  if (column.type === "created_time") return [item.date_created];
  if (column.type === "last_edited_time") return [item.updated_timestamp];
  return item.cells[column.id];
}

export const words = (value: unknown): string[] => (Array.isArray(value) ? value.filter((one): one is string => typeof one === "string") : []);

/** What the IDs in a list's cells are called. */
export type Named = { users: Record<string, string>; channels: (id: string) => string | undefined; me?: string };

/** Whoever looks at a view, among the people it is filtered by ("조회자"): each sees their own. */
export const VIEWER = "viewer";

/** The views a list that tracks what is done has of itself: what is still to do, and what is done. */
export function builtInViews(t: Words, columns: Column[], tasks: boolean): View[] {
  const done = tasks ? columns.find((column) => column.type === "todo_completed") : undefined;
  if (!done) return [];
  return [
    { id: "ViewOPEN", name: t("viewOpen"), type: "table", is_all_items_view: false, built_in: "open", show_completed_items: false },
    { id: "ViewDONE", name: t("viewDone"), type: "table", is_all_items_view: false, built_in: "done", show_completed_items: true,
      filters: [{ column_id: done.id, operator: "is", values: ["true"] }] },
  ];
}

/** A cell as plain words, to search, sort and show. */
export function textOf(column: Column, item: Item, named: Named): string {
  const value = valueOf(column, item);
  if (value === undefined || value === null) return "";
  switch (HOLDS[column.type]) {
    case "rich_text": {
      const block = (value as { elements?: unknown[] }[])[0];
      return block ? toText((block.elements ?? []) as Parameters<typeof toText>[0]).trim() : "";
    }
    case "checkbox":
      return "TRUE";
    case "number":
    case "rating": {
      const number = (value as number[])[0];
      return number === undefined ? "" : column.options?.precision === undefined ? String(number) : number.toFixed(column.options.precision);
    }
    case "select":
      return words(value).map((one) => column.options?.choices?.find((choice) => choice.value === one)?.label ?? "").filter(Boolean).join(", ");
    case "user":
    case "vote":
      return words(value).map((id) => named.users[id] ?? id).join(", ");
    case "channel":
      return words(value).map((id) => named.channels(id) ?? "").join(", ");
    case "link":
      return (value as { originalUrl: string; displayName?: string }[]).map((link) => link.displayName || link.originalUrl).join(", ");
    case "message":
      return (value as { value: string }[]).map((message) => message.value).join(", ");
    case "":
      return column.type.endsWith("_by") ? words(value).map((id) => named.users[id] ?? id).join(", ") : String((value as number[])[0] ?? "");
    default:
      return words(value).join(", ");
  }
}

const size = (value: unknown) => (Array.isArray(value) && typeof value[0] === "number" ? value[0] : 0);
const place = (column: Column, value: unknown) => (column.options?.choices ?? []).findIndex((choice) => choice.value === words(value)[0]);

/** What a column's order reads of an item's cell, none when it is empty:
 * numbers by size, choices in their column's order, days by time, votes by
 * how many, the rest by their words in lower case. */
function keyOf(column: Column, item: Item, named: Named): number | string | undefined {
  const value = valueOf(column, item);
  if (value === undefined) return undefined;
  const holds = HOLDS[column.type];
  if (holds === "select") return place(column, value);
  if (holds === "number" || holds === "rating" || column.type.endsWith("_time")) return size(value);
  if (holds === "vote") return words(value).length;
  return textOf(column, item, named).toLowerCase();
}

const compareKeys = (a: number | string, b: number | string) => (typeof a === "number" && typeof b === "number" ? a - b : a < b ? -1 : a > b ? 1 : 0);

/** What a column's cells can be asked, the first the one a new filter asks. */
export function operatorsOf(column: Column): string[] {
  switch (HOLDS[column.type]) {
    case "checkbox":
      return ["is"];
    case "select":
    case "user":
    case "channel":
    case "attachment":
    case "canvas":
      return ["is", "is_not", "is_empty", "is_not_empty"];
    case "number":
    case "rating":
    case "date":
      return ["is", "greater", "less", "is_empty", "is_not_empty"];
    case "vote":
    case "reference":
      return ["is_empty", "is_not_empty"];
    default:
      return ["contains", "not_contains", "is", "is_empty", "is_not_empty"];
  }
}

function fits(column: Column, item: Item, filter: Filter, named: Named): boolean {
  const value = valueOf(column, item);
  if (filter.operator === "is_empty") return value === undefined;
  if (filter.operator === "is_not_empty") return value !== undefined;
  const wanted = filter.values ?? [];
  if (wanted.length === 0) return true;
  const holds = HOLDS[column.type];
  if (holds === "checkbox") return (value !== undefined) === ((wanted[0]!.toLowerCase() === "true") === (filter.operator === "is"));
  if (["select", "user", "channel", "vote", "attachment", "canvas"].includes(holds ?? "")) {
    const held = words(value);
    return wanted.some((one) => held.includes(one === VIEWER ? named.me ?? "" : one)) === (filter.operator === "is" || filter.operator === "contains");
  }
  const text = textOf(column, item, named).toLowerCase();
  const word = wanted[0]!.toLowerCase();
  if (filter.operator === "greater" || filter.operator === "less") {
    if (value === undefined) return false;
    const order = holds === "number" || holds === "rating" ? size(value) - Number(word) : text < word ? -1 : text > word ? 1 : 0;
    return filter.operator === "greater" ? order > 0 : order < 0;
  }
  // A number is the one it is, however few of its decimals its field shows.
  const same = text === word || (holds === "number" && value !== undefined && word.trim() !== "" && size(value) === Number(word));
  if (filter.operator === "is") return same;
  if (filter.operator === "is_not") return !same;
  return text.includes(word) === (filter.operator === "contains");
}

/** The items a view shows, in its order; subtasks come with their own item. */
export function shownOf(view: View, items: Item[], columns: Column[], named: Named, find = ""): Item[] {
  const byID = new Map(columns.map((column) => [column.id, column]));
  const completed = columns.find((column) => column.type === "todo_completed");
  const wanted = find.trim().toLowerCase();
  const filters = (view.filters ?? []).filter((filter) => byID.has(filter.column_id));
  const shown = items.filter((item) => {
    if (item.parent_record_id) return false;
    if (completed && !view.show_completed_items && item.cells[completed.id] !== undefined) return false;
    if (wanted && !columns.some((column) => textOf(column, item, named).toLowerCase().includes(wanted))) return false;
    if (filters.length === 0) return true;
    const ask = (filter: Filter) => fits(byID.get(filter.column_id)!, item, filter, named);
    return view.any_filter ? filters.some(ask) : filters.every(ask);
  });
  const sorts = (view.sorts ?? []).filter((sort) => byID.has(sort.column_id));
  if (sorts.length === 0) return shown;
  // What each sort reads of an item is worked out once, not at each comparison.
  const keys = new Map(shown.map((item) => [item, sorts.map((sort) => keyOf(byID.get(sort.column_id)!, item, named))]));
  return [...shown].sort((a, b) => {
    const one = keys.get(a)!;
    const other = keys.get(b)!;
    for (const [i, sort] of sorts.entries()) {
      const empty = Number(one[i] === undefined) - Number(other[i] === undefined);
      // Empty cells stand last, whichever way the rest is sorted.
      if (empty !== 0) return empty;
      const order = one[i] === undefined ? 0 : compareKeys(one[i]!, other[i]!);
      if (order !== 0) return sort.descending ? -order : order;
    }
    return 0;
  });
}

// rating: a rating's group, drawn as so many of its emoji.
export type Group = { key: string; label: string; color?: string; rating?: number; emoji?: string; items: Item[] };

/** Whether a view can stand its items under a column's values. */
export const canGroup = (column: Column) => ["select", "user", "checkbox", "rating"].includes(HOLDS[column.type] ?? "");

// A rating's value as the group it stands in.
const ratingKeys = (value: unknown) => (Array.isArray(value) && typeof value[0] === "number" && value[0] > 0 ? [String(value[0])] : []);

/** Items under what a column says of them: its choices in their order (the
 * empty ones too, as a board's columns), its people by name, its ratings
 * given, most first where the view sorts them so (descending), then those
 * that say nothing. */
export function groupsOf(column: Column, items: Item[], named: Named, none: string, yes: string, descending = false): Group[] {
  const holds = HOLDS[column.type];
  const groups: Group[] =
    holds === "select"
      ? (column.options?.choices ?? []).map((choice) => ({ key: choice.value, label: choice.label, color: choice.color, items: [] }))
      : holds === "checkbox"
        ? [{ key: "true", label: yes, items: [] }]
        : holds === "rating"
          ? [...new Set(items.flatMap((item) => ratingKeys(valueOf(column, item))))]
              .map((key) => ({ key, label: key, rating: Number(key), emoji: column.options?.emoji, items: [] as Item[] }))
              .sort((a, b) => (descending ? b.rating - a.rating : a.rating - b.rating))
          : [...new Set(items.flatMap((item) => words(valueOf(column, item))))]
              .map((id) => ({ key: id, label: named.users[id] ?? id, items: [] as Item[] }))
              .sort((a, b) => a.label.localeCompare(b.label));
  const rest: Group = { key: "", label: none, items: [] };
  const byKey = new Map(groups.map((group) => [group.key, group]));
  for (const item of items) {
    const value = valueOf(column, item);
    const keys = holds === "checkbox" ? (value === undefined ? [] : ["true"]) : holds === "rating" ? ratingKeys(value) : words(value);
    const under = keys.map((key) => byKey.get(key)).filter((group): group is Group => Boolean(group));
    if (under.length === 0) rest.items.push(item);
    for (const group of under) group.items.push(item);
  }
  return [...groups, rest];
}

/** The columns a view shows, in its order: those it says nothing of at the end, but a hidden one and, while the list tracks no tasks, the task columns. */
export function columnsOf(view: View, columns: Column[], tasks: boolean): Column[] {
  const said = new Map((view.columns ?? []).map((column, at) => [column.id, { ...column, at }]));
  return columns
    .filter((column) => column.is_primary_column || ((tasks || !isTask(column)) && column.type !== "todo_completed" && said.get(column.id)?.visible !== false))
    .map((column, at) => ({ column, order: column.is_primary_column ? -1 : (said.get(column.id)?.at ?? 1000 + at) }))
    .sort((a, b) => a.order - b.order)
    .map(({ column }) => column);
}

const BEGUN: Record<string, [string, Word]> = {
  todo_completed: ["Completed", "completedWord"],
  todo_assignee: ["Assignee", "assigneeWord"],
  todo_due_date: ["Due Date", "dueWord"],
  text: ["Name", "nameWord"],
};

/** A column under its name in the reader's language, when it goes by the one
 * a list begins with. */
export const worded = (t: Words, column: Column): Column => (column.name === BEGUN[column.type]?.[0] ? { ...column, name: t(BEGUN[column.type]![1]) } : column);
