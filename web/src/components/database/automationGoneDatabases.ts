"use client";

import { useMemo } from "react";
import type { AutomationAction, DatabaseAutomationDefinition, Page } from "@/lib/types";
import { automationDocumentActions } from "@/components/automation/automationActionModel";
import { useAutomationTargetDatabases } from "@/components/automation/automationTargetDatabases";
import { databaseAutomationEditorBounds } from "./databaseAutomationPanelModel";

function storedActions(automation: DatabaseAutomationDefinition): AutomationAction[] {
  try {
    return automationDocumentActions(automation.actionDocument, databaseAutomationEditorBounds);
  } catch {
    return [];
  }
}

/**
 * The databases a list's automations add pages to or edit that are there no
 * more for whoever reads the list — in the trash, deleted, or not one they may
 * change — read as each step's card reads its own (useAutomationTargetDatabases):
 * an automation naming one reads invalid in the list the moment it goes, as one
 * naming a deleted property does (databaseAutomationBroken).
 */
export function useAutomationGoneDatabases(
  automations: readonly DatabaseAutomationDefinition[],
  pages: readonly Page[],
): ReadonlySet<string> {
  const actions = useMemo(() => automations.flatMap(storedActions), [automations]);
  const { targets } = useAutomationTargetDatabases(actions, pages);
  return useMemo(() => new Set(Object.keys(targets).filter((id) => targets[id] === null)), [targets]);
}
