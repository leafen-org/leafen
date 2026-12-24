import type { AutomationAction, AutomationPropertyChange, AutomationValueExpression, ButtonTemplateBlock } from "@/lib/types";

/** A value nothing was chosen for — a formula, a variable or a property not named among them; the empty value that clears a property is one chosen. */
function valueUnset(value: AutomationValueExpression) {
  switch (value.kind) {
    case "literal": return value.value === undefined;
    case "formula": return !value.expression.trim();
    case "variable": return !value.name.trim();
    case "trigger_property": return !value.propertyId.trim();
    default: return false;
  }
}

const lineUnset = (line: AutomationPropertyChange) => !line.propertyId || valueUnset(line.value);
const blockUnset = (block: ButtonTemplateBlock): boolean => !block.type || Boolean(block.children?.some(blockUnset));

/**
 * Whether a step holds something never set that its own problems don't name
 * (automationActionProblem): what a step written without one of its fields
 * reads as (automationStepsRead), which the server doesn't run. A person's
 * own new step has each of these from the start.
 */
export function automationStepUnset(action: AutomationAction): boolean {
  switch (action.type) {
    case "define_variables": return !action.variables.length || action.variables.some((variable) => !variable.name.trim() || valueUnset(variable.value));
    case "edit_property": return valueUnset(action.value);
    case "insert_blocks": return !action.sourceBlockId && (!action.blocks?.length || action.blocks.some(blockUnset));
    case "add_page": return typeof action.title !== "string" && valueUnset(action.title) || Boolean(action.properties?.some(lineUnset));
    case "edit_pages":
    case "archive_pages":
      return Array.isArray(action.target.filter.rowIds) && !action.target.limit || action.type === "edit_pages" && action.changes.some(lineUnset);
    case "send_notification":
      return Boolean(action.recipientSources?.some((source) => source.kind === "person_property" && !source.propertyId?.trim()
        || source.kind === "formula" && !source.expression?.trim()));
    case "show_confirmation": return !action.message.trim() && !action.messageFormula?.trim();
    case "run_app_action": return !action.appInstallId || !action.appAction;
    case "set_page_icon":
    case "send_email":
    case "send_webhook":
    case "send_slack":
    case "open_page":
    case "open_form":
    case "open_url":
      return false;
    // A kind of step this app doesn't know.
    default: return true;
  }
}
