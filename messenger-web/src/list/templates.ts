// The lists one can start from: their columns, the messenger's own words for
// them in the reader's language.
import { asName, type Word, type Words } from "../words";

type Spec = { key: string; word: Word; type: string; format?: string; decimals?: number; choices?: [string, Word, string][] };
const name = (word: Word): Spec => ({ key: "name", word, type: "text" });
const status: Spec = { key: "status", word: "tplStatus", type: "select", choices: [["todo", "tplTodo", "gray"], ["doing", "tplDoing", "blue"], ["done", "tplDone", "green"]] };
const priority: Spec = { key: "priority", word: "tplPriority", type: "select", choices: [["high", "tplHigh", "red"], ["middle", "tplMiddle", "yellow"], ["low", "tplLow", "gray"]] };
const notes: Spec = { key: "notes", word: "tplNotes", type: "rich_text" };

export const TEMPLATES: { key: string; title: Word; about: Word; fields: Spec[] }[] = [
  { key: "project", title: "tplProject", about: "tplProjectAbout", fields: [name("tplTask"), status, priority, { key: "files", word: "fieldFile", type: "attachment" }, notes] },
  {
    key: "feedback",
    title: "tplFeedback",
    about: "tplFeedbackAbout",
    fields: [name("tplFeedbackItem"), { key: "kind", word: "tplKind", type: "select", choices: [["idea", "tplIdea", "purple"], ["trouble", "tplTrouble", "red"], ["praise", "tplPraise", "green"]] }, { key: "votes", word: "fieldVote", type: "vote" }, status, { key: "message", word: "fieldMessage", type: "message" }],
  },
  { key: "quarter", title: "tplQuarter", about: "tplQuarterAbout", fields: [name("tplGoal"), { key: "quarter", word: "tplQuarterWord", type: "select", choices: [["q1", "tplQ1", "blue"], ["q2", "tplQ2", "green"], ["q3", "tplQ3", "yellow"], ["q4", "tplQ4", "orange"]] }, status, notes] },
  { key: "bugs", title: "tplBugs", about: "tplBugsAbout", fields: [name("tplBug"), priority, status, { key: "reporter", word: "tplReporter", type: "user" }, { key: "link", word: "fieldLink", type: "link" }] },
  {
    key: "deals",
    title: "tplDeals",
    about: "tplDealsAbout",
    fields: [
      name("tplDeal"),
      { key: "stage", word: "tplStage", type: "select", choices: [["lead", "tplLead", "gray"], ["talks", "tplTalks", "blue"], ["won", "tplWon", "green"], ["lost", "tplLost", "red"]] },
      { key: "amount", word: "tplAmount", type: "number", decimals: 0 },
      { key: "email", word: "fieldEmail", type: "email" },
      { key: "phone", word: "fieldPhone", type: "phone" },
    ],
  },
];

/** The fields that track tasks as a list made here has them: one assignee, until its field allows more. */
const TASKS = [
  { key: "todo_completed", name: "Completed", type: "todo_completed", is_primary_column: false },
  { key: "todo_assignee", name: "Assignee", type: "todo_assignee", is_primary_column: false, options: { format: "single_entity", show_member_name: true, notify_users: true } },
  { key: "todo_due_date", name: "Due Date", type: "todo_due_date", is_primary_column: false },
];

/** An empty list as slackLists.create takes it: a name, the fields that track tasks, and a few items to write in. */
export const emptyList = (t: Words) => ({
  name: asName(t("untitledList")),
  schema: JSON.stringify([{ key: "name", name: "Name", type: "text", is_primary_column: true }, ...TASKS]),
  todo_mode: "true",
  empty_items: "3",
});

/** A template's columns as slackLists.create takes them. */
const schemaOf = (t: Words, fields: Spec[]) =>
  JSON.stringify([
    ...fields.map((field, at) => ({
      key: field.key,
      name: t(field.word),
      type: field.type,
      is_primary_column: at === 0,
      ...(field.decimals !== undefined ? { options: { precision: field.decimals } } : {}),
      ...(field.choices ? { options: { format: "single_select", choices: field.choices.map(([value, word, color]) => ({ value, label: t(word), color })) } } : {}),
    })),
    ...TASKS,
  ]);

/** A template as slackLists.create, or filling a list, takes it: its name, what
 * it is for, its columns and a few items to write in. */
export const listOf = (t: Words, template: (typeof TEMPLATES)[number]) => ({
  name: t(template.title),
  description_blocks: JSON.stringify([{ type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "text", text: t(template.about) }] }] }]),
  schema: schemaOf(t, template.fields),
  todo_mode: "true",
  empty_items: "3",
});
