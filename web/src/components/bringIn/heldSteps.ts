import type { HeldOnPage } from "@/bringInWire.generated";
import { heldIdOf, readPageHeld } from "@/lib/heldThings";
import { automationStepsRead } from "@/lib/automationStepsRead";
import type { AutomationAction } from "@/lib/types";
import type { Session } from "@/types";
import { askHeld, type HeldAnswer } from "./HeldAsk";

/** The held things the steps of a button or an automation name, those of the buttons they put on a page not. */
export function heldStepsOf(document: unknown): string[] {
  const actions = (document as { actions?: unknown } | null | undefined)?.actions;
  return Array.isArray(actions) ? actions.map((step) => heldIdOf(step as { held?: unknown })).filter(Boolean) : [];
}

/**
 * A page button's steps with each that was turned on as it was, for its
 * settings: the page names it by its ID, and what it was is asked for apart
 * (lib/heldThings.ts). Given back unchanged, it stays the one that came in.
 */
export function heldStepsShown(actions: readonly AutomationAction[], things: ReadonlyMap<string, HeldOnPage>): AutomationAction[] {
  return actions.map((action) => {
    const id = heldIdOf(action), thing = id ? things.get(id) : undefined;
    if (!thing) return action;
    const held = { id, to: thing.thing.to ?? [], state: thing.thing.state as string };
    return thing.value ? { ...automationStepsRead([{ ...thing.value, id: action.id }])[0], held } as AutomationAction : { ...action, held };
  });
}

/**
 * Asks about the steps of a button that came in turned off, as it is pressed:
 * those its document names where the presser reads them, else every one the
 * page has for them to be told of.
 */
export async function askHeldSteps(session: Session, pageId: string, document: unknown, given: { name?: string; kind?: "button" | "automation" } = {}): Promise<HeldAnswer> {
  const ids = new Set(heldStepsOf(document));
  let things: HeldOnPage[] = [];
  try {
    things = (await readPageHeld(session, pageId)).filter(({ thing }) => thing.what === "sends" && (!ids.size || ids.has(thing.id)));
  } catch { /* told as one nobody here may turn on */ }
  // Whoever may not change the button isn't told which of its steps it is.
  if (!ids.size) things = things.slice(0, 1).map((thing) => ({ ...thing, mayOpen: false }));
  return askHeld(session, pageId, things.length ? things : [NOT_TOLD], given);
}

const NOT_TOLD: HeldOnPage = {
  thing: { id: "", what: "sends", state: "shut", name: "", where: "", at: "", same: 1 }, bringIn: "", blockId: "", mayOpen: false,
};
