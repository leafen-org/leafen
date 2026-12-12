import type { AutomationAction } from "@/lib/types";

/** Every variable name an automation's actions define, in order. */
export function automationVariableNamesOf(actions: readonly AutomationAction[]) {
  return actions.flatMap((action) => (action.type === "define_variables" ? action.variables.map((variable) => variable.name) : []));
}

/**
 * The first "변수 N" from 1 that no variable of the automation is named — a
 * new "변수 정의" action's first, "다른 변수 정의..." and "복제" alike — as
 * numbered across all its actions.
 */
export function freshAutomationVariableName(taken: readonly string[], nameOf: (number: number) => string) {
  let number = 1;
  while (taken.includes(nameOf(number))) number += 1;
  return nameOf(number);
}
