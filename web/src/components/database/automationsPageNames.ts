import { useContext, useMemo } from "react";
import { AutomationRelationRowsContext } from "@/components/automation/automationRelationRows";
import { pageNamedTitle } from "@/components/page/PageNamed";
import { usePageNames } from "@/lib/pageNames";
import type { DatabaseAutomationDefinition, DbProperty } from "@/lib/types";
import { triggerChosen } from "./automationTriggerConditions";
import { triggerDraftFromAutomation } from "./databaseAutomationPanelModel";
import { useRelationPagesNamedIn } from "./relationPagesNamed";

/**
 * What the pages the relation conditions of a list's automations name are
 * called in its lines (databaseAutomationSummary), by a page's database and
 * its ID, all of them read together.
 */
export function useAutomationsPageNames(automations: readonly DatabaseAutomationDefinition[], properties: readonly DbProperty[]) {
  const names = usePageNames();
  const asked = useMemo(() => {
    const ids: Record<string, string[]> = {};
    for (const automation of automations) {
      const trigger = triggerDraftFromAutomation(automation);
      if (trigger.type !== "events") continue;
      for (const condition of trigger.conditions) {
        const property = condition.type === "property_edited" ? properties.find(({ id }) => id === condition.propertyId) : undefined;
        if (property?.type !== "relation" || condition.type !== "property_edited") continue;
        (ids[property.config?.relationDatabaseId ?? property.databaseId] ??= []).push(...(triggerChosen(condition.value) ?? []).map(String));
      }
    }
    return ids;
  }, [automations, properties]);
  const named = useRelationPagesNamedIn(useContext(AutomationRelationRowsContext), asked);
  return (dataSourceId: string, id: string) => pageNamedTitle(named(dataSourceId, id), names);
}
