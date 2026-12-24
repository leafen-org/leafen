// Adding a bundle to a channel ("채널에 추가"): each part chosen made there in
// turn — its canvases (the first the channel's own canvas while it has none),
// its lists with their first items, at its top, and its workflows, published at
// once and put at its top — each as the one who adds it, by the messenger's own
// methods, so what anyone may make they make here alone. What one part can't be
// is said and the rest go on.
import { acted, act } from "../act";
import { callMethod, type SlackAnswer } from "../api";
import { newID, type Definition, type Question, type Step } from "../workflow/model";
import type { Bundle, Column, Flow, ListSpec, ViewSpec } from "./bundles";
import type { BundleWords, TemplateWords } from "./words";

// A part of a bundle as its window lists it: "canvas:<key>", "list:<key>", "workflow:<key>".
export type Part = { id: string; kind: "canvas" | "list" | "workflow"; title: string; about?: string };

export function partsOf(bundle: Bundle, words: BundleWords): Part[] {
  return [
    ...bundle.canvases.map((key) => ({ id: `canvas:${key}`, kind: "canvas" as const, title: words.canvases[key]?.title ?? key })),
    ...bundle.lists.map((list) => ({ id: `list:${list.key}`, kind: "list" as const, title: words.lists[list.key]?.title ?? list.key })),
    ...bundle.flows.map((flow) => ({ id: `workflow:${flow.key}`, kind: "workflow" as const, title: words.flows[flow.key]?.title ?? flow.key, about: words.flows[flow.key]?.about })),
  ];
}

// What a part became: its kind, its ID and its title.
// ready: what the ready note says of it, {link} where its name goes.
export type Made = { kind: Part["kind"]; id: string; title: string; ready?: string };
type MadeList = { id: string; spec: ListSpec; columns: Map<string, { id: string; name: string; choices: Map<string, string> }> };

const line = (...elements: unknown[]) => [{ type: "rich_text", elements: [{ type: "rich_text_section", elements }] }];
const plain = (text: string, bold = false) => ({ type: "text", text, ...(bold ? { style: { bold: true } } : {}) });
const named = (name: string, label: string) => ({ type: "variable", name, label });

/** Words with *bold* parts and {names} in them, as a message's rich text: a
 * name a value of the run, the channel or the words its fill gives. */
export function said(words: string, fill: Record<string, unknown>): unknown[] {
  const elements: unknown[] = [];
  for (const piece of words.split(/(\*[^*]+\*)/)) {
    const bold = /^\*[^*]+\*$/.test(piece);
    for (const part of (bold ? piece.slice(1, -1) : piece).split(/(\{\w+\})/)) {
      if (!part) continue;
      const value = /^\{(\w+)\}$/.exec(part) ? fill[part.slice(1, -1)] : undefined;
      if (value === undefined) elements.push(plain(part, bold));
      else if (typeof value === "string") elements.push(plain(value, bold));
      else elements.push(bold && (value as { type: string }).type === "variable" ? { ...(value as object), style: { bold: true } } : value);
    }
  }
  return elements;
}

const QUESTION_OF: Record<Column["type"], string> = { text: "short", rich_text: "long", select: "select", user: "user", date: "date", number: "number", rating: "number", message: "short", channel: "channel", phone: "short", email: "short" };

// The next day of a week, "2026-12-21T09:00", as a weekly start's first.
function nextDay(day: string, at: string): string {
  const days = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"];
  const now = new Date();
  const next = new Date(now.getFullYear(), now.getMonth(), now.getDate() + (((days.indexOf(day) - now.getDay() + 7) % 7) || 7));
  return `${next.getFullYear()}-${String(next.getMonth() + 1).padStart(2, "0")}-${String(next.getDate()).padStart(2, "0")}T${at}`;
}

/** A workflow of a bundle, as its definition, the channel and its lists known. */
function definitionOf(flow: Flow, words: TemplateWords, bundle: BundleWords, channel: string, lists: Map<string, MadeList>): Definition | null {
  const message = (elements: unknown[]) => line(...elements);
  const channelMark = { type: "channel", channel_id: channel };
  switch (flow.kind) {
    case "welcome":
      return {
        trigger: { type: "joined", channels: [channel] },
        steps: [{ id: newID("s"), type: "send_user", inputs: { users: ["{{trigger.user}}"], message: message(said(words.flows.welcome, { person: named("trigger.user", bundle.flows[flow.key]?.title ?? ""), channel: channelMark })) } }],
      };
    case "weekly":
      return {
        trigger: { type: "schedule", start: nextDay(flow.day, flow.at), tz: Intl.DateTimeFormat().resolvedOptions().timeZone, every: "weekly", days: [flow.day] },
        steps: [{ id: newID("s"), type: "send_channel", inputs: { channel, message: message([plain(bundle.flows[flow.key]?.message ?? "")]) } }],
      };
    case "join":
      return { trigger: { type: "link" }, steps: [{ id: newID("s"), type: "channel_add", inputs: { channel, users: ["{{trigger.user}}"] } }] };
  }
  const list = lists.get(flow.list);
  if (!list) return null;
  const column = (key: string) => list.columns.get(key);
  const first = [...list.columns.values()][0];
  switch (flow.kind) {
    case "notice": {
      const watched = column(flow.column);
      if (!watched || !first) return null;
      const equals = flow.equals ? watched.choices.get(flow.equals) : undefined;
      return {
        trigger: { type: "list_item", list: list.id, on: "updated", column: watched.id, ...(equals ? { equals } : {}) },
        steps: [{ id: newID("s"), type: "send_channel", inputs: { channel, message: message(said(flow.equals ? words.flows.won : words.flows.notice, {
          item: named(`trigger.${first.id}`, first.name), status: named(`trigger.${watched.id}`, watched.name) })) } }],
      };
    }
    case "form": {
      const form: Step = { id: newID("s"), type: "form", inputs: { title: bundle.flows[flow.key]?.form ?? "", questions: [] } };
      const asked = flow.asks.flatMap((key, at) => {
        const one = column(key);
        if (!one) return [];
        const type = list.spec.columns.find((spec) => spec.key === key)?.type ?? "text";
        const question: Question = { id: newID("q"), label: one.name, type: QUESTION_OF[type] ?? "short", required: at === 0,
          ...(type === "select" ? { options: [...one.choices.values()] } : {}) };
        return [{ key, column: one, question }];
      });
      form.inputs!.questions = asked.map((one) => one.question);
      const cells: Record<string, string> = {};
      for (const one of asked) cells[one.column.id] = `{{${form.id}.${one.question.id}}}`;
      for (const [key, value] of Object.entries(flow.set ?? {})) {
        const one = column(key);
        if (one) cells[one.id] = one.choices.get(value) ?? value;
      }
      if (flow.who && column(flow.who)) cells[column(flow.who)!.id] = `{{${form.id}.user}}`;
      const steps: Step[] = [form];
      if (flow.post && column(flow.post)) {
        // The answers go to the channel first, as the form's message the list keeps.
        const posted: Step = { id: newID("s"), type: "send_channel", inputs: { channel, message: message([
          ...said(words.flows.form, { person: named(`${form.id}.user`, "") }),
          ...asked.flatMap((one) => [plain(`\n${one.question.label}\n`, true), named(`${form.id}.${one.question.id}`, one.question.label)]),
        ]) } };
        steps.push(posted);
        cells[column(flow.post)!.id] = `{{${posted.id}.message}}`;
      }
      steps.push({ id: newID("s"), type: "list_add", inputs: { list: list.id, cells } });
      return { trigger: { type: "link" }, steps };
    }
    case "emoji": {
      const by = column(flow.by);
      const set = column(flow.column);
      if (!by || !set) return null;
      const find: Step = { id: newID("s"), type: "list_find", inputs: { list: list.id, column: by.id, equals: "{{trigger.message}}" } };
      const update: Step = { id: newID("s"), type: "list_update", inputs: { list: list.id, item: `{{${find.id}.item}}`, cells: { [set.id]: set.choices.get(flow.set) ?? flow.set } } };
      // A reaction to a message no item keeps changes nothing (and fails nothing).
      return {
        trigger: { type: "reaction", channels: [channel], emoji: flow.emoji },
        steps: [find, { id: newID("s"), type: "branch", branches: [{ id: newID("b"), conditions: [{ variable: `${find.id}.item`, operator: "is_not_empty" }], steps: [update] }] }],
      };
    }
  }
}

/** A list's first items, as slackLists.items.create takes their cells; "me" in
 * a person's, whoever adds the bundle. */
function cellsOf(made: MadeList, item: Record<string, string>, me: string): Record<string, unknown>[] {
  return made.spec.columns.flatMap((column): Record<string, unknown>[] => {
    const value = item[column.key];
    const kept = made.columns.get(column.key);
    if (value === undefined || !kept) return [];
    switch (column.type) {
      case "select":
        return [{ column_id: kept.id, select: [value] }];
      case "rating":
      case "number":
        return [{ column_id: kept.id, [column.type]: [Number(value)] }];
      case "user":
        return me ? [{ column_id: kept.id, user: [value === "me" ? me : value] }] : [];
      case "phone":
      case "email":
        return [{ column_id: kept.id, [column.type]: [value] }];
      default:
        return [{ column_id: kept.id, text: value }];
    }
  });
}

// Whose a task is and when it is due, in a list that tracks them: its own
// columns by the bundle's names, not one more of each.
const TASKS: Partial<Record<Column["type"], string>> = { user: "todo_assignee", date: "todo_due_date" };

/** Adds a view to a list, by its spec and its columns as they were made. */
async function addView(list: string, spec: ViewSpec, columns: MadeList["columns"], names?: Record<string, string>) {
  const by = spec.group ? columns.get(spec.group) : undefined;
  const sorted = spec.sort ? columns.get(spec.sort) : undefined;
  const only = spec.only && columns.get(spec.only[0]);
  const name = (spec.key && names?.[spec.key]) || by?.name;
  if (!name || (spec.group && !by)) return;
  const added = await acted("slackLists.views.edit", { list_id: list, operation: "add", view: JSON.stringify({
    name, type: spec.type, show_completed_items: true, ...(by ? { group_by: by.id } : {}), ...(sorted ? { sorts: [{ column_id: sorted.id, descending: true }] } : {}),
    ...(only ? { filters: [{ column_id: only.id, operator: "is", values: [spec.only![1]] }] } : {}),
  }) });
  const view = (added.view as { id?: string } | undefined)?.id;
  if (added.ok && view && spec.opens) await acted("slackLists.views.edit", { list_id: list, operation: "default", view: JSON.stringify({ id: view }) });
}

/** Makes the chosen parts of a bundle in a channel, in order, saying each made
 * as it is (onMade); what was made. */
export async function addBundle(o: {
  bundle: Bundle; words: TemplateWords; chosen: Set<string>; channel: string; me: string; onMade?: (made: Made) => void;
}): Promise<Made[]> {
  const { bundle, words, channel } = o;
  const own = words.bundles[bundle.key];
  const made: Made[] = [];
  const done = (one: Made) => (made.push(one), o.onMade?.(one));
  let ownCanvas = false;
  for (const key of bundle.canvases) {
    if (!o.chosen.has(`canvas:${key}`)) continue;
    const canvas = own.canvases[key];
    const args = { channel_id: channel, title: canvas.title, document_content: JSON.stringify({ type: "markdown", markdown: canvas.body }) };
    // The channel's own canvas first, while it has none, in the place of "캔버스 추가".
    let answer: SlackAnswer | null = ownCanvas ? null : await callMethod("conversations.canvases.create", args);
    ownCanvas = true;
    if (!answer?.ok) answer = await acted("canvases.create", args);
    if (answer.ok) done({ kind: "canvas", id: String(answer.canvas_id), title: canvas.title, ready: own.ready?.[key] });
  }
  const lists = new Map<string, MadeList>();
  for (const spec of bundle.lists) {
    if (!o.chosen.has(`list:${spec.key}`)) continue;
    const list = own.lists[spec.key];
    const schema = spec.columns.map((column, at) => ({
      key: column.key, name: list.columns[column.key] ?? column.key, type: (spec.tasks && TASKS[column.type]) || column.type, is_primary_column: at === 0,
      ...(column.type === "select" ? { options: { format: "single_select", choices: (column.choices ?? []).map(([value, color]) => ({ value, label: words.choices[value] ?? value, color })) } } : {}),
      ...(column.type === "rating" ? { options: { emoji: column.emoji ?? ":star:", max: 3 } } : {}),
      ...(column.tells || (spec.tasks && column.type === "user") ? { options: { notify_users: true } } : {}),
    }));
    const answer = await acted("slackLists.create", {
      name: list.title, channel_id: channel, schema: JSON.stringify(schema), ...(spec.tasks ? { todo_mode: "true" } : {}),
      description_blocks: JSON.stringify(line(plain(list.about))),
    });
    if (!answer.ok) continue;
    const id = String(answer.list_id);
    const columns = new Map<string, { id: string; name: string; choices: Map<string, string> }>();
    for (const column of answer.list_metadata?.schema ?? []) {
      columns.set(column.key, { id: column.id, name: column.name, choices: new Map((column.options?.choices ?? []).map((choice) => [choice.value, choice.label])) });
    }
    const kept: MadeList = { id, spec, columns };
    lists.set(spec.key, kept);
    if (!(await act("conversations.tabs.add", { channel, file_id: id }))) continue;
    for (const item of list.items) await acted("slackLists.items.create", { list_id: id, initial_fields: JSON.stringify(cellsOf(kept, item, o.me)) });
    // Its views, after all its items; the one it opens on is the list's default.
    for (const one of spec.views ?? []) await addView(id, one, columns, list.views);
    done({ kind: "list", id, title: list.title, ready: own.ready?.[spec.key] });
  }
  // Its canvases and lists stand first among the channel's tabs, right after its messages.
  const files = made.map((one) => one.id);
  if (files.length > 0) {
    // Unread, the tabs stay where they were added: the parts are made all the same.
    const tabs = await callMethod("conversations.tabs.list", { channel });
    if (tabs.ok) {
      const kept = tabs.tabs;
      const ids = files.map((file) => kept.find((tab) => tab.data?.file_id === file)?.id).filter(Boolean);
      if (ids.length > 0) await act("conversations.tabs.reorder", { channel, tab_ids: ids.join(",") });
    }
  }
  for (const flow of bundle.flows) {
    if (!o.chosen.has(`workflow:${flow.key}`)) continue;
    const definition = definitionOf(flow, words, own, channel, lists);
    const told = own.flows[flow.key];
    if (!definition || !told) continue;
    const answer = await acted("workflows.create", { title: told.title, description: told.about, definition: JSON.stringify(definition) });
    if (!answer.ok) continue;
    const id = String(answer.workflow_id);
    const published = await acted("workflows.publish", { workflow_id: id });
    // Bookmarked in its Workflows tab, and one started from its link featured
    // in its message box too.
    const trigger = String(published.trigger_id ?? "");
    if (!published.ok || !(await act("workflows.bookmarks.add", { channel_id: channel, trigger_ids: trigger }))) continue;
    if (definition.trigger?.type === "link") await act("workflows.featured.add", { channel_id: channel, trigger_ids: trigger });
    done({ kind: "workflow", id, title: told.title, ready: words.ready?.[flow.kind] });
  }
  return made;
}
