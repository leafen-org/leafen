import type { TFunction } from "i18next";
import { formulaPieces, type FormulaScopeName } from "@/components/database/formulaEditorModel";
import { FORMULA_PAGE_FIELDS, formulaPageFieldProperty, type FormulaPageField } from "@/components/database/formulaReferences";
import type { AutomationAction, AutomationValueExpression, DbProperty } from "@/lib/types";
import type { AutomationEditorSurface } from "./automationActionModel";
import { automationFormulaFault } from "./automationFormulaCheck";
import { automationVariableKind, automationVariableScopeName, type AutomationVariableKind } from "./automationVariableKind";
import { earlierAddedPages, type AutomationAddedPage } from "./automationStepResults";

// The names an action's formula runs with: who ran it, the page's maker,
// when and on what day, the page that triggered it — whose properties follow
// its "." — the page each earlier add step makes, "❶ 페이지 추가됨", and the variables earlier actions define, each of the type its
// value gives. The server binds the same (interactive_automation_recipients.go
// contextScope, interactive_automation_formula.go), each variable's value as
// it was worked out, its type kept.

/**
 * A variable's name in a formula: its own where it is of the letters a-z and
 * A-Z, digits and _, else one made from it, as the server binds it
 * (automationVariableFormulaName) and as saved formulas hold it, though a
 * formula reads a name of any letters. Its chip shows the variable's own name.
 */
function automationVariableFormulaName(name: string) {
  if (/^[A-Za-z_][A-Za-z0-9_]*$/u.test(name)) return name;
  return "var_" + Array.from(new TextEncoder().encode(name), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

/** A variable an earlier action defines: its name, its value and the action's place. */
export type AutomationEarlierVariable = { name: string; value: AutomationValueExpression; step: number };

/** A page an earlier add step makes, which a formula names by its step (automationStepResults.ts). */
export type AutomationEarlierAddedPage = AutomationAddedPage & { addedPage: true };

/** Those variables, or their names alone where their values aren't at hand (of a type that can't be told), and those pages. */
export type AutomationVariableList = readonly (AutomationEarlierVariable | AutomationEarlierAddedPage | string)[];

/** What the actions before one give its formulas: the variables they define, in order, and the pages they add. */
export function earlierAutomationVariables(actions: readonly AutomationAction[], index: number): (AutomationEarlierVariable | AutomationEarlierAddedPage)[] {
  const seen = new Set<string>();
  const variables = actions.slice(0, index).flatMap((action, step) => action.type !== "define_variables" ? [] : action.variables.flatMap((variable) => {
    const name = variable.name.trim();
    if (!name || seen.has(name)) return [];
    seen.add(name);
    return [{ name, value: variable.value, step }];
  }));
  return [...variables, ...earlierAddedPages(actions, index).map((page) => ({ ...page, addedPage: true as const }))];
}

/**
 * An add step's page's name in a formula, made from its step's ID as the
 * server binds it (automationAddedPageFormulaName); its chip says its step's
 * place in a dark round's number, "❶ 페이지 추가됨".
 */
export function automationAddedPageFormulaName(actionId: string) {
  return "addedPage_" + Array.from(new TextEncoder().encode(actionId), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

/** What a memo of the names keeps to: each variable's name and value. */
export function automationVariablesKey(variables: AutomationVariableList) {
  return JSON.stringify(variables);
}

/**
 * Where a run has a page of its own: the row that triggered a database's
 * automation or a button on its rows, or the page a page button is on.
 */
function automationHasTriggerPage(surface: AutomationEditorSurface | undefined) {
  return surface === "event_automation" || surface === "database_button" || surface === "page_button";
}

/** Whether a run has a page its formulas read: all but a scheduled one, which runs on no page. */
export function automationRunHasPage(surface: AutomationEditorSurface | undefined) {
  return surface !== "schedule_automation";
}

/**
 * The properties an action's formulas read the run's page by (prop("…")):
 * the trigger database's, or none for a run with no page — its formulas and
 * their editors read the run's times and variables alone (FormulaEditorDialog's `pageless`).
 */
export function automationFormulaPageProperties(surface: AutomationEditorSurface | undefined, properties: DbProperty[]): DbProperty[] {
  return automationRunHasPage(surface) ? properties : NO_PAGE_PROPERTIES;
}
const NO_PAGE_PROPERTIES: DbProperty[] = [];

// What a name of a kind can be used for, as its help shows it.
const personExamples = (name: string) => [name, `${name}.email()`, `${name}.name() == "Alice"`];
const dateExamples = (name: string) => [name, `${name} > now()`, `${name}.dateAdd(1, "weeks")`, `dateBetween(${name}, now(), "days")`];

/**
 * The names an action's formulas and mentions run with. A button's run is
 * whoever clicked it — "클릭한 모든 사람", "이 버튼을 클릭한 사용자" — and a
 * page button's page is "이 페이지", "이 버튼이 포함된 페이지", listed after
 * the run's day and before the page's maker.
 */
export function automationFormulaNames(
  t: TFunction,
  options: { surface: AutomationEditorSurface | undefined; variables: AutomationVariableList; properties?: readonly DbProperty[] },
): FormulaScopeName[] {
  const label = (key: string) => t(`databaseView:messageNames.${key}`);
  const button = options.surface === "page_button" || options.surface === "database_button";
  const actor: FormulaScopeName = { name: "executionActor", label: label(button ? "clickedBy" : "executionActor"), type: "person",
    description: label(button ? "clickedByDetail" : "executionActorDetail"), examples: personExamples("executionActor") };
  const creator: FormulaScopeName = { name: "pageCreator", label: label("pageCreator"), type: "person", description: label("pageCreatorDetail"),
    examples: personExamples("pageCreator") };
  const times: FormulaScopeName[] = [
    { name: "executionTime", label: label("executionTime"), type: "date", description: label("executionTimeDetail"), examples: dateExamples("executionTime") },
    { name: "executionDate", label: label("executionDate"), type: "date", description: label("executionDateDetail"), examples: dateExamples("executionDate") },
  ];
  const own = options.surface === "page_button";
  // A database's run page is a row of the database its properties are of; a page button's page has its own fields.
  const database = options.properties?.find((property) => property.databaseId)?.databaseId;
  const page: FormulaScopeName[] = automationHasTriggerPage(options.surface) ? [{ name: "triggerPage",
    label: label(own ? "thisPage" : "triggerPage"), type: "relation", page: true, description: label(own ? "thisPageDetail" : "triggerPageDetail"),
    examples: ["triggerPage", "triggerPage.format()", `triggerPage.prop("Created By")`],
    ...(own ? { fields: automationOwnPageFields(t) } : database ? { database } : {}) }] : [];
  // A scheduled run is started by no one and on no page: it gives its times alone, in its formulas and its "@".
  const names: FormulaScopeName[] = !automationRunHasPage(options.surface) ? [...times]
    : own ? [actor, ...times, ...page, creator] : [actor, creator, ...times, ...page];
  // Each page an earlier step adds, a page of its database:
  // "페이지 추가됨" by its step's round, which its row and chips wear as their mark.
  const added = options.variables.filter((entry): entry is AutomationEarlierAddedPage => typeof entry !== "string" && "addedPage" in entry);
  for (const step of added) {
    const name = automationAddedPageFormulaName(step.actionId);
    names.push({ name, label: label("addedPage"), type: "relation", page: true, chip: `step_${step.step}`,
      database: step.databaseId, description: label("addedPageDetail"), examples: [name, `${name}.format()`, `${name}.prop("Created By")`] });
  }
  // Each variable is of what its value gives, read with the names before its own step's, as its line's mark says it (automationVariableKind).
  const properties = options.properties ?? [];
  // Where each name comes from: the run's before any step, an added page at its add step's place (from 0).
  const steps: number[] = names.map((name) => (added.find((step) => automationAddedPageFormulaName(step.actionId) === name.name)?.step ?? 0) - 1);
  for (const variable of options.variables) {
    if (typeof variable !== "string" && "addedPage" in variable) continue;
    if (typeof variable === "string") {
      names.push(automationVariableScopeName(t, automationVariableFormulaName(variable), variable, { type: "unknown" }));
      steps.push(Number.MAX_SAFE_INTEGER);
      continue;
    }
    const kind = earlierVariableKind(variable.value, properties, names.filter((_, at) => steps[at] < variable.step));
    names.push(automationVariableScopeName(t, automationVariableFormulaName(variable.name), variable.name, kind));
    steps.push(variable.step);
  }
  return names;
}

// The kinds of the formulas already read, by the properties they were read with: the editor asks again on every press.
const FORMULA_KINDS = new WeakMap<readonly DbProperty[], Map<string, AutomationVariableKind>>();

/** What a variable's value gives, read with the names before it, as its line's mark says (automationVariableKind). */
function earlierVariableKind(value: AutomationValueExpression, properties: readonly DbProperty[], before: readonly FormulaScopeName[]) {
  if (value.kind !== "formula") return automationVariableKind(value, properties, before, false);
  const known = FORMULA_KINDS.get(properties) ?? new Map<string, AutomationVariableKind>();
  if (known.size > 500) known.clear();
  FORMULA_KINDS.set(properties, known);
  const key = JSON.stringify([value.expression, before.map((name) => [name.name, name.shape, name.page])]);
  const kind = known.get(key) ?? automationVariableKind(value, properties, before, automationFormulaFault(value.expression, properties, before) !== null);
  known.set(key, kind);
  return kind;
}

/** A formula as its editor shows it: properties and the names it runs with by their own names, as its chips say them. */
export function automationFormulaShown(expression: string, names: readonly FormulaScopeName[], properties: readonly DbProperty[]) {
  return formulaPieces(expression, (name) => {
    const property = properties.find((candidate) => candidate.name === name);
    return property ? { name: property.name, type: property.type } : undefined;
  }, names).map((piece) => piece.chip ? piece.chip.name : piece.text).join("");
}

/**
 * A page button's page's own fields: "제목" — "Page Name" in a formula — then its maker
 * and when, its last editor and when, the server reading the same names
 * (interactive_automation_button_page.go).
 */
function automationOwnPageFields(t: TFunction): NonNullable<FormulaScopeName["fields"]> {
  const fields: NonNullable<FormulaScopeName["fields"]>[number][] = [{
    property: { id: "page:title", databaseId: "", name: "Page Name", type: "title", config: {}, position: 0 }, label: t("databaseView:thisPageFields.pageName") }];
  for (const pageField of FORMULA_PAGE_FIELDS) fields.push({ property: formulaPageFieldProperty(pageField, ""), label: automationPageFieldLabel(t, pageField) });
  return fields;
}

const PAGE_FIELD_LABELS: Record<FormulaPageField["type"], string> = {
  created_by: "createdBy", created_time: "createdTime", last_edited_by: "lastEditedBy", last_edited_time: "lastEditedTime",
};

/** A page's maker, when it was made and its last edit's, as words name them; a formula keeps the name it reads them by ("Created By"). */
export const automationPageFieldLabel = (t: TFunction, field: FormulaPageField) => t(`databaseView:thisPageFields.${PAGE_FIELD_LABELS[field.type]}`);

