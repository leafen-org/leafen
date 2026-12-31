import type { ComponentProps } from "react";
import { useTranslation } from "react-i18next";
import { AutomationActionCard } from "./AutomationActionCard";
import { AutomationActionIcon } from "./AutomationActionIcon";
import type { AutomationActionType } from "./automationActionModel";

/**
 * A step that uses a property closed to its reader: its kind's mark, and that it does. It moves and goes as the others
 * do, and stays as it is kept otherwise, so it has no "편집" and no "복제". One closed because it isn't its reader's to
 * change (withoutEdit) goes by its kind's name.
 */
export function AutomationClosedStep({ type, withoutEdit, ...card }: { type: AutomationActionType; withoutEdit?: boolean }
  & Pick<ComponentProps<typeof AutomationActionCard>, "id" | "owner" | "index" | "count" | "types" | "menu" | "onMove" | "onRemove" | "onAdd">) {
  const { t } = useTranslation("databaseView");
  return <AutomationActionCard {...card} title={withoutEdit ? t(`actionTypes.${type}`).replace(/…$/u, "") : t("closedAction")} fixed icon={<AutomationActionIcon type={type} warn={false} />}>{null}</AutomationActionCard>;
}
