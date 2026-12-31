import { interactiveAutomationWebhookApiVersions } from "@/interactiveAutomationWire.generated";
import type { AutomationAction } from "@/lib/types";

/**
 * A button's or an automation's steps as the app reads them. What writes them
 * may leave a field out — an agent or another program through the API, an
 * import, an older app — and the server keeps such a step as it was written,
 * one left to finish: a press is refused with the field it lacks
 * (interactive_automation_action.go). Here every step gets the fields its
 * kind has, one left out as it is before anything is chosen, so that its page
 * opens and the step's card says what is still to choose
 * (automationActionProblem) instead of the screen failing on it.
 *
 * What only one thing can fill reads as that, as the server runs it: a step's
 * ID by its place, a page added with no title, the words its spans spell. A
 * value left out is no value at all, `{ kind: "literal" }`, which isn't the
 * empty one that clears a property; pages named by no filter are no pages,
 * never all of them.
 */
export function automationStepsRead(written: unknown): AutomationAction[] {
  if (!Array.isArray(written)) return NO_STEPS;
  const known = readSteps.get(written);
  if (known) return known;
  // Each add step's database, which an edit of the page it adds may leave out.
  const added = new Map<string, string>();
  const steps = listOf(written, (step, index) => {
    const read = stepOf(step, index, added);
    if (read.type === "add_page") added.set(textOf(read.id), textOf(read.databaseId));
    return read;
  }) as unknown as AutomationAction[];
  readSteps.set(written, steps);
  return steps;
}

/** A button's steps, from the document its block or its property keeps; none in one of a version this app doesn't read. */
export function buttonStepsRead(document: unknown): AutomationAction[] {
  if (!isRecord(document) || (document.version ?? 1) !== 1) return NO_STEPS;
  return automationStepsRead(document.actions);
}

type Fields = Record<string, unknown>;

// The same list for the same written one: what is kept per list of steps (automationActionsProblem) is asked for on
// every draw, and a table draws a button in each row.
const readSteps = new WeakMap<readonly unknown[], AutomationAction[]>();
const NO_STEPS: AutomationAction[] = [];

const isRecord = (value: unknown): value is Fields => typeof value === "object" && value !== null && !Array.isArray(value);
const textOf = (value: unknown) => typeof value === "string" ? value : "";
const givenText = (value: unknown) => typeof value === "string" ? value : undefined;
const textsOf = (value: unknown) => Array.isArray(value) && value.every((item) => typeof item === "string") ? value
  : Array.isArray(value) ? value.filter((item) => typeof item === "string") : [];

/** A record with these fields: itself where it has them already, so that a whole step stays the object it is. */
function having(record: Fields, fields: Fields): Fields {
  return Object.keys(fields).every((key) => record[key] === fields[key]) ? record : { ...record, ...fields };
}

/** A list's records, each as it reads: the list itself where all of them are read as written. */
function listOf(value: unknown, read: (item: Fields, index: number) => Fields): Fields[] {
  if (!Array.isArray(value)) return [];
  const items = value.filter(isRecord).map(read);
  return items.length === value.length && items.every((item, index) => item === value[index]) ? value : items;
}

const spansOf = (value: unknown) => Array.isArray(value) ? listOf(value, (span) => having(span, { text: textOf(span.text) })) : undefined;

function valueOf(written: unknown): Fields {
  const value = isRecord(written) ? written : {};
  switch (value.kind) {
    case "literal": return having(value, { spans: spansOf(value.spans) });
    case "execution_time":
    case "execution_date": return value;
    case "formula": return having(value, { expression: textOf(value.expression) });
    case "variable": return having(value, { name: textOf(value.name) });
    case "trigger_property": return having(value, { propertyId: textOf(value.propertyId) });
    default: return { kind: "literal" };
  }
}

const changesOf = (value: unknown) => listOf(value, (change) =>
  having(change, { propertyId: textOf(change.propertyId), value: valueOf(change.value) }));

const blockOf = (block: Fields): Fields => having(block, {
  id: givenText(block.id), type: textOf(block.type), content: block.content === undefined ? undefined : isRecord(block.content) ? block.content : {},
  children: block.children === undefined ? undefined : listOf(block.children, blockOf),
});

// A message's words: written out, one formula with none written out beside it, or spelled by its spans.
function messageOf(step: Fields): Fields {
  const messageSpans = spansOf(step.messageSpans), messageFormula = givenText(step.messageFormula);
  return { messageSpans, messageFormula, message: givenText(step.message)
    ?? (messageFormula ? "" : (messageSpans ?? []).map((span) => textOf(span.text)).join("")) };
}

/** Which pages an edit or an archive names; an edit of the page an earlier step adds is in that step's database. */
function pagesTargetOf(written: unknown, added: ReadonlyMap<string, string>): Fields {
  const target = isRecord(written) ? written : {};
  const step = target.type === "added_page" ? textOf(target.actionId) : "";
  const type = step ? "added_page" : target.type === "this_page" ? "this_page" : "database";
  const databaseId = target.type === "added_page" && !step ? "" : textOf(target.databaseId) || (added.get(step) ?? "");
  return having(target, { type, databaseId,
    filter: isRecord(target.filter) ? target.filter : type === "database" && databaseId ? { rowIds: [] } : {} });
}

const OPENS_IN = new Set<unknown>(["side_peek", "center_peek", "full_page"]);
const RECIPIENT_SOURCES = new Set<unknown>(["execution_actor", "page_creator", "person_property", "formula"]);

function stepOf(written: Fields, index: number, added: ReadonlyMap<string, string>): Fields {
  const step = having(written, { id: textOf(written.id).trim() ? written.id : `step-${index + 1}`, type: textOf(written.type) });
  const onItsPage = { target: step.target ?? "trigger_page" };
  const openIn = OPENS_IN.has(step.openIn) ? step.openIn : undefined;
  switch (step.type) {
    case "define_variables":
      return having(step, { variables: listOf(step.variables, (variable) =>
        having(variable, { name: textOf(variable.name), value: valueOf(variable.value) })) });
    case "edit_property": return having(step, { ...onItsPage, propertyId: textOf(step.propertyId), value: valueOf(step.value) });
    case "insert_blocks":
      return having(step, { ...onItsPage, sourceBlockId: givenText(step.sourceBlockId), blocks: step.blocks === undefined ? undefined : listOf(step.blocks, blockOf) });
    case "add_page":
      return having(step, { target: step.target ?? "database", databaseId: textOf(step.databaseId), templateId: givenText(step.templateId),
        title: isRecord(step.title) ? valueOf(step.title) : textOf(step.title), properties: step.properties === undefined ? undefined : changesOf(step.properties) });
    case "edit_pages": return having(step, { target: pagesTargetOf(step.target, added), changes: changesOf(step.changes) });
    case "archive_pages": return having(step, { target: pagesTargetOf(step.target, added) });
    case "set_page_icon": return having(step, { ...onItsPage, icon: textOf(step.icon), iconType: textOf(step.iconType) });
    case "send_notification":
      return having(step, { recipientIds: textsOf(step.recipientIds),
        recipientSources: step.recipientSources === undefined ? undefined : recipientSourcesOf(step.recipientSources),
        recipientKind: step.recipientKind === "people" || step.recipientKind === "property" ? step.recipientKind : undefined, ...messageOf(step) });
    case "send_email": return having(step, { recipientEmail: textOf(step.recipientEmail), subject: textOf(step.subject), ...messageOf(step) });
    case "send_webhook":
      // One with nothing set yet, as a copy has of a step its maker couldn't read, starts as a new one does.
      return having(step, { url: textOf(step.url), propertyIds: textsOf(step.propertyIds),
        apiVersion: givenText(step.apiVersion) ?? (step.url === undefined ? interactiveAutomationWebhookApiVersions.at(-1) : undefined),
        headers: listOf(step.headers, (header) => having(header, { name: textOf(header.name), value: textOf(header.value) })) });
    case "send_slack": return having(step, { connectionId: textOf(step.connectionId), channelId: textOf(step.channelId), ...messageOf(step) });
    case "show_confirmation":
      return having(step, { title: givenText(step.title), confirmLabel: textOf(step.confirmLabel), cancelLabel: textOf(step.cancelLabel), ...messageOf(step) });
    case "open_page": {
      const names = step.target === "trigger_page" || (isRecord(step.target) && step.target.type === "added_page" && textOf(step.target.actionId) !== "");
      return having(step, { pageId: textOf(step.pageId), target: names ? step.target : undefined, openIn });
    }
    case "open_form": return having(step, { databaseId: textOf(step.databaseId), viewId: textOf(step.viewId), openIn });
    case "open_url": return having(step, { url: textOf(step.url) });
    case "run_app_action":
      return having(step, { appInstallId: textOf(step.appInstallId), appAction: textOf(step.appAction), appInput: isRecord(step.appInput) ? step.appInput : {} });
    default: return step;
  }
}

const recipientSourcesOf = (value: unknown) => {
  const known = Array.isArray(value) && value.every((source) => isRecord(source) && RECIPIENT_SOURCES.has(source.kind)) ? value
    : Array.isArray(value) ? value.filter((source) => isRecord(source) && RECIPIENT_SOURCES.has(source.kind)) : [];
  return listOf(known, (source) => source.kind === "person_property" ? having(source, { propertyId: textOf(source.propertyId) })
    : source.kind === "formula" ? having(source, { expression: textOf(source.expression) }) : source);
};
