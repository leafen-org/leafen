import type { ReactNode } from "react";
import type { GraphDataSource, GraphProperty, GraphRow } from "@/contentGraph";
import { CardPageContentContext, type CardPageContent } from "@/lib/cardPageContent";
import type { NativeTableProductAdapter } from "@/lib/nativeTableProductAdapter";
import { AutomationRelationRowsContext } from "@/components/automation/automationRelationRows";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import { RowNameWriterContext, useRowNameWriter } from "./rowNameTyped";
import {
  DatabaseDocsRowsContext, DatabaseGoalRowsContext, DatabaseMeetingRowsContext, DatabaseOwnUntitledNameContext, DatabaseProjectRowsContext,
  DatabaseRowTemplateNameContext, DatabaseSprintRowsContext, DatabaseTaskRolePropertiesContext, DatabaseTaskRowsContext,
} from "./untitledRowName";

/**
 * What a database's view tells the cells, cards and pages under it of its
 * rows: whether they are tasks, sprints, projects, meetings, docs or goals, the
 * task properties that keep their type, the name its untitled pages go by,
 * where its cards read their pages' content, what writes a row's name typed
 * on its card (rowNameTyped.ts), and the rows it holds of its own database and
 * those its relations reach, which its automations' and buttons' relations
 * pick from (AutomationRelationRowsContext).
 */
export function DatabaseRowKindProviders({ source, tasks, lockedRoles, rowTemplateName, cardPageContent, rows, properties, tableAdapter, rowsByDatabase, children }: {
  source: GraphDataSource;
  tasks: boolean;
  lockedRoles: ReadonlySet<string>;
  rowTemplateName: string;
  cardPageContent: CardPageContent | null;
  rows: readonly GraphRow[];
  properties: readonly GraphProperty[];
  tableAdapter: NativeTableProductAdapter | undefined;
  rowsByDatabase: DatabaseFilterSnapshot["rowsByDatabase"];
  children: ReactNode;
}) {
  const writeRowName = useRowNameWriter(rows, properties, tableAdapter);
  return <DatabaseTaskRowsContext.Provider value={tasks}>
    <DatabaseTaskRolePropertiesContext.Provider value={lockedRoles}>
    <DatabaseSprintRowsContext.Provider value={Boolean(source.sprintStatusPropertyId)}>
    <DatabaseProjectRowsContext.Provider value={Boolean(source.projectDatabase)}>
    <DatabaseMeetingRowsContext.Provider value={Boolean(source.meetingDatabase)}>
    <DatabaseDocsRowsContext.Provider value={Boolean(source.docsDatabase)}>
    <DatabaseGoalRowsContext.Provider value={Boolean(source.goalDatabase)}>
    <DatabaseRowTemplateNameContext.Provider value={rowTemplateName}>
    <DatabaseOwnUntitledNameContext.Provider value={source.untitledName?.trim() ?? ""}>
    <CardPageContentContext.Provider value={cardPageContent}>
    <RowNameWriterContext.Provider value={writeRowName}>
    <AutomationRelationRowsContext.Provider value={rowsByDatabase}>{children}</AutomationRelationRowsContext.Provider>
    </RowNameWriterContext.Provider>
    </CardPageContentContext.Provider>
    </DatabaseOwnUntitledNameContext.Provider>
    </DatabaseRowTemplateNameContext.Provider>
    </DatabaseGoalRowsContext.Provider>
    </DatabaseDocsRowsContext.Provider>
    </DatabaseMeetingRowsContext.Provider>
    </DatabaseProjectRowsContext.Provider>
    </DatabaseSprintRowsContext.Provider>
    </DatabaseTaskRolePropertiesContext.Provider>
  </DatabaseTaskRowsContext.Provider>;
}
