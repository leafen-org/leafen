// The lists one can start from, as Slack's: their columns, the messenger's
// own words for them in the reader's language.
import type { Word, Words } from "../words";

type Spec = { key: string; word: Word; type: string; format?: string; choices?: [string, Word, string][] };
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
      { key: "amount", word: "tplAmount", type: "number" },
      { key: "email", word: "fieldEmail", type: "email" },
      { key: "phone", word: "fieldPhone", type: "phone" },
    ],
  },
];

/** A template's columns as slackLists.create takes them. */
export const schemaOf = (t: Words, fields: Spec[]) =>
  JSON.stringify(
    fields.map((field, at) => ({
      key: field.key,
      name: t(field.word),
      type: field.type,
      is_primary_column: at === 0,
      ...(field.choices ? { options: { format: "single_select", choices: field.choices.map(([value, word, color]) => ({ value, label: t(word), color })) } } : {}),
    })),
  );
