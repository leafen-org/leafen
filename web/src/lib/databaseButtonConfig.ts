import type { GraphProperty } from "@/contentGraphWire.generated";
import { buttonStepsRead } from "@/lib/automationStepsRead";
import type { AutomationAction } from "@/lib/types";

type ButtonLabelled = { name: string; config?: unknown };
type ButtonLabelConfig = { buttonLabel?: unknown; buttonLabelGiven?: unknown; formerNames?: unknown };

/**
 * The name a button was given in its automation's head, apart from its
 * property's, "" for none. One not marked as given (buttonLabelGiven) that
 * says what its property is or was called was never given: each button once
 * kept the name its property had as it was made. The server reads it the same
 * way (database_button_label.go).
 */
function givenButtonLabel({ name, config }: ButtonLabelled): string {
  const { buttonLabel, buttonLabelGiven, formerNames } = (config ?? {}) as ButtonLabelConfig;
  if (typeof buttonLabel !== "string" || !buttonLabel.trim()) return "";
  if (buttonLabelGiven !== true && (buttonLabel === name || (Array.isArray(formerNames) && formerNames.includes(buttonLabel)))) return "";
  return buttonLabel;
}

/**
 * The name a database button shows: the one it was given in its automation's
 * head (that head names the button, never the column), and until then its
 * property's own as it is now, so a column renamed or copied takes its buttons
 * with it.
 */
export function databaseButtonLabel(property: ButtonLabelled): string {
  return givenButtonLabel(property) || property.name;
}

/** A button's config given a name of its own. */
export function buttonConfigNamed<Config extends object>(config: Config, label: string) {
  return { ...config, buttonLabel: label, buttonLabelGiven: true };
}

/** A button's settings with the name it was given and no other, read as its property `was`, before a write renames it. */
export function withButtonLabelSettled<Property extends ButtonLabelled & { type: string }>(next: Property, was: ButtonLabelled = next): Property {
  const { buttonLabel, buttonLabelGiven, ...config } = (next.config ?? {}) as ButtonLabelConfig;
  if (next.type !== "button" || (buttonLabel === undefined && buttonLabelGiven === undefined)) return next;
  const label = givenButtonLabel(next) && (buttonLabelGiven === true || buttonLabel !== was.name) ? String(buttonLabel) : "";
  return { ...next, config: label ? buttonConfigNamed(config, label) : config };
}

/** A database button's actions, as its config's document keeps them. */
export function databaseButtonActions(property: { config?: unknown }): AutomationAction[] {
  return buttonStepsRead((property.config as { button?: unknown } | undefined)?.button);
}

/**
 * A database button's config with its actions stored as the versioned
 * document the server runs. The document's label is the button's name, as
 * the button shows it; no actions leave no document.
 */
export function databaseButtonConfig(
  property: Pick<GraphProperty, "id" | "name" | "config">,
  actions: AutomationAction[],
): Record<string, unknown> {
  const { button: _previous, actions: _actions, ...config } = property.config;
  return actions.length === 0
    ? config
    : { ...config, button: { version: 1, label: databaseButtonLabel(property).trim() || property.id, actions } };
}
