import type { GraphProperty } from "@/contentGraphWire.generated";
import type { AutomationAction } from "@/lib/types";

/**
 * The name a database button shows, as Notion's: the one given in its
 * automation's head, apart from the property's name (seen 2026-12-06 — that
 * head named the button, never the column), and the property's own name until
 * one is given.
 */
export function databaseButtonLabel(property: { name: string; config?: unknown }): string {
  const label = (property.config as { buttonLabel?: unknown } | undefined)?.buttonLabel;
  return typeof label === "string" && label.trim() ? label : property.name;
}

/** A database button's actions, as its config's document keeps them. */
export function databaseButtonActions(property: Pick<GraphProperty, "config">): AutomationAction[] {
  const document = property.config.button as { actions?: unknown } | undefined;
  return Array.isArray(document?.actions) ? document.actions as AutomationAction[] : [];
}

/**
 * A database button's config with its actions stored as the versioned
 * document the server runs. The document's label is the property's name, as
 * the button shows; no actions leave no document.
 */
export function databaseButtonConfig(
  property: Pick<GraphProperty, "id" | "name" | "config">,
  actions: AutomationAction[],
): Record<string, unknown> {
  const { button: _previous, actions: _actions, ...config } = property.config;
  return actions.length === 0
    ? config
    : { ...config, button: { version: 1, label: property.name.trim() || property.id, actions } };
}
