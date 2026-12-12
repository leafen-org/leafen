import type { AutomationAction, DbProperty } from "@/lib/types";
import { automationActionProblem, type AutomationEditorSurface } from "./automationActionModel";
import { automationCheckedNames } from "./automationFormulaFault";
import { earlierAutomationVariables } from "./automationFormulaNames";

// Each button's answer, kept per action list and property list as they are drawn: a table draws one per row.
const answers = new WeakMap<readonly AutomationAction[], WeakMap<readonly DbProperty[], string | null>>();
const NO_PROPERTIES: readonly DbProperty[] = [];

/**
 * What the first of a button's actions lacks, as its editor marks it red: a
 * target or a value unset, or a formula that can't run — read against the
 * properties its formulas run with where they are given. A button lacking
 * one is marked "⚠" where it shows (a page's button, a button column's head),
 * and a press on it opens its settings rather than running.
 */
export function automationActionsProblem(
  actions: readonly AutomationAction[], surface: AutomationEditorSurface, properties?: readonly DbProperty[],
): string | null {
  const list = properties ?? NO_PROPERTIES;
  const known = answers.get(actions)?.get(list);
  if (known !== undefined) return known;
  let answer: string | null = null;
  for (const [index, action] of actions.entries()) {
    answer = automationActionProblem(action, properties,
      properties ? automationCheckedNames(surface, earlierAutomationVariables(actions, index), properties) : undefined, actions);
    if (answer) break;
  }
  const byProperties = answers.get(actions) ?? new WeakMap();
  byProperties.set(list, answer);
  answers.set(actions, byProperties);
  return answer;
}
