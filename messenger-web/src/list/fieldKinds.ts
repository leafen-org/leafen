// A field's kinds, in the order they are chosen from, each with its word and
// sign; and what a field of each can be set to.
import * as I from "../icons";
import type { Word } from "../words";
import { HOLDS, isTask, type Column, type Options } from "./model";

export const KINDS: [string, Word, typeof I.Thread][] = [
  ["text", "fieldText", I.TextField],
  ["number", "fieldNumber", I.NumberField],
  ["select", "fieldSelect", I.PickOne],
  ["date", "fieldDate", I.Calendar],
  ["user", "fieldPerson", I.People],
  ["attachment", "fieldFile", I.Files],
  ["checkbox", "fieldCheckbox", I.CheckBox],
  ["email", "fieldEmail", I.Envelope],
  ["phone", "fieldPhone", I.Phone],
  ["channel", "fieldChannel", I.Hash],
  ["rating", "fieldRating", I.Star],
  ["message", "fieldMessage", I.Bubbles],
  ["link", "fieldLink", I.LinkIcon],
  ["vote", "fieldVote", I.CaretUp],
  ["canvas", "fieldCanvas", I.Canvas],
  ["created_time", "fieldCreatedTime", I.Clock],
  ["last_edited_time", "fieldEditedTime", I.Clock],
  ["created_by", "fieldCreatedBy", I.Person],
  ["last_edited_by", "fieldEditedBy", I.Person],
];
/** Those a list fills itself, listed last under "정보 필드", by what they are called there. */
export const INFO: Record<string, Word> = { created_time: "fieldCreatedTime", last_edited_time: "fieldEditedTime", created_by: "fieldCreatedByPick", last_edited_by: "fieldEditedByPick" };

/** The kind a field is chosen as, by what it holds: a list's own fields are of one too. */
export const kindOf = (column: Pick<Column, "type">): string => {
  const holds = HOLDS[column.type] ?? "";
  return holds === "rich_text" ? "text" : holds || column.type;
};

/** Whether a field may be given another kind: not the items' names, those that track tasks, nor one the list fills itself. */
export const converts = (column: Column) => !column.is_primary_column && !isTask(column) && KINDS.some(([kind]) => kind === kindOf(column) && !INFO[kind]);

/** A field's sign. */
export const iconOf = (column: Column) =>
  column.type === "todo_completed" ? I.CheckCircle : isTask(column) && HOLDS[column.type] === "user" ? I.Person : (KINDS.find(([kind]) => kind === kindOf(column))?.[2] ?? I.TextField);

export const COLORS = ["gray", "red", "orange", "yellow", "green", "cyan", "blue", "indigo", "purple", "pink", "brown"];

/** What a new field of a kind is set to until someone sets it otherwise: the people put in one hear of it. */
export const settingsOf = (kind: string): Options =>
  kind === "user" ? { format: "single_entity", show_member_name: true, notify_users: true }
    : kind === "channel" ? { format: "single_entity" }
    : kind === "select" ? { format: "single_select", choices: [] }
    : kind === "number" ? { precision: 0 }
    : kind === "rating" ? { emoji: ":star:", max: 5 }
    : kind === "vote" ? { emoji: ":sparkling_heart:" }
    : {};

/** Whether a field tells the people put in it: one of people someone made, unless it was turned off. */
export const tells = (column: Column) => HOLDS[column.type] === "user" && !isTask(column) && Boolean(column.options?.notify_users);
export const canTell = (column: Column) => HOLDS[column.type] === "user" && !isTask(column);
