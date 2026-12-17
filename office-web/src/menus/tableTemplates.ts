// A Word file's table templates, as Google Docs' (Insert › Table › Templates
// and the building blocks' side sheet): a table under its title, a heading
// row of its columns, and rows whose cells wait to be filled — a person's or
// a file's chip, a date, a dropdown with its choices, as the smart chips put
// them in (placeholderChips.ts, smartChips.ts). The original's place chips
// are left out with the rest of its places, and its survey, whose votes a
// Word file has no way to keep.
import { t, type MessageKey } from "../i18n";
import { together, type Call } from "../engineCalls";
import { chipTags } from "./chipColumns";
import { quietly, type Do, type Doing } from "./types";

type Column =
  | { name: MessageKey; kind: "text" | "person" | "file" | "date" }
  /** A dropdown's choices, and the one each row shows, as the original fills them. */
  | { name: MessageKey; kind: "dropdown"; choices: MessageKey[]; shown: number[] };
export type Template = { label: MessageKey; title: MessageKey; rows: number; columns: Column[] };

const text = (name: MessageKey): Column => ({ name, kind: "text" });
const person = (name: MessageKey): Column => ({ name, kind: "person" });
const file = (name: MessageKey): Column => ({ name, kind: "file" });
const date = (name: MessageKey): Column => ({ name, kind: "date" });
const dropdown = (name: MessageKey, choices: MessageKey[], shown = choices.map((_, at) => at)): Column => ({ name, kind: "dropdown", choices, shown });
const progress: MessageKey[] = ["template.notStarted", "template.inProgress", "template.inReview", "template.approved"];
const decisions: MessageKey[] = ["block.notStarted", "block.inProgress", "block.blocked", "block.approved"];
const roles: MessageKey[] = ["template.roleProject", "template.roleEngineering", "template.roleDesign", "template.roleSales"];
const stages: MessageKey[] = ["template.stageNew", "template.stageReviewing"];

export const templates = {
  decisions: { label: "block.decisions", title: "block.decisions", rows: 4,
    columns: [text("block.topic"), text("block.decision"), person("block.owner"), dropdown("block.status", decisions)] },
  review: { label: "template.review", title: "template.reviewTitle", rows: 4,
    columns: [person("template.reviewer"), dropdown("block.status", progress), text("template.notes")] },
  launches: { label: "template.launches", title: "template.launches", rows: 3,
    columns: [text("template.type"), text("template.description"), date("template.date"), dropdown("template.published", ["template.no", "template.yes"], [0, 1, 1]),
      text("template.channel"), file("template.content")] },
  roadmap: { label: "template.roadmap", title: "template.roadmap", rows: 3,
    columns: [text("template.project"), dropdown("block.status", ["template.notStarted", "template.inProgress", "template.launched"]), file("template.relatedFiles"), text("template.notes")] },
  assets: { label: "template.assets", title: "template.assets", rows: 4,
    columns: [file("template.file"), text("template.description"), dropdown("block.status", progress)] },
  directory: { label: "template.directory", title: "template.directory", rows: 4,
    columns: [text("template.photo"), person("template.name"), dropdown("template.role", roles), text("template.location")] },
  assignments: { label: "template.assignments", title: "template.assignments", rows: 4,
    columns: [person("template.name"), dropdown("template.role", roles),
      dropdown("template.project", ["template.research", "template.planning", "template.building", "template.marketing"]),
      dropdown("template.part", ["template.prototype", "template.specs", "template.research", "template.projectPlan"])] },
  detailed: { label: "template.detailed", title: "template.detailed", rows: 4,
    columns: [person("template.addedBy"), text("block.topic"), text("block.decision"), file("template.notes"), person("block.owner"), dropdown("block.status", decisions),
      date("template.updated")] },
  contacts: { label: "template.contacts", title: "template.contacts", rows: 3,
    columns: [person("template.name"), text("template.email"), text("template.phone"), text("template.location")] },
  applicants: { label: "template.applicants", title: "template.applicants", rows: 4,
    columns: [person("template.name"), text("template.email"), text("template.phone"), text("template.social"), file("template.resume"),
      dropdown("template.stage", [...stages, "template.stageInterviewing", "template.stageOffer"])] },
  sales: { label: "template.sales", title: "template.sales", rows: 4,
    columns: [person("template.name"), text("template.email"), text("template.jobTitle"),
      dropdown("template.opportunity", ["template.low", "template.medium", "template.high", "template.veryHigh"]),
      dropdown("template.stage", [...stages, "template.stageContacted", "template.stageFollowUp"]), file("template.reference")] },
} satisfies Record<string, Template>;
export type TemplateName = keyof typeof templates;

// The document's own colours, as the original puts them in: its grey heading rows and blue title.
const grey = "F1F3F4"; // check-colors: data
const blue = "4A86E8"; // check-colors: data
const border = "DADCE0"; // check-colors: data
const cell = (words: string, shade = "", more = "") => `<td${more} style="border:1px solid #${border};padding:4px 8px${shade ? `;background:#${shade}` : ""}">${words}</td>`;

/** The table as the engine takes one pasted: the title across it, the columns' names, the rows left empty. */
const html = ({ title, rows, columns }: Template) => `<table style="border-collapse:collapse;width:100%">`
  + `<tr>${cell(`<b style="color:#${blue}">${t(title)}</b>`, grey, ` colspan="${columns.length}"`)}</tr>`
  + `<tr>${columns.map(({ name }) => cell(t(name), grey)).join("")}</tr>`
  + Array.from({ length: rows }, () => `<tr>${columns.map(() => cell("")).join("")}</tr>`).join("")
  + `</table><p></p>`;

/** What fills one cell where it waits for a chip, a date or a choice. */
function chip(column: Column, row: number): Call[] {
  switch (column.kind) {
    case "person": case "file":
      return [["developer.plainText", { tag: chipTags[column.kind] }], ["developer.properties", { placeholder: t(column.kind === "person" ? "insert.placeholderPerson" : "insert.placeholderFile") }]];
    case "date":
      return [["developer.datePicker", { format: t("date.format") }], ["developer.properties", { placeholder: t("insert.placeholderDate") }]];
    case "dropdown":
      return [["developer.dropDown", { items: column.choices.map((choice) => t(choice)) }], ["developer.properties", { placeholder: t("chips.choose") }],
        ["developer.chooseItem", { index: column.shown[row] ?? 0 }]];
    default:
      return [];
  }
}

type Spot = { story: string; path: number[]; off: number };
/** Puts a template in where the caret is: the table pasted, then its cells filled, all in as few frames as they take. */
export const putTemplate = (template: Template): Do => async (doing: Doing) => {
  await doing.run("edit.paste", { html: html(template) });
  const { focus } = ((await doing.run("document.selection")) ?? {}) as { focus?: Spot };
  if (!focus || focus.path.length < 1) return;
  // The caret is in the paragraph after the table.
  const table = [...focus.path.slice(0, -1), focus.path[focus.path.length - 1] - 1];
  const calls: Call[] = [];
  for (let row = 0; row < template.rows; row++) {
    template.columns.forEach((column, at) => {
      const fill = chip(column, row);
      if (fill.length) calls.push(["caret.set", { pos: { story: focus.story, path: [...table, row + 2, at, 0], off: 0 } }], ...fill);
    });
  }
  const engine = quietly(doing);
  await together({ execute: (command, params) => engine(command, params).catch(() => undefined) }, [...calls, ["caret.set", { pos: focus }]]);
};
