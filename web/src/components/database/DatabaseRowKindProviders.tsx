import { type ReactNode, useCallback, useRef } from "react";
import type { GraphDataSource, GraphProperty, GraphRow } from "@/contentGraph";
import { CardPageContentContext, type CardPageContent } from "@/lib/cardPageContent";
import type { NativeTableProductAdapter } from "@/lib/nativeTableProductAdapter";
import { AutomationRelationRowsContext } from "@/components/automation/automationRelationRows";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import { GroupPageOpenContext } from "./GroupPageName";
import type { PropertyCellEnvironment } from "./propertyCellTypes";
import { ReadButtonCells } from "./readButtonCells";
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
 * on its card (rowNameTyped.ts), how the page a group is named for opens
 * (GroupPageName), and the rows it holds of its own database and
 * those its relations reach, which its automations' and buttons' relations
 * pick from (AutomationRelationRowsContext).
 */
export function DatabaseRowKindProviders({ source, buttonCells, tasks, lockedRoles, rowTemplateName, cardPageContent, rows, properties, tableAdapter, rowsByDatabase, onOpenGroupPage, children }: {
  source: GraphDataSource;
  /** What runs its buttons where its values are only read. */
  buttonCells: PropertyCellEnvironment | undefined;
  tasks: boolean;
  lockedRoles: ReadonlySet<string>;
  rowTemplateName: string;
  cardPageContent: CardPageContent | null;
  rows: readonly GraphRow[];
  properties: readonly GraphProperty[];
  tableAdapter: NativeTableProductAdapter | undefined;
  rowsByDatabase: DatabaseFilterSnapshot["rowsByDatabase"];
  onOpenGroupPage(pageId: string): void;
  children: ReactNode;
}) {
  const writeRowName = useRowNameWriter(rows, properties, tableAdapter);
  // The same way while the view is, so its groups' heads aren't drawn again with it.
  const latest = useRef(onOpenGroupPage);
  latest.current = onOpenGroupPage;
  const openGroupPage = useCallback((pageId: string) => latest.current(pageId), []);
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
    <AutomationRelationRowsContext.Provider value={rowsByDatabase}>
    <GroupPageOpenContext.Provider value={openGroupPage}><ReadButtonCells.Provider value={buttonCells ?? null}>{children}</ReadButtonCells.Provider></GroupPageOpenContext.Provider>
    </AutomationRelationRowsContext.Provider>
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
