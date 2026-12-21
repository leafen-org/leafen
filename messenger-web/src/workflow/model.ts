// A workflow as the server keeps it (workflowdoc): what starts it, its steps
// in order — some with steps of their own — and what each is told; what each
// kind of step takes, in Slack's order and words; and the values a step may
// use: what started the workflow and what the steps before it gave.
import type { Word } from "../words";
import { appKind } from "./appSteps";

type Words = (word: Word, fill?: Record<string, string | number>) => string;
export type Variable = { key: string; type: string };
export type Trigger = {
  type?: "link" | "schedule" | "webhook" | "reaction" | "keyword" | "joined" | "list_item";
  start?: string;
  tz?: string;
  every?: string;
  days?: string[];
  variables?: Variable[];
  channels?: string[];
  emoji?: string;
  once?: boolean;
  groups?: string[][];
  list?: string;
  on?: string;
  column?: string;
  equals?: string;
};
export type Condition = { variable: string; operator: string; value?: string };
export type Branch = { id: string; name?: string; color?: string; any?: boolean; conditions?: Condition[]; steps?: Step[] };
export type Question = { id: string; label: string; type: string; hint?: string; required?: boolean; options?: string[] };
export type Button = { id: string; label: string; style?: string; url?: string };
export type Step = { id: string; type: string; inputs?: Record<string, unknown>; branches?: Branch[]; steps?: Step[] };
export type Definition = { trigger: Trigger; steps: Step[] };

/** A workflow as a list shows it; its builder's fields for who manages it. */
export type Workflow = {
  id: string;
  title: string;
  description: string;
  trigger?: string;
  is_published: boolean;
  is_changed?: boolean;
  // Whether how it starts is fixed, as it was published once.
  trigger_fixed?: boolean;
  can_manage: boolean;
  // The app that brought it: changed, copied and looked over by it alone.
  app_id?: string;
  created: number;
  updated: number;
  published?: number;
  created_by?: string;
  bot?: string;
  image?: string;
  link?: string;
  definition?: Definition;
  managers?: string[];
  chosen?: string[];
  usable?: "everyone" | "managers" | "chosen";
  // Whether connected organizations find and run it too.
  outside?: boolean;
  copyable?: "everyone" | "managers";
  webhook?: string;
  // Its web request address no key opens, to be made anew.
  webhook_unread?: boolean;
  problem?: Problem | null;
};
export type Problem = { step: string; code: string; detail: string };

/** A run as its person's screen shows it. */
export type Run = {
  id: string;
  workflow_id: string;
  title: string;
  status: "running" | "waiting" | "completed" | "failed" | "canceled";
  error?: string;
  error_step?: string;
  // Why an app couldn't do its step, in its own words.
  said?: string;
  started: number;
  updated: number;
  done: number;
  steps: number;
  user?: string;
  how?: string;
  log?: { step: string; at: number }[];
  waiting_for?: { id: string; type: string };
  // An app's form says more of itself: its words, its button's, and what its
  // fields begin with.
  form?: { step: string; title: string; questions: Question[]; description?: string; submit_label?: string; answers?: Record<string, unknown> };
};

// What a step's input is, for the field its window shows: words (a line or
// more), a message, a person or some, a channel, a choice, a value before it
// of some kinds, a list, a canvas, a group, a list's item or its cells.
export type Field = {
  name: string;
  word: Word;
  kind:
    | "line" | "text" | "message" | "people" | "person" | "channel" | "emoji" | "list" | "canvas" | "group" | "item" | "cells" | "column" | "from"
    | "switch" | "choice" | "questions" | "buttons" | "values" | "wait" | "times" | "sheetFile" | "sheetTab" | "sheetCells";
  must?: boolean;
  // The kinds of value "from" takes; what an empty field shows.
  of?: string[];
  placeholder?: Word;
  choices?: [string, Word][];
  hint?: Word;
  // What an app calls it and says of it, in its own words.
  label?: string;
  note?: string;
  // What is said under it left empty, when not "이 필드는 필수입니다.".
  said?: Word;
};
export type Kind = { type: string; word: Word; about?: Word; fields: Field[]; label?: string; note?: string };
export type Category = { key: string; word: Word; kinds: Kind[]; label?: string; image?: string };

const channel: Field = { name: "channel", word: "wfPickChannel", kind: "channel", must: true };
const users: Field = { name: "users", word: "wfPickPeople", kind: "people", must: true };
const message: Field = { name: "message", word: "wfAddMessage", kind: "message", must: true };
const buttons: Field = { name: "buttons", word: "wfButtons", kind: "buttons" };
const to: Field = { name: "to", word: "wfPickMessage", kind: "from", of: ["message"], must: true };
const emoji: Field = { name: "emoji", word: "wfPickEmoji", kind: "emoji", must: true };
const list: Field = { name: "list", word: "wfPickList", kind: "list", must: true };
const item: Field = { name: "item", word: "wfPickItem", kind: "item", must: true };
const cells: Field = { name: "cells", word: "wfCells", kind: "cells", must: true };
const canvas: Field = { name: "canvas", word: "wfPickCanvas", kind: "canvas", must: true };
const access: Field = { name: "access", word: "wfAccess", kind: "choice", choices: [["read", "wfCanView"], ["write", "wfCanEdit"]] };
const days: Field = { name: "days", word: "wfDays", kind: "line", hint: "wfDaysHint" };

export const CATEGORIES: Category[] = [
  {
    key: "lists", word: "lists", kinds: [
      { type: "list_due_remind", word: "wfListDueRemind", fields: [list, days] },
      { type: "list_item", word: "wfListItem", fields: [list, item] },
      { type: "list_delete", word: "wfListDelete", fields: [list, item] },
      { type: "list_find", word: "wfListFind", about: "wfListFindAbout", fields: [list, { name: "column", word: "wfColumn", kind: "column" }, { name: "equals", word: "wfEquals", kind: "line" }] },
      { type: "list_update", word: "wfListUpdate", fields: [list, item, cells] },
      { type: "list_due_digest", word: "wfListDueDigest", fields: [list, days] },
      { type: "list_copy", word: "wfListCopy", fields: [list, { name: "name", word: "listName", kind: "line" }] },
      { type: "list_add", word: "wfListAdd", fields: [list, cells] },
      { type: "list_share", word: "wfListShare", fields: [list, { ...users, must: false }, { ...channel, must: false }, access] },
      { type: "list_notify", word: "wfListNotify", fields: [list, item, users, { name: "message", word: "wfAddMessage", kind: "text" }] },
    ],
  },
  {
    key: "messages", word: "wfMessages", kinds: [
      { type: "send_ephemeral", word: "wfSendEphemeral", fields: [channel, users, message] },
      { type: "add_reaction", word: "wfAddReaction", fields: [to, emoji] },
      { type: "remove_reaction", word: "wfRemoveReaction", fields: [to, emoji] },
      { type: "send_user", word: "wfSendUser", fields: [users, message, buttons] },
      { type: "reply", word: "wfReply", fields: [to, message, buttons] },
      { type: "send_channel", word: "wfSendChannel", fields: [channel, message, buttons] },
    ],
  },
  {
    key: "people", word: "wfPeople", kinds: [
      { type: "group_create", word: "wfGroupCreate", about: "wfMayNeedRights", fields: [{ name: "name", word: "groupNameWord", kind: "line", must: true }, { name: "handle", word: "groupHandleWord", kind: "line", must: true }, { ...users, must: false }] },
      { type: "group_add", word: "wfGroupAdd", about: "wfMayNeedRights", fields: [{ name: "group", word: "wfPickGroup", kind: "group", must: true }, users] },
      { type: "group_remove", word: "wfGroupRemove", about: "wfMayNeedRights", fields: [{ name: "group", word: "wfPickGroup", kind: "group", must: true }, users] },
    ],
  },
  { key: "forms", word: "wfForms", kinds: [{ type: "form", word: "wfForm", about: "wfFormAbout", fields: [{ name: "title", word: "wfFormTitle", kind: "line", must: true, placeholder: "wfFormTitleHint", said: "wfFormTitleNeeded" }, { name: "questions", word: "wfQuestions", kind: "questions", must: true }] }] },
  {
    key: "utilities", word: "wfUtilities", kinds: [
      { type: "collect", word: "wfCollect", fields: [{ name: "values", word: "wfCollectValues", kind: "values", must: true }] },
      { type: "repeat", word: "wfRepeat", about: "wfRepeatAbout", fields: [{ name: "items", word: "wfRepeatOver", kind: "from", of: ["items", "users", "channels", "texts", "files", "values"] }, { name: "times", word: "wfRepeatTimes", kind: "times" }] },
      {
        type: "convert",
        word: "wfConvert",
        fields: [{ name: "value", word: "wfConvertFrom", kind: "line", must: true }, { name: "type", word: "wfConvertTo", kind: "choice", must: true, choices: [["text", "wfTypeText"], ["number", "wfTypeNumber"], ["user", "wfTypeUser"], ["channel", "wfTypeChannel"], ["canvas", "canvas"], ["list", "listWord"], ["boolean", "wfTypeBoolean"]] }],
      },
      { type: "branch", word: "wfBranch", fields: [] },
      { type: "delay", word: "wfDelay", about: "wfDelayAbout", fields: [{ name: "seconds", word: "wfDelayFor", kind: "wait", must: true }] },
    ],
  },
  {
    key: "channels", word: "channels", kinds: [
      { type: "pin", word: "wfPin", fields: [to] },
      { type: "unpin", word: "wfUnpin", fields: [to] },
      { type: "channel_archive", word: "wfChannelArchive", fields: [channel] },
      { type: "channel_restore", word: "wfChannelRestore", fields: [channel] },
      { type: "channel_create", word: "wfChannelCreate", fields: [{ name: "name", word: "wfChannelName", kind: "line", must: true }, { name: "private", word: "wfMakePrivate", kind: "switch" }, { ...users, must: false }] },
      { type: "channel_info", word: "wfChannelInfo", fields: [channel] },
      { type: "channel_topic", word: "wfChannelTopic", fields: [channel, { name: "topic", word: "wfTopic", kind: "line", must: true }] },
      { type: "channel_add", word: "wfChannelAdd", fields: [channel, users] },
    ],
  },
  {
    key: "canvases", word: "canvases", kinds: [
      { type: "canvas_tab", word: "wfCanvasTab", fields: [canvas, channel] },
      { type: "canvas_share", word: "wfCanvasShare", fields: [canvas, { ...users, must: false }, { ...channel, must: false }, access] },
      { type: "canvas_copy", word: "wfCanvasCopy", fields: [canvas, { name: "title", word: "wfTitle", kind: "line" }] },
      { type: "canvas_create", word: "wfCanvasCreate", fields: [{ name: "title", word: "wfTitle", kind: "line", must: true }, { name: "content", word: "wfContent", kind: "text" }, { ...users, must: false }] },
      { type: "canvas_update", word: "wfCanvasUpdate", fields: [canvas, { name: "content", word: "wfContent", kind: "text", must: true }, { name: "where", word: "wfWhere", kind: "choice", choices: [["insert_at_end", "wfAtEnd"], ["insert_at_start", "wfAtStart"], ["replace", "wfReplaceAll"]] }] },
      { type: "canvas_reply", word: "wfCanvasReply", fields: [canvas, to] },
    ],
  },
  {
    // A row added to an office sheet of the drive, where Slack's step adds one to a Google sheet.
    key: "sheets", word: "wfSheets", kinds: [
      {
        type: "sheet_add_row", word: "wfSheetAddRow", about: "wfSheetAddRowAbout",
        fields: [{ name: "file", word: "wfPickSheet", kind: "sheetFile", must: true }, { name: "sheet", word: "wfSheetTab", kind: "sheetTab", must: true },
          { name: "cells", word: "wfSheetCells", kind: "sheetCells", must: true }],
      },
    ],
  },
];
export const KINDS = new Map(CATEGORIES.flatMap((category) => category.kinds.map((kind) => [kind.type, { ...kind, category: category.key }] as const)));

/** What kind of step a type is: one of the messenger's own, or an app's. */
export const kindOf = (type: string) => KINDS.get(type) ?? appKind(type);
/** What something of a step is called: an app's in its own words. */
export const called = (t: Words, one: { word: Word; label?: string }) => one.label ?? t(one.word);

// The kinds of question, in Slack's groups, with the kind of value each gives.
export const QUESTIONS: [string, Word, string][][] = [
  [["short", "wfShort", "text"], ["long", "wfLong", "text"], ["rich_text", "wfRichText", "rich_text"]],
  [["select", "wfDropdown", "text"], ["multi_select", "wfMultiSelect", "texts"], ["checkboxes", "wfCheckboxes", "texts"], ["radio", "wfRadio", "text"]],
  [["files", "wfFileUpload", "files"]],
  [["user", "wfUser", "user"], ["users", "wfUsers", "users"], ["channel", "wfChannel", "channel"], ["channels", "wfChannels", "channels"]],
  [["date", "date", "text"], ["datetime", "wfDateTime", "time"], ["number", "fieldNumber", "number"]],
];
const VALUE_OF = new Map(QUESTIONS.flat().map(([type, , value]) => [type, value]));
export const CHOOSES = new Set(["select", "multi_select", "checkboxes", "radio"]);

/** A value a step may use: its name ({{name}} in what is written), what it
 * is called, its kind and whose it is (the start, or a step's ID). */
export type Value = { name: string; label: string; type: string; from: string };

/** A list's columns as the builder knows them, to name their cells. */
export type Columns = Record<string, { id: string; name: string; type: string }[]>;

const CELL: Record<string, string> = { user: "users", assignee: "users", todo_assignee: "users", created_by: "users", last_edited_by: "users", channel: "channels", number: "number", rating: "number", checkbox: "boolean", todo_completed: "boolean" };
const cellsOf = (from: string, listID: unknown, columns: Columns): Value[] =>
  (columns[String(listID ?? "")] ?? []).map((column) => ({ name: `${from}.${column.id}`, label: column.name, type: CELL[column.type] ?? "text", from }));

/** What the start gives. */
export function started(t: Words, trigger: Trigger, columns: Columns): Value[] {
  const give = (name: string, word: Word, type: string): Value => ({ name: `trigger.${name}`, label: t(word), type, from: "trigger" });
  const time = give("time", "wfStartedAt", "time");
  switch (trigger.type) {
    case "link":
      // As Slack's, in its order: where and when it was started, the workspace and the canvas it was started in, and by whom.
      return [give("channel", "wfWhereUsed", "channel"), time, give("workspace", "wfStartedWorkspace", "text"), give("canvas", "wfRanCanvas", "canvas"), give("user", "wfWhoUsed", "user")];
    case "webhook":
      // A person's email that comes in stands for the person it is.
      return [...(trigger.variables ?? []).map((one) => ({ name: `trigger.${one.key}`, label: one.key, type: one.type === "email" ? "user" : one.type, from: "trigger" })), time];
    case "reaction":
      return [give("user", "wfWhoReacted", "user"), give("message", "wfMessageReacted", "message"), give("text", "wfMessageText", "text"), give("author", "wfMessageAuthor", "user"), give("channel", "wfChannel", "channel"), give("emoji", "emoji", "text"), time];
    case "keyword":
      return [give("user", "wfMessageAuthor", "user"), give("message", "wfMessageWord", "message"), give("text", "wfMessageText", "text"), give("channel", "wfChannel", "channel"), time];
    case "joined":
      return [give("user", "wfWhoJoined", "user"), give("channel", "wfChannel", "channel"), time];
    case "list_item":
      return [give("user", "wfWhoChanged", "user"), give("item", "wfItem", "item"), give("list", "listWord", "list"), ...cellsOf("trigger", trigger.list, columns), time];
    case "schedule":
      return [time];
  }
  return [];
}

/** What a step gives those after it. */
export function given(t: Words, step: Step, columns: Columns): Value[] {
  const inputs = step.inputs ?? {};
  const give = (name: string, word: Word, type: string): Value => ({ name: `${step.id}.${name}`, label: t(word), type, from: step.id });
  const times = [give("started", "wfStepStarted", "time"), give("ended", "wfStepEnded", "time")];
  switch (step.type) {
    case "form":
      return [
        ...((inputs.questions as Question[]) ?? []).map((one) => ({ name: `${step.id}.${one.id}`, label: t("wfAnswerTo", { question: one.label }), type: VALUE_OF.get(one.type) ?? "text", from: step.id })),
        ...times,
        give("user", "wfWhoAnswered", "user"),
      ];
    case "send_channel":
    case "send_user":
    case "reply": {
      const pressed = ((inputs.buttons as Button[]) ?? []).some((one) => !one.url);
      return [give("message", "wfSentMessage", "message"), ...(pressed ? [give("button", "wfPressedButton", "text"), give("user", "wfWhoPressed", "user")] : []), ...times];
    }
    case "list_item":
    case "list_update":
    case "list_add":
      return [give("item", "wfItem", "item"), ...cellsOf(step.id, inputs.list, columns), ...times];
    case "list_find":
      return [give("items", "wfItemsFound", "items"), give("item", "wfFirstItem", "item"), ...cellsOf(step.id, inputs.list, columns), ...times];
    case "list_copy":
      return [give("list", "wfNewList", "list"), ...times];
    case "list_due_digest":
      return [give("digest", "wfDigest", "rich_text"), give("count", "wfCount", "number"), ...times];
    case "channel_create":
      return [give("channel", "wfNewChannel", "channel"), ...times];
    case "channel_info":
      return [give("channel", "wfChannel", "channel"), give("name", "wfChannelName", "text"), give("topic", "wfTopic", "text"), give("purpose", "wfPurpose", "text"), give("members", "wfMembers", "users"), give("count", "wfMemberCount", "number"), ...times];
    case "group_create":
      return [give("group", "wfNewGroup", "group"), ...times];
    case "canvas_create":
    case "canvas_copy":
      return [give("canvas", "wfNewCanvas", "canvas"), ...times];
    case "collect":
      return [give("items", "wfCollection", "values"), ...times];
    case "convert":
      return [give("value", "wfConverted", String(inputs.type ?? "text")), ...times];
  }
  return [...(appKind(step.type)?.gives ?? []).map((one) => ({ name: `${step.id}.${one.name}`, label: one.title, type: one.value_type, from: step.id })), ...times];
}

/** What a repeat gives the steps within it. */
export function within(t: Words, step: Step, values: Value[]): Value[] {
  if (step.type !== "repeat") return [];
  const over = values.find((one) => `{{${one.name}}}` === step.inputs?.items);
  const type = over ? ({ items: "item", users: "user", channels: "channel", texts: "text", files: "file" }[over.type] ?? "text") : "number";
  return [
    { name: `${step.id}.item`, label: t("wfThisOne"), type, from: step.id },
    { name: `${step.id}.number`, label: t("wfThisTime"), type: "number", from: step.id },
  ];
}

/** Every step with the values it may use, by its ID; a place to add a step
 * by the block it is in and its number there. */
export function valuesAt(t: Words, definition: Definition, columns: Columns): Map<string, Value[]> {
  const found = new Map<string, Value[]>();
  const walk = (block: string, steps: Step[], before: Value[]) => {
    let now = before;
    for (const step of steps) {
      found.set(step.id, now);
      const own = given(t, step, columns);
      for (const branch of step.branches ?? []) walk(branch.id, branch.steps ?? [], now);
      if (step.type === "repeat") walk(step.id, step.steps ?? [], [...now, ...within(t, step, now)]);
      now = [...now, ...own];
    }
    found.set(`${block}/end`, now);
  };
  walk("", definition.steps, started(t, definition.trigger, columns));
  return found;
}

/** The definition with one block of its steps changed: the workflow's own
 * (""), a branch's or a repeat's, by its ID. */
export function inBlock(steps: Step[], block: string, change: (steps: Step[]) => Step[]): Step[] {
  if (block === "") return change(steps);
  return steps.map((step) => ({
    ...step,
    ...(step.branches ? { branches: step.branches.map((branch) => ({ ...branch, steps: branch.id === block ? change(branch.steps ?? []) : inBlock(branch.steps ?? [], block, change) })) } : {}),
    ...(step.type === "repeat" ? { steps: step.id === block ? change(step.steps ?? []) : inBlock(step.steps ?? [], block, change) } : {}),
  }));
}

const LETTERS = "abcdefghijkmnpqrstuvwxyz23456789";
/** A new ID of a step, a branch, a question or a button. */
export function newID(prefix: string): string {
  const random = crypto.getRandomValues(new Uint8Array(8));
  return prefix + [...random].map((byte) => LETTERS[byte % LETTERS.length]).join("");
}

/** A step copied, every ID in it a new one and what it says of itself with
 * them. */
export function copyStep(step: Step): Step {
  const ids = new Map<string, string>();
  const collect = (one: Step) => {
    ids.set(one.id, newID("s"));
    for (const branch of one.branches ?? []) {
      ids.set(branch.id, newID("b"));
      branch.steps?.forEach(collect);
    }
    one.steps?.forEach(collect);
  };
  collect(step);
  let text = JSON.stringify(step);
  // Its ID, and where its values are named: in words, in a condition, in a message.
  const named = (id: string) => [`"id":"${id}"`, `{{${id}.`, `"variable":"${id}.`, `"name":"${id}.`];
  for (const [was, now] of ids) named(was).forEach((old, at) => (text = text.replaceAll(old, named(now)[at]!)));
  return JSON.parse(text) as Step;
}

/** Whether an input says anything: not empty words, list or object. */
export const filled = (value: unknown) => (value && typeof value === "object" ? Object.keys(value).length > 0 : value !== undefined && value !== null && value !== "");

/** Whether a step has all it can't do without. */
export function whole(step: Step): boolean {
  if (step.type === "branch") return (step.branches ?? []).some((branch) => (branch.conditions ?? []).length > 0);
  if (step.type === "repeat") return (filled(step.inputs?.items) || filled(step.inputs?.times)) && (step.steps ?? []).length > 0;
  return Boolean(kindOf(step.type)) && missingIn(step).length === 0;
}

/** The fields of a step's window it can't do without that are empty, by name
 * (a branch's and a repeat's are said on their cards, not in their windows). */
export function missingIn(step: Step): string[] {
  if (step.type === "branch" || step.type === "repeat") return [];
  if (step.type === "delay") return filled(step.inputs?.seconds) || filled(step.inputs?.until) ? [] : ["seconds"];
  return (kindOf(step.type)?.fields ?? []).filter((field) => field.must && !filled(step.inputs?.[field.name])).map((field) => field.name);
}
