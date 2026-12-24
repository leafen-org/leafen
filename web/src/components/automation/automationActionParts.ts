import { listInParts, type ListPart, type MenuSection } from "../../../../shared-web/src/menuOrder";
import type { MenuPartName } from "../MenuPartTitle";
import type { AutomationActionType } from "./automationActionModel";

// How "+ 새 작업" lists its steps, an automation's and a button's alike:
// telling someone, changing and adding pages, what only a button does —
// opening something, asking first —, what is seldom used, archiving last. A
// list shows the steps it has; a search finds them in one list, in the order
// they are made (automationActionTypesForSurface).

const STEP_PARTS = [
  { title: "tell", items: ["send_notification", "send_email", "send_slack"] },
  { title: "change", items: ["edit_property", "edit_pages", "insert_blocks", "add_page"] },
  { items: ["open_page", "open_form", "open_url"] },
  { items: ["show_confirmation"] },
  { items: ["set_page_icon", "define_variables", "send_webhook", "run_app_action"] },
  { items: ["archive_pages"] },
] as const satisfies readonly ListPart<AutomationActionType, MenuPartName>[];

// A step added to the product is given its part above first: one left out doesn't compile.
type AllPlaced<Left extends never> = Left;
export type EveryStepPlaced = AllPlaced<Exclude<AutomationActionType, (typeof STEP_PARTS)[number]["items"][number]>>;

/** A step a list offers, by its words. */
export type AutomationActionOffer = { type: AutomationActionType; label: string };
export type AutomationActionPart = MenuSection<AutomationActionOffer, MenuPartName>;

/** The steps a list offers, in their parts. */
export function automationActionParts(offers: readonly AutomationActionOffer[]): AutomationActionPart[] {
  return listInParts<AutomationActionOffer, AutomationActionType, MenuPartName>(STEP_PARTS, offers, ({ type }) => type);
}

/** How many of its 29px lines the list is tall: its rows, each part's name and the line between two. */
export function automationActionLines(parts: readonly AutomationActionPart[]) {
  return parts.reduce((lines, part, index) => lines + part.rows.length + (part.title ? 1 : 0) + (index > 0 ? 0.3 : 0), 0);
}
