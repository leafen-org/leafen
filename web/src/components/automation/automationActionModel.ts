import { i18next } from "@/i18n";
import { heldIdOf } from "@/lib/heldThings";
import { newId } from "@/lib/ids";
import { isDatabaseAutomationListedProperty } from "@/components/database/automationPropertyKinds";
import { validAutomationRecipientFormula } from "./automationRecipientFormula";
import { automationValueTypeWrong } from "./automationValueTypes";
import { automationActionFormulaFault, automationActionStepGone, automationCheckedNames } from "./automationFormulaFault";
import { earlierAutomationVariables } from "./automationFormulaNames";
import type { FormulaScopeName } from "@/components/database/formulaEditorModel";
import { publicWebAddress } from "@/lib/publicWebAddress";
import type { AutomationAction, AutomationValueExpression, DbProperty, DbView, Page } from "@/lib/types";
import { admitAutomationDocument, admitAutomationEditorInputs, type AutomationEditorBounds } from "./automationActionBudget";
import { addedPageStepDropped } from "./automationStepResults";
import { automationStepsRead } from "@/lib/automationStepsRead";
import { automationNumberUnread, automationStepUnset } from "./automationStepUnset";
import { interactiveAutomationWebhookApiVersions } from "@/interactiveAutomationWire.generated";

export type AutomationEditorSurface =
  | "database_button"
  | "page_button"
  | "event_automation"
  | "schedule_automation";

export type AutomationActionType = AutomationAction["type"];

// Five webhook actions to an automation, and twenty people
// picked by name to notify.
export const MAX_WEBHOOK_ACTIONS = 5;
export const MAX_RECIPIENTS = 20;
// A new webhook sends its page as the public API's newest version gives it; one saved before it could say, as the oldest here.
export const NEWEST_WEBHOOK_API_VERSION = interactiveAutomationWebhookApiVersions.at(-1);
export const webhookApiVersion = (action: { apiVersion?: string }) => action.apiVersion ?? interactiveAutomationWebhookApiVersions[0];
const WEBHOOK_HEADER_NAME = /^[!#$%&'*+\-.^_`|~0-9A-Za-z]+$/;
const WEBHOOK_RESERVED_HEADERS = new Set([
  "connection",
  "content-length",
  "content-type",
  "host",
  "idempotency-key",
  "transfer-encoding",
  "x-leafen-automation-delivery",
]);

// Made in this order, which a search in "+ 새 작업" keeps; listed whole they stand in their parts (automationActionParts).
const BUTTON_ACTION_TYPES: AutomationActionType[] = [
  "edit_property",
  "add_page",
  "edit_pages",
  "set_page_icon",
  "send_notification",
  "send_email",
  "send_webhook",
  "archive_pages",
  "show_confirmation",
  "open_page",
  "open_form",
  "open_url",
  "send_slack",
  "define_variables",
];

const EVENT_ACTION_TYPES: AutomationActionType[] = [
  "edit_property",
  "add_page",
  "edit_pages",
  "set_page_icon",
  "send_notification",
  "send_email",
  "send_webhook",
  "archive_pages",
  "send_slack",
  "define_variables",
];

/** The steps that write the page an action ran for: its property ("속성 편집…") and its icon ("페이지 아이콘 편집…"). */
export const TRIGGER_PAGE_TYPES: ReadonlySet<AutomationActionType> = new Set(["edit_property", "set_page_icon"]);

export function automationActionTypesForSurface(surface: AutomationEditorSurface) {
  // A page's button and a schedule have no page of their own to edit or give an icon.
  if (surface === "page_button") return ["insert_blocks" as const, ...BUTTON_ACTION_TYPES.filter((type) => !TRIGGER_PAGE_TYPES.has(type))];
  if (surface === "database_button") return BUTTON_ACTION_TYPES;
  if (surface === "schedule_automation") return EVENT_ACTION_TYPES.filter((type) => !TRIGGER_PAGE_TYPES.has(type));
  return EVENT_ACTION_TYPES;
}

export function defaultPropertyValue(property?: DbProperty): AutomationValueExpression {
  // A date starts empty, "Date 지우기" until a value is chosen.
  if (property?.type === "date") return { kind: "literal", value: null };
  if (property?.type === "checkbox") return { kind: "literal", value: false };
  if (property?.type === "multi_select" || property?.type === "person" || property?.type === "relation") {
    return { kind: "literal", value: [] };
  }
  if (property?.type === "number" || property?.type === "select" || property?.type === "status" || property?.type === "place") {
    return { kind: "literal", value: null };
  }
  if (property?.type === "verification") {
    return { kind: "literal", value: { state: "unverified" } };
  }
  return { kind: "literal", value: "" };
}

/**
 * A page line's value as the line is added (a page added, pages edited): a
 * checkbox's set to nothing yet, its field saying "선택…"; any other's as an action's.
 */
export function defaultLineValue(property?: DbProperty): AutomationValueExpression {
  return property?.type === "checkbox" ? { kind: "literal", value: null } : defaultPropertyValue(property);
}

/**
 * Where a property stands in an automation's property lists ("속성 편집...",
 * a page's "속성 편집 ⌄", a line's property and the properties "+ 새 조건"
 * offers): the name first, then the rest by name, character by character —
 * not where they stand in the database.
 */
export function automationPropertyOrder(a: DbProperty, b: DbProperty) {
  return Number(b.type === "title") - Number(a.type === "title") || (a.name < b.name ? -1 : a.name > b.name ? 1 : 0);
}

export function databasePages(pages: readonly Page[]) {
  return pages.filter((page) => page.kind === "database" && !page.inTrash);
}

export function newAutomationEditorAction(
  type: AutomationActionType,
  {
    properties,
    pages,
    views,
    database,
  }: {
    properties: readonly DbProperty[];
    pages: readonly Page[];
    views: readonly DbView[];
    database?: Page; // the actions' own, as AutomationActionEditor decides it; none for a page's button
  },
  bounds: AutomationEditorBounds,
): AutomationAction {
  admitAutomationEditorInputs([], properties, pages, views, bounds);
  const property = properties.find(isDatabaseAutomationListedProperty);
  if (type === "edit_property") {
    return {
      id: newId(),
      type,
      target: "trigger_page",
      propertyId: property?.id ?? "",
      value: defaultPropertyValue(property),
    };
  }
  if (type === "insert_blocks") {
    return {
      id: newId(),
      type,
      target: "trigger_page",
      blocks: [{ type: "paragraph", content: { text: "" } }],
    };
  }
  // Where pages are added or edited starts unchosen, "데이터 소스 선택", in
  // a database's automation, a button property and a page's
  // button.
  if (type === "add_page") {
    return {
      id: newId(),
      type,
      target: "database",
      databaseId: "",
      title: "",
    };
  }
  if (type === "edit_pages") {
    return {
      id: newId(),
      type,
      target: { type: "database", databaseId: "", filter: { conjunction: "and", filters: [], groups: [] }, timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone },
      changes: [],
    };
  }
  // "보관 [데이터 소스 선택 ⌄]" until its pages are named.
  if (type === "archive_pages") {
    return {
      id: newId(),
      type,
      target: { type: "database", databaseId: "", filter: { conjunction: "and", filters: [], groups: [] }, timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone },
    };
  }
  if (type === "set_page_icon") return { id: newId(), type, target: "trigger_page", icon: "", iconType: "" }; // "아이콘 [☺]" until chosen.
  if (type === "define_variables") {
    return {
      id: newId(),
      type,
      // "변수 1" in words.
      variables: [{ name: i18next.t("databaseView:variableDefaultName", { number: 1 }), value: { kind: "literal", value: "" } }],
    };
  }
  // Whom it notifies starts unchosen, "받는 사람 선택 ⌄".
  if (type === "send_notification") return { id: newId(), type, recipientIds: [], message: "" };
  if (type === "send_email") {
    return { id: newId(), type, recipientEmail: "", subject: "", message: "" };
  }
  if (type === "send_webhook") {
    return { id: newId(), type, url: "", propertyIds: [], headers: [], apiVersion: NEWEST_WEBHOOK_API_VERSION };
  }
  if (type === "send_slack") {
    return { id: newId(), type, connectionId: "", channelId: "", message: "" };
  }
  if (type === "run_app_action") {
    return { id: newId(), type, appInstallId: "", appAction: "", appInput: {} };
  }
  if (type === "show_confirmation") {
    // In the reader's language, "계속" and "취소".
    return {
      id: newId(),
      type,
      message: i18next.t("databaseView:confirmationDefaults.message"),
      confirmLabel: i18next.t("databaseView:confirmationDefaults.confirm"),
      cancelLabel: i18next.t("databaseView:confirmationDefaults.cancel"),
    };
  }
  if (type === "open_page") {
    return { id: newId(), type, pageId: pages.find((page) => !page.inTrash)?.id ?? "" }; // where it opens comes with its target
  }
  if (type === "open_form") {
    // Its own database's form, as its list offers that database's first (AutomationOpenTargetPicker).
    const own = database ? views.filter((view) => view.databaseId === database.id) : [];
    return { id: newId(), type, databaseId: database?.id ?? "", viewId: (own.find((view) => view.type === "form") ?? own[0])?.id ?? "" };
  }
  return { id: newId(), type: "open_url", url: "" };
}

function expressionValid(value: AutomationValueExpression, knownVariables: ReadonlySet<string>) {
  if (value.kind === "formula") return Boolean(value.expression.trim());
  if (value.kind === "variable") return knownVariables.has(value.name);
  if (value.kind === "trigger_property") return Boolean(value.propertyId);
  return true;
}

export function automationEditorActionsValid(
  actions: readonly AutomationAction[],
  surface: AutomationEditorSurface,
  bounds: AutomationEditorBounds,
  properties: readonly DbProperty[] = [],
  /** False on a server whose mail isn't set up: an email step can't run there (AutomationEmailFields says so). */
  serverMail = true,
) {
  if (!serverMail && actions.some((action) => action.type === "send_email")) return false;
  // A step naming an add step that isn't before it is unset (automationStepResults.ts).
  if (actions.some((_, index) => addedPageStepDropped(actions, index))) return false;
  try {
    admitAutomationEditorInputs(actions, [], [], [], bounds);
  } catch {
    return false;
  }
  if (actions.length === 0 || actions.length > 20) return false;
  if (actions.filter((action) => action.type === "send_webhook").length > MAX_WEBHOOK_ACTIONS) {
    return false;
  }
  // An app's action may join any surface's actions (Leafen).
  const allowed = new Set<AutomationActionType>([...automationActionTypesForSurface(surface), "run_app_action"]);
  const knownVariables = new Set<string>();
  for (const action of actions) {
    if (!allowed.has(action.type)) return false;
    // A formula its editor names a problem in holds it back, as does a relation to the page of a step not before it.
    const names = automationCheckedNames(surface, earlierAutomationVariables(actions, actions.indexOf(action)), properties);
    if (automationActionFormulaFault(action, properties, names) || automationActionStepGone(action, properties, names)) return false;
    if (action.type === "define_variables") {
      if (!action.variables.length) return false;
      for (const variable of action.variables) {
        if (!variable.name.trim() || knownVariables.has(variable.name) || !expressionValid(variable.value, knownVariables)) {
          return false;
        }
        knownVariables.add(variable.name);
      }
      continue;
    }
    if (action.type === "edit_property") {
      if (!action.propertyId || !expressionValid(action.value, knownVariables) || automationStepUnset(action) || automationNumberUnread(action, properties)) return false;
      if (automationValueTypeWrong(action.value, properties.find((property) => property.id === action.propertyId), properties)) return false;
    } else if (action.type === "insert_blocks") {
      if (!action.blocks?.length && !action.sourceBlockId) return false;
    } else if (action.type === "add_page") {
      // A page may be added untitled: the database alone is asked for.
      const titleValid = typeof action.title === "string" || expressionValid(action.title, knownVariables);
      if (!action.databaseId || !titleValid) return false;
    } else if (action.type === "edit_pages") {
      if (!action.target.databaseId || Array.isArray(action.target.filter.rowIds) && (!action.target.limit || action.target.limit < 1 || action.target.limit > 100) || !action.changes.length) {
        return false;
      }
      if (action.changes.some((change) => !change.propertyId || !expressionValid(change.value, knownVariables))) {
        return false;
      }
    } else if (action.type === "archive_pages") {
      // A schedule sets off no page to archive (database_automation_validation.go).
      if (!action.target.databaseId || action.target.type === "this_page" && surface === "schedule_automation"
        || Array.isArray(action.target.filter.rowIds) && (!action.target.limit || action.target.limit < 1 || action.target.limit > 100)) {
        return false;
      }
    } else if (action.type === "set_page_icon") { if (!action.icon || !action.iconType) return false;
    } else if (action.type === "send_notification") {
      const count = action.recipientIds.length + (action.recipientSources?.length ?? 0);
      if (!count || count > 20 || !automationMessageWritten(action)) return false;
      if (action.recipientSources?.some(source =>
        (source.kind === "formula" && !validAutomationRecipientFormula(source.expression, properties))
        || (source.kind === "person_property" && !source.propertyId.trim()))) return false;
    } else if (action.type === "send_email") {
      if (!emailAddressValid(action.recipientEmail) || !action.subject.trim() || !automationMessageWritten(action)) {
        return false;
      }
    } else if (action.type === "send_webhook") {
      if (!publicWebAddress(action.url) || !webhookHeadersValid(action.headers)) return false;
      if (surface !== "event_automation" && action.propertyIds.length > 0) return false;
      if (new Set(action.propertyIds).size !== action.propertyIds.length) return false;
    } else if (action.type === "send_slack") {
      if (!action.connectionId.trim() || !action.channelId.trim() || !automationMessageWritten(action)) return false;
    } else if (action.type === "run_app_action") {
      if (automationStepUnset(action)) return false;
    } else if (action.type === "show_confirmation") {
      if (
        (action.title !== undefined && !action.title.trim())
        || !automationMessageWritten(action)
        || !action.confirmLabel.trim()
        || !action.cancelLabel.trim()
      ) return false;
    } else if (action.type === "open_page") {
      if (!action.pageId && !action.target) return false;
    } else if (action.type === "open_form") {
      if (!action.databaseId || !action.viewId) return false;
    } else if (!publicHttpUrl(action.url)) {
      return false;
    }
  }
  return true;
}

const PROBLEM = "databaseView:actionProblems";

/**
 * The first thing an action lacks:
 * a locale key, or null when nothing is missing.
 */
export function automationActionProblem(
  action: AutomationAction, properties?: readonly DbProperty[],
  /** The names its formulas run with (automationCheckedNames): given, a formula that can't run is named too. */
  names?: readonly FormulaScopeName[],
  /** The actions it is among: given, an edit naming an add step not before it lacks that step (automationStepResults.ts). */
  actions?: readonly AutomationAction[],
): string | null {
  // One closed to its reader isn't theirs to mend: a run of it says so (buttonPropertyClosed).
  if (action.closed) return null;
  // Nor is one that came in turned off, which a press asks about (heldSteps.ts).
  if (heldIdOf(action)) return null;
  // A formula its editor names a problem in: "속성 편집"'s says it can't be read or has a
  // type error, a variable's, a page line's or a message's says so where it stands, its card red once asked for.
  const fault = properties && names ? automationActionFormulaFault(action, properties, names) : null;
  // Something in it was never set, as a step written without a field reads (automationStepsRead).
  const faulty = fault ? `${PROBLEM}.formula` : automationStepUnset(action) ? `${PROBLEM}.unfinished`
    // A relation to the page of a step that isn't before it.
    : properties && names && automationActionStepGone(action, properties, names) ? `${PROBLEM}.relationStep` : null;
  switch (action.type) {
    case "send_notification":
      if (!action.recipientIds.length && !(action.recipientSources ?? []).length || automationStepUnset(action)) return `${PROBLEM}.recipients`;
      return automationMessageWritten(action) ? faulty : `${PROBLEM}.message`;
    case "send_email":
      if (!emailAddressValid(action.recipientEmail)) return `${PROBLEM}.recipients`;
      if (!action.subject.trim()) return `${PROBLEM}.emailSubject`;
      return automationMessageWritten(action) ? faulty : `${PROBLEM}.emailBody`;
    case "send_webhook":
      // What the server won't send to stops the button (2026-11-03: it failed saying nothing).
      if (!publicWebAddress(action.url)) return `${PROBLEM}.webhookUrl`;
      return webhookHeadersValid(action.headers) ? null : `${PROBLEM}.webhookHeader`;
    case "send_slack":
      // Its channel unchosen, then its words.
      if (!action.connectionId.trim() || !action.channelId.trim()) return `${PROBLEM}.slackChannel`;
      return automationMessageWritten(action) ? faulty : `${PROBLEM}.message`;
    case "define_variables":
      return faulty;
    case "add_page":
      if (!action.databaseId) return `${PROBLEM}.addPageTarget`;
      return linesTypeWrong(action.properties ?? [], properties) ? `${PROBLEM}.formulaType` : faulty;
    case "archive_pages":
      return action.target.databaseId ? faulty : `${PROBLEM}.archivePagesTarget`;
    case "set_page_icon": return action.icon && action.iconType ? null : `${PROBLEM}.pageIcon`;
    case "edit_pages":
      if (actions && addedPageStepDropped(actions, actions.findIndex(({ id }) => id === action.id))) return `${PROBLEM}.editPagesStep`;
      if (!action.target.databaseId) return `${PROBLEM}.editPagesTarget`;
      // Its pages chosen with nothing to set on them: a property to edit is still to come.
      if (!action.changes.length) return `${PROBLEM}.editPagesProperty`;
      // A line's formula of a type its property can't take, as "속성 편집"'s.
      return linesTypeWrong(action.changes, properties) ? `${PROBLEM}.formulaType` : faulty;
    case "edit_property":
      if (!action.propertyId) return `${PROBLEM}.property`;
      if (automationNumberUnread(action, properties)) return `${PROBLEM}.numberUnread`;
      if (fault?.parse) return `${PROBLEM}.formulaParse`;
      // A formula of a type its property can't take, or one naming what it doesn't know: "수식에 유형 오류가
      // 있습니다.".
      return fault || properties && automationValueTypeWrong(action.value, properties.find((property) => property.id === action.propertyId), properties)
        ? `${PROBLEM}.formulaType` : faulty;
    case "open_page":
      return action.pageId || action.target ? null : `${PROBLEM}.openTarget`;
    case "open_form":
      return action.databaseId && action.viewId ? null : `${PROBLEM}.openTarget`;
    case "open_url":
      return publicHttpUrl(action.url) ? null : `${PROBLEM}.openTarget`;
    default:
      return faulty;
  }
}

/** Whether a page's line sets a formula of a type its property can't take. */
function linesTypeWrong(changes: readonly { propertyId: string; value: AutomationValueExpression }[], properties?: readonly DbProperty[]) {
  return Boolean(properties) && changes.some((change) => automationValueTypeWrong(change.value,
    properties!.find((property) => property.id === change.propertyId), properties!));
}

// An address alone, as the server reads one (mail.ParseAddress giving back
// what was written): no name, brackets, quotes or second address around it.
function emailAddressValid(value: string) {
  return /^[^\s@<>()",;:\\[\]]+@[^\s@<>()",;:\\[\]]+\.[^\s@<>()",;:\\[\]]+$/u.test(value.trim());
}

/** Whether a webhook's headers are ones the server sends as given (interactive_automation_action_delivery.go). */
function webhookHeadersValid(headers: readonly { name: string; value: string }[]) {
  const names = new Set<string>();
  for (const header of headers) {
    const name = header.name.trim();
    const value = header.value.trim();
    const normalizedName = name.toLowerCase();
    if (
      !name
      || name.length > 128
      || !WEBHOOK_HEADER_NAME.test(name)
      || !value
      || value.length > 2_048
      || value.includes("\r")
      || value.includes("\n")
      || WEBHOOK_RESERVED_HEADERS.has(normalizedName)
      || names.has(normalizedName)
    ) return false;
    names.add(normalizedName);
  }
  return true;
}

export function publicHttpUrl(value: string) {
  try {
    const url = new URL(value);
    return url.protocol === "http:" || url.protocol === "https:";
  } catch {
    return false;
  }
}

const KNOWN_TYPES = new Set<AutomationActionType>(["insert_blocks", ...BUTTON_ACTION_TYPES, "run_app_action"]);

/** An action's name; one of a kind this app doesn't know, written so by another program, is one left to finish. */
export function labelKey(type: AutomationActionType) {
  return KNOWN_TYPES.has(type) ? `databaseView:actionTypes.${type}` : `${PROBLEM}.unfinished`;
}

/** An action's words in the list it is added from ("속성 편집...", "다음으로 알림 전송..."). */
export function menuLabelKey(type: AutomationActionType) {
  return `databaseView:actionMenuTypes.${type}`;
}

// An action's words are written out, or a formula (AutomationMessageField.tsx).
export function automationMessageWritten(action: { message: string; messageFormula?: string }) {
  return Boolean(action.message.trim() || action.messageFormula?.trim());
}

/** The steps an automation's document keeps, as the app reads them (automationStepsRead), a webhook's own body left out. */
export function automationDocumentActions(
  value: unknown,
  bounds: AutomationEditorBounds,
): AutomationAction[] {
  if (!value || typeof value !== "object" || !Array.isArray((value as { actions?: unknown }).actions)) return [];
  admitAutomationDocument(value, bounds);
  return automationStepsRead(structuredClone((value as { actions: unknown[] }).actions)).map((action) => {
    if (action.type !== "send_webhook") return action;
    const { body: _body, ...webhook } = action as AutomationAction & { body?: unknown };
    return webhook as AutomationAction;
  });
}
