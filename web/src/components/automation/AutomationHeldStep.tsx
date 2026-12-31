import type { ComponentProps } from "react";
import { useTranslation } from "react-i18next";
import { siteNamed } from "@/components/bringIn/addressSite";
import type { AutomationAction } from "@/lib/types";
import { AutomationActionCard } from "./AutomationActionCard";
import { AutomationActionIcon } from "./AutomationActionIcon";
import styles from "./automationActionEditor.module.css";

/** Whether a step came in turned off and is still: what it was isn't here to edit. */
export function heldStepOff(action: AutomationAction): boolean {
  const { held } = action;
  return typeof held === "string" ? held !== "" : Boolean(held) && held?.state !== "open";
}

/**
 * A step that came in turned off with an import: its kind and the site it goes to. Pressing the button, or turning the
 * automation on, asks about it; here it moves and goes as the others do, and can be given settings of one's own.
 */
export function AutomationHeldStep({ action, onFill, ...card }: { action: AutomationAction; onFill(): void }
  & Pick<ComponentProps<typeof AutomationActionCard>, "id" | "owner" | "index" | "count" | "types" | "menu" | "onMove" | "onRemove" | "onAdd">) {
  const { t } = useTranslation(["heldThings", "databaseView"]);
  const type = t(`databaseView:actionTypes.${action.type}`).replace(/…$/u, "");
  const held = typeof action.held === "object" ? action.held : null;
  const sites = [...new Set((held?.to ?? []).map(siteNamed))].join(", ");
  const blank = held?.state === "blank";
  return <AutomationActionCard {...card} fixed icon={<AutomationActionIcon type={action.type} warn={false} />}
    title={blank ? t("heldThings:step.blank", { type }) : sites ? t("heldThings:step.offTo", { type, site: sites }) : t("heldThings:step.off", { type })}>
    <button type="button" className={styles.addButton} onClick={onFill} data-held-step-fill>{t(blank ? "heldThings:step.fill" : "heldThings:step.replace")}</button>
  </AutomationActionCard>;
}
