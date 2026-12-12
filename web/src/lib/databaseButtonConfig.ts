import type { GraphProperty } from "@/contentGraphWire.generated";
import type { AutomationAction } from "@/lib/types";

/**
 * The name a database button shows: the one given in its automation's head,
 * apart from the property's name (that head names the button, never the
 * column), and the property's own name until one is given.
 */
export function databaseButtonLabel(property: { name: string; config?: unknown }): string {
  const label = (property.config as { buttonLabel?: unknown } | undefined)?.buttonLabel;
  return typeof label === "string" && label.trim() ? label : property.name;
}

/**
 * A property as saved with its button's name kept apart from its own, as the
 * server keeps it: one becoming a button takes the property's name then, and
 * a button renamed or saved without a name of its own keeps the one it showed,
 * so renaming the column leaves the words on its buttons.
 */
export function withButtonLabelKept(next: GraphProperty, current: readonly GraphProperty[]): GraphProperty {
  const own = (next.config as { buttonLabel?: unknown } | undefined)?.buttonLabel;
  if (next.type !== "button" || (typeof own === "string" && own.trim())) return next;
  const was = current.find(({ id }) => id === next.id);
  const label = was?.type === "button" ? databaseButtonLabel(was) : next.name;
  return label.trim() ? { ...next, config: { ...next.config, buttonLabel: label } } : next;
}

/** A database button's actions, as its config's document keeps them. */
export function databaseButtonActions(property: Pick<GraphProperty, "config">): AutomationAction[] {
  const document = property.config.button as { actions?: unknown } | undefined;
  return Array.isArray(document?.actions) ? document.actions as AutomationAction[] : [];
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
